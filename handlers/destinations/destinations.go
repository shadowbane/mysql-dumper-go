package destinations

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/paginate"
	"app/models"
	"app/policies"
	"app/services"
	"app/services/activitylog"
	destsvc "app/services/destinations"
)

var diskSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

const capacityCacheTTL = 5 * time.Minute

func capacityCacheKey(id string) string {
	return "destinations:capacity:" + id
}

type diskUsageRow struct {
	Disk       string `db:"disk"`
	FilesCount int64  `db:"files_count"`
	TotalBytes int64  `db:"total_bytes"`
}

type DestinationForm struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Driver   string `json:"driver"`
	Disk     string `json:"disk"`
	Path     string `json:"path"`
	IsActive bool   `json:"is_active"`

	// Local & SFTP root directory
	Root string `json:"root"`

	// S3 non-secret config
	Bucket               string `json:"bucket"`
	Region               string `json:"region"`
	Endpoint             string `json:"endpoint"`
	URL                  string `json:"url"`
	UsePathStyleEndpoint bool   `json:"use_path_style_endpoint"`

	// S3 secrets (encrypted at rest via ML-KEM-1024)
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token"`

	// SFTP non-secret config
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`

	// SFTP secrets — SSH private key ONLY (no password auth)
	PrivateKey string `json:"private_key"`
	Passphrase string `json:"passphrase"`
}

func (f *DestinationForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}

	page, perPage, offset := paginate.Params(r, 15)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	driverFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("driver")))
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	sortBy := r.URL.Query().Get("sort")
	if sortBy == "" {
		sortBy = r.URL.Query().Get("sort_by")
	}
	dir := strings.ToLower(r.URL.Query().Get("direction"))
	if dir == "" {
		dir = strings.ToLower(r.URL.Query().Get("sort_direction"))
	}
	if dir != "desc" {
		dir = "asc"
	}

	allRows, err := model.Query[models.BackupDestination]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	filtered := make([]models.BackupDestination, 0, len(allRows))
	for i := range allRows {
		row := allRows[i]
		row.HasSecrets = row.EncryptedSecrets != nil && strings.TrimSpace(*row.EncryptedSecrets) != ""
		if driverFilter != "" && strings.ToLower(row.Driver) != driverFilter {
			continue
		}
		if statusFilter == "active" && !row.IsActive {
			continue
		}
		if statusFilter == "inactive" && row.IsActive {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(row.Name), search) &&
			!strings.Contains(strings.ToLower(row.Disk), search) &&
			!strings.Contains(strings.ToLower(row.Path), search) {
			continue
		}
		filtered = append(filtered, row)
	}

	sort.Slice(filtered, func(i, j int) bool {
		var less bool
		switch sortBy {
		case "driver":
			less = filtered[i].Driver < filtered[j].Driver
		case "disk":
			less = filtered[i].Disk < filtered[j].Disk
		case "is_active":
			less = !filtered[i].IsActive && filtered[j].IsActive
		default:
			less = strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
		}
		if dir == "desc" {
			return !less
		}
		return less
	})

	total := int64(len(filtered))
	var paged []models.BackupDestination
	if offset < len(filtered) {
		end := offset + perPage
		if end > len(filtered) {
			end = len(filtered)
		}
		paged = filtered[offset:end]
	} else {
		paged = []models.BackupDestination{}
	}

	if len(paged) > 0 {
		seenDisks := make(map[string]struct{}, len(paged))
		diskArgs := make([]any, 0, len(paged))
		for i := range paged {
			d := paged[i].Disk
			if _, ok := seenDisks[d]; !ok {
				seenDisks[d] = struct{}{}
				diskArgs = append(diskArgs, d)
			}
		}

		usageRows, err := db.Table("files").
			SelectRaw("disk, COUNT(*) AS files_count, COALESCE(SUM(size_bytes), 0) AS total_bytes").
			WhereNull("deleted_at").
			WhereIn("disk", diskArgs).
			GroupBy("disk").
			Get[diskUsageRow](r)
		if err != nil {
			return web.Fail(err)
		}

		usageByDisk := make(map[string]diskUsageRow, len(usageRows))
		for _, row := range usageRows {
			usageByDisk[row.Disk] = row
		}
		for i := range paged {
			u := usageByDisk[paged[i].Disk]
			paged[i].StorageBytes = u.TotalBytes
			paged[i].FilesCount = u.FilesCount
			paged[i].HumanStorageSize = models.FormatBytes(u.TotalBytes)
			if paged[i].Driver == models.DestinationDriverLocal || paged[i].Driver == models.DestinationDriverSFTP {
				if cached, ok, err := cache.Get[models.DestinationStorageCapacity](r, capacityCacheKey(paged[i].ID)); err == nil && ok {
					cp := cached
					paged[i].StorageCapacity = &cp
				}
			}
		}
	}

	svc := services.From(r)
	envCount := len(svc.Destinations.All())

	return inertia.Render("destinations/index", inertia.Props{
		"destinations":     paginate.Build(r, paged, total, page, perPage),
		"usingEnvFallback": len(allRows) == 0 && envCount > 0,
		"envFallbackCount": envCount,
		"filters": map[string]string{
			"search": search,
			"driver": driverFilter,
			"status": statusFilter,
		},
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("destinations/create", inertia.Props{})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[DestinationForm]()
	if err != nil {
		return web.Back().WithError("name", "Invalid destination payload.")
	}

	cfg, sec, errs := validateAndBuild(r, form, nil)
	if len(errs) > 0 {
		return redirectWithErrors(errs)
	}

	var encPtr *string
	if hasAnySecret(sec) {
		enc, err := services.From(r).Vault.EncryptJSON(sec)
		if err != nil {
			slog.ErrorContext(r, "failed to encrypt destination secrets", "error", err)
			return web.Back().WithError("name", "Failed to encrypt destination credentials. Check your master key configuration.")
		}
		encPtr = &enc
	}

	now := time.Now().UTC()
	cfgJSON := db.NewJSON(cfg)
	rec := models.BackupDestination{
		Name:             strings.TrimSpace(form.Name),
		Driver:           strings.ToLower(strings.TrimSpace(form.Driver)),
		Disk:             strings.ToLower(strings.TrimSpace(form.Disk)),
		Path:             strings.Trim(strings.TrimSpace(form.Path), "/"),
		IsActive:         form.IsActive,
		Config:           &cfgJSON,
		EncryptedSecrets: encPtr,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := model.Create(r, &rec); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "destination",
		Event:       "created",
		Description: "Created backup destination " + rec.Name,
		SubjectType: "BackupDestination",
		SubjectID:   rec.ID,
		Properties:  map[string]any{"name": rec.Name, "driver": rec.Driver, "disk": rec.Disk},
	})
	return web.Redirect("/destinations").With("success", "Backup destination created successfully.")
}

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	rec, err := model.Find[models.BackupDestination](r, r.PathValue("destination"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	rec.HasSecrets = rec.EncryptedSecrets != nil && strings.TrimSpace(*rec.EncryptedSecrets) != ""

	return inertia.Render("destinations/edit", inertia.Props{
		"destination": rec,
	})
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	rec, err := model.Find[models.BackupDestination](r, r.PathValue("destination"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[DestinationForm]()
	if err != nil {
		return web.Back().WithError("name", "Invalid destination payload.")
	}

	cfg, sec, errs := validateAndBuild(r, form, &rec)
	if len(errs) > 0 {
		return redirectWithErrors(errs)
	}

	var encPtr *string
	if hasAnySecret(sec) {
		enc, err := services.From(r).Vault.EncryptJSON(sec)
		if err != nil {
			slog.ErrorContext(r, "failed to encrypt destination secrets", "destination_id", rec.ID, "error", err)
			return web.Back().WithError("name", "Failed to encrypt destination credentials. Check your master key configuration.")
		}
		encPtr = &enc
	}

	cfgJSON := db.NewJSON(cfg)
	rec.Name = strings.TrimSpace(form.Name)
	rec.Driver = strings.ToLower(strings.TrimSpace(form.Driver))
	rec.Disk = strings.ToLower(strings.TrimSpace(form.Disk))
	rec.Path = strings.Trim(strings.TrimSpace(form.Path), "/")
	rec.IsActive = form.IsActive
	rec.Config = &cfgJSON
	rec.EncryptedSecrets = encPtr
	rec.UpdatedAt = time.Now().UTC()

	if err := model.Save(r, &rec); err != nil {
		return web.Fail(err)
	}
	_ = cache.Forget(r, capacityCacheKey(rec.ID))
	activitylog.Record(r, activitylog.Entry{
		LogName:     "destination",
		Event:       "updated",
		Description: "Updated backup destination " + rec.Name,
		SubjectType: "BackupDestination",
		SubjectID:   rec.ID,
		Properties:  map[string]any{"name": rec.Name, "driver": rec.Driver, "disk": rec.Disk, "is_active": rec.IsActive},
	})
	return web.Redirect("/destinations").With("success", "Backup destination updated successfully.")
}

func ToggleActive(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	rec, err := model.Find[models.BackupDestination](r, r.PathValue("destination"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	rec.IsActive = !rec.IsActive
	rec.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, &rec); err != nil {
		return web.Fail(err)
	}
	_ = cache.Forget(r, capacityCacheKey(rec.ID))
	msg := "Backup destination disabled."
	if rec.IsActive {
		msg = "Backup destination enabled."
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "destination",
		Event:       "toggled",
		Description: msg + " (" + rec.Name + ")",
		SubjectType: "BackupDestination",
		SubjectID:   rec.ID,
		Properties:  map[string]any{"name": rec.Name, "is_active": rec.IsActive},
	})
	return web.Redirect("/destinations").With("success", msg)
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	rec, err := model.Find[models.BackupDestination](r, r.PathValue("destination"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	fileCount, err := db.Table("files").
		WhereEq("disk", rec.Disk).
		WhereNull("deleted_at").
		Count(r)
	if err != nil {
		slog.ErrorContext(r, "failed to check files before deleting destination", "destination_id", rec.ID, "error", err)
		return web.Redirect("/destinations").With("warning", "Unable to delete this destination right now. Please try again.")
	}
	if fileCount > 0 {
		return web.Redirect("/destinations").With("warning", "This destination still has existing backup files. Deactivate it instead so existing archives remain downloadable.")
	}

	if err := model.Delete(r, &rec); err != nil {
		slog.ErrorContext(r, "failed to delete destination", "destination_id", rec.ID, "error", err)
		return web.Redirect("/destinations").With("warning", "Unable to delete this destination. Please deactivate it instead.")
	}
	_ = cache.Forget(r, capacityCacheKey(rec.ID))
	activitylog.Record(r, activitylog.Entry{
		LogName:     "destination",
		Event:       "deleted",
		Description: "Deleted backup destination " + rec.Name,
		SubjectType: "BackupDestination",
		SubjectID:   rec.ID,
		Properties:  map[string]any{"name": rec.Name, "driver": rec.Driver, "disk": rec.Disk},
	})
	return web.Redirect("/destinations").With("success", "Backup destination deleted successfully.")
}

func TestConnection(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	rec, err := model.Find[models.BackupDestination](r, r.PathValue("destination"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	svc := services.From(r)
	dest, err := destsvc.BuildFromModel(rec, svc.Vault, svc.BasePath)
	if err != nil {
		return web.JSON(map[string]any{"success": false, "message": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	return runConnectionTest(r, dest)
}

func StorageCapacity(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	rec, err := model.Find[models.BackupDestination](r, r.PathValue("destination"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	svc := services.From(r)
	dest, err := destsvc.BuildFromModel(rec, svc.Vault, svc.BasePath)
	if err != nil {
		return web.JSON(map[string]any{"message": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	checker, ok := dest.(destsvc.CapacityChecker)
	if !ok {
		return web.JSON(map[string]any{
			"message": "Storage capacity is only available for Local and SFTP destinations.",
		}).WithStatus(http.StatusUnprocessableEntity)
	}

	q := r.URL.Query().Get("refresh")
	force := q == "1" || q == "true"
	key := capacityCacheKey(rec.ID)
	if !force {
		if cached, ok, err := cache.Get[models.DestinationStorageCapacity](r, key); err == nil && ok {
			return web.JSON(map[string]any{"capacity": cached})
		}
	}

	ctx, cancel := context.WithTimeout(r, 15*time.Second)
	defer cancel()
	capInfo, err := checker.StorageCapacity(ctx)
	if err != nil {
		return web.JSON(map[string]any{"message": err.Error()}).WithStatus(http.StatusBadGateway)
	}
	_ = cache.Put(r, key, *capInfo, capacityCacheTTL)
	return web.JSON(map[string]any{"capacity": capInfo})
}

func TestConnectionData(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDestinations()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[DestinationForm]()
	if err != nil {
		return web.JSON(map[string]any{"success": false, "message": "Invalid destination payload."}).WithStatus(http.StatusUnprocessableEntity)
	}

	var existing *models.BackupDestination
	if strings.TrimSpace(form.ID) != "" {
		if rec, err := model.Find[models.BackupDestination](r, strings.TrimSpace(form.ID)); err == nil {
			existing = &rec
		}
	}

	// Default a temporary disk name if testing before entering one.
	if strings.TrimSpace(form.Disk) == "" {
		form.Disk = "test-probe"
	}
	if strings.TrimSpace(form.Name) == "" {
		form.Name = "Connection Test"
	}

	cfg, sec, errs := validateAndBuild(r, form, existing)
	// Ignore duplicate-disk validation error during unsaved test probes.
	delete(errs, "disk")
	if len(errs) > 0 {
		for _, msg := range errs {
			return web.JSON(map[string]any{"success": false, "message": msg}).WithStatus(http.StatusUnprocessableEntity)
		}
	}

	svc := services.From(r)
	dest, err := destsvc.BuildFromParts(
		strings.ToLower(strings.TrimSpace(form.Driver)),
		strings.ToLower(strings.TrimSpace(form.Disk)),
		strings.Trim(strings.TrimSpace(form.Path), "/"),
		cfg,
		sec,
		svc.BasePath,
	)
	if err != nil {
		return web.JSON(map[string]any{"success": false, "message": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	return runConnectionTest(r, dest)
}

func runConnectionTest(r *web.Request, dest destsvc.Destination) *web.Response {
	tester, ok := dest.(destsvc.ConnectionTester)
	if !ok {
		return web.JSON(map[string]any{"success": false, "message": "This destination driver does not support connection testing."}).WithStatus(http.StatusUnprocessableEntity)
	}

	ctx, cancel := context.WithTimeout(r, 15*time.Second)
	defer cancel()
	if err := tester.TestConnection(ctx); err != nil {
		return web.JSON(map[string]any{"success": false, "message": err.Error()}).WithStatus(http.StatusInternalServerError)
	}
	return web.JSON(map[string]any{"success": true, "message": "Connection successful."})
}

func validateAndBuild(r *web.Request, form DestinationForm, existing *models.BackupDestination) (models.DestinationConfigJSON, models.DestinationSecrets, map[string]string) {
	errs := map[string]string{}
	name := strings.TrimSpace(form.Name)
	driver := strings.ToLower(strings.TrimSpace(form.Driver))
	disk := strings.ToLower(strings.TrimSpace(form.Disk))

	if name == "" {
		errs["name"] = "Destination name is required."
	} else if len(name) > 120 {
		errs["name"] = "Destination name must be at most 120 characters."
	}

	if driver != models.DestinationDriverLocal && driver != models.DestinationDriverS3 && driver != models.DestinationDriverSFTP {
		errs["driver"] = "Driver must be local, s3, or sftp."
	}

	if disk == "" {
		errs["disk"] = "Disk identifier is required."
	} else if !diskSlugPattern.MatchString(disk) {
		errs["disk"] = "Disk must contain only lowercase letters, numbers, hyphens, or underscores."
	} else {
		q := model.Query[models.BackupDestination]().WhereEq("disk", disk)
		if existing != nil {
			q = q.Where("id", "!=", existing.ID)
		}
		if exists, err := q.Exists(r); err == nil && exists {
			errs["disk"] = "Another destination already uses this disk identifier."
		}
	}

	var prevSec models.DestinationSecrets
	if existing != nil && existing.Driver == driver && existing.EncryptedSecrets != nil && strings.TrimSpace(*existing.EncryptedSecrets) != "" {
		_ = services.From(r).Vault.DecryptJSON(*existing.EncryptedSecrets, &prevSec)
	}

	var cfg models.DestinationConfigJSON
	var sec models.DestinationSecrets

	switch driver {
	case models.DestinationDriverLocal:
		cfg.Root = strings.TrimSpace(form.Root)

	case models.DestinationDriverS3:
		cfg.Bucket = strings.TrimSpace(form.Bucket)
		cfg.Region = strings.TrimSpace(form.Region)
		cfg.Endpoint = strings.TrimSpace(form.Endpoint)
		cfg.URL = strings.TrimSpace(form.URL)
		cfg.UsePathStyleEndpoint = form.UsePathStyleEndpoint

		sec.AccessKeyID = firstNonEmpty(strings.TrimSpace(form.AccessKeyID), prevSec.AccessKeyID)
		sec.SecretAccessKey = firstNonEmpty(strings.TrimSpace(form.SecretAccessKey), prevSec.SecretAccessKey)
		sec.SessionToken = firstNonEmpty(strings.TrimSpace(form.SessionToken), prevSec.SessionToken)

		if cfg.Bucket == "" {
			errs["bucket"] = "S3 bucket name is required."
		}
		if cfg.Region == "" {
			errs["region"] = "S3 region is required."
		}
		if sec.AccessKeyID == "" {
			errs["access_key_id"] = "Access Key ID is required."
		}
		if sec.SecretAccessKey == "" {
			errs["secret_access_key"] = "Secret Access Key is required."
		}

	case models.DestinationDriverSFTP:
		cfg.Host = strings.TrimSpace(form.Host)
		cfg.Port = form.Port
		if cfg.Port <= 0 {
			cfg.Port = 22
		}
		cfg.Username = strings.TrimSpace(form.Username)
		cfg.Root = strings.TrimSpace(form.Root)
		if cfg.Root == "" {
			cfg.Root = "/backups"
		}

		// SSH key ONLY: password authentication is intentionally not supported.
		sec.PrivateKey = firstNonEmpty(strings.TrimSpace(form.PrivateKey), prevSec.PrivateKey)
		if strings.TrimSpace(form.PrivateKey) != "" {
			// When a new key is pasted, replace the passphrase with whatever was submitted.
			sec.Passphrase = form.Passphrase
		} else {
			sec.Passphrase = firstNonEmpty(form.Passphrase, prevSec.Passphrase)
		}

		if cfg.Host == "" {
			errs["host"] = "SFTP host is required."
		}
		if cfg.Port < 1 || cfg.Port > 65535 {
			errs["port"] = "Port must be between 1 and 65535."
		}
		if cfg.Username == "" {
			errs["username"] = "SFTP username is required."
		}
		if sec.PrivateKey == "" {
			errs["private_key"] = "An SSH private key (PEM) is required. Password authentication is disabled for SFTP destinations."
		} else {
			if err := validateSSHPrivateKey(sec.PrivateKey, sec.Passphrase); err != nil {
				errs["private_key"] = fmt.Sprintf("Invalid SSH private key or passphrase: %v", err)
			}
		}
	}

	return cfg, sec, errs
}

func validateSSHPrivateKey(pemKey, passphrase string) error {
	if passphrase != "" {
		_, err := ssh.ParsePrivateKeyWithPassphrase([]byte(pemKey), []byte(passphrase))
		return err
	}
	_, err := ssh.ParsePrivateKey([]byte(pemKey))
	return err
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func hasAnySecret(s models.DestinationSecrets) bool {
	return s.AccessKeyID != "" || s.SecretAccessKey != "" || s.SessionToken != "" || s.PrivateKey != "" || s.Passphrase != ""
}

func redirectWithErrors(errs map[string]string) *web.Response {
	resp := web.Back()
	for field, msg := range errs {
		resp = resp.WithError(field, msg)
	}
	return resp
}
