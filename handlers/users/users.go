package users

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	authhandler "app/handlers/auth"
	"app/handlers/paginate"
	"app/models"
	"app/policies"
	"app/services/activitylog"
)

type StoreForm struct {
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	Roles       []int64  `json:"roles"`
	DataSources []string `json:"data_sources"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Roles, rule.Required, rule.Min(1)),
	)
}

type UpdateForm struct {
	Name        string   `json:"name"`
	Password    string   `json:"password"`
	Roles       []int64  `json:"roles"`
	DataSources []string `json:"data_sources"`
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Roles, rule.Required, rule.Min(1)),
	)
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	page, perPage, offset := paginate.Params(r, 15)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	roleFilter := strings.TrimSpace(r.URL.Query().Get("role"))
	sortBy := r.URL.Query().Get("sort_by")
	if sortBy == "" {
		sortBy = r.URL.Query().Get("sort")
	}
	dir := strings.ToLower(r.URL.Query().Get("sort_direction"))
	if dir == "" {
		dir = strings.ToLower(r.URL.Query().Get("direction"))
	}
	if dir != "desc" {
		dir = "asc"
	}

	q := model.Query[models.User]()
	if search != "" {
		like := "%" + search + "%"
		q = q.WhereGroup(func(g *model.Builder[models.User]) *model.Builder[models.User] {
			return g.Where("name", "like", like).OrWhere("email", "like", like)
		})
	}
	if roleFilter != "" {
		if rid, err := strconv.ParseInt(roleFilter, 10, 64); err == nil {
			uids, _ := db.Table("role_user").WhereEq("role_id", rid).Pluck[int64](r, "user_id")
			if len(uids) == 0 {
				roles, _ := model.Query[models.Role]().OrderBy("name").Get(r)
				return inertia.Render("admin/users/index", inertia.Props{
					"users":    paginate.Build(r, []models.User{}, 0, page, perPage),
					"allRoles": roles,
					"permissions": map[string]bool{
						"create": true, "read": true, "update": true, "delete": true,
					},
				})
			}
			anyIDs := make([]any, len(uids))
			for i, id := range uids {
				anyIDs[i] = id
			}
			q = q.WhereIn("id", anyIDs)
		}
	}

	switch sortBy {
	case "email", "created_at", "last_login_at", "last_active_at":
	default:
		sortBy = "name"
	}
	if dir == "desc" {
		q = q.OrderByDesc(sortBy)
	} else {
		q = q.OrderBy(sortBy)
	}

	total, err := q.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	list, err := q.Offset(offset).Limit(perPage).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range list {
		_, _ = list[i].LoadRoles(r)
	}
	roles, _ := model.Query[models.Role]().OrderBy("name").Get(r)

	return inertia.Render("admin/users/index", inertia.Props{
		"users":    paginate.Build(r, list, int64(total), page, perPage),
		"allRoles": roles,
		"permissions": map[string]bool{
			"create": true, "read": true, "update": true, "delete": true,
		},
		"filters": map[string]string{
			"search": search, "role": roleFilter, "sort_by": sortBy, "sort_direction": dir,
		},
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	roles, _ := model.Query[models.Role]().OrderBy("name").Get(r)
	dataSources, _ := model.Query[models.DataSource]().OrderBy("name").Get(r)
	return inertia.Render("admin/users/create", inertia.Props{
		"roles":       roles,
		"dataSources": dataSources,
	})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}
	rawPassword := strings.TrimSpace(form.Password)
	if rawPassword == "" {
		// Passwordless accounts receive a random unguessable placeholder hash.
		var buf [32]byte
		_, _ = rand.Read(buf[:])
		rawPassword = hex.EncodeToString(buf[:])
	}
	hashed, err := hash.Make(r, rawPassword)
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	u := models.User{
		Name:      strings.TrimSpace(form.Name),
		Email:     strings.TrimSpace(strings.ToLower(form.Email)),
		Password:  hashed,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Create(tx, &u); err != nil {
			return err
		}
		if err := syncRoles(tx, u.ID, form.Roles, now); err != nil {
			return err
		}
		return syncUserDataSources(tx, u.ID, form.DataSources, now)
	})
	if err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "user",
		Event:       "created",
		Description: "Created user " + u.Email,
		SubjectType: "User",
		SubjectID:   u.AuthIdentifier(),
		Properties: map[string]any{
			"name":  u.Name,
			"email": u.Email,
			"roles": form.Roles,
		},
	})
	return web.Redirect("/user").With("success", "User created successfully.")
}

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	u, err := model.Find[models.User](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	userRoles, _ := u.LoadRoles(r)
	roleIDs := make([]int64, 0, len(userRoles))
	for _, rl := range userRoles {
		roleIDs = append(roleIDs, rl.ID)
	}
	userDS, _ := u.AccessibleDataSourceIDs(r)
	roles, _ := model.Query[models.Role]().OrderBy("name").Get(r)
	dataSources, _ := model.Query[models.DataSource]().OrderBy("name").Get(r)

	return inertia.Render("admin/users/edit", inertia.Props{
		"user":            u,
		"roles":           roles,
		"dataSources":     dataSources,
		"userRoles":       roleIDs,
		"userDataSources": userDS,
	})
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	u, err := model.Find[models.User](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[UpdateForm]()
	if err != nil {
		return web.Fail(err)
	}

	oldName := u.Name
	now := time.Now().UTC()
	u.Name = strings.TrimSpace(form.Name)
	if form.Password != "" {
		if len(form.Password) < 8 {
			return web.Back().WithError("password", "Password must be at least 8 characters.")
		}
		rawPassword := strings.TrimSpace(form.Password)
		if rawPassword == "" {
			// Passwordless accounts receive a random unguessable placeholder hash.
			var buf [32]byte
			_, _ = rand.Read(buf[:])
			rawPassword = hex.EncodeToString(buf[:])
		}
		hashed, err := hash.Make(r, rawPassword)
		if err != nil {
			return web.Fail(err)
		}
		u.Password = hashed
	}
	u.UpdatedAt = now

	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Save(tx, &u); err != nil {
			return err
		}
		if err := syncRoles(tx, u.ID, form.Roles, now); err != nil {
			return err
		}
		return syncUserDataSources(tx, u.ID, form.DataSources, now)
	})
	if err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "user",
		Event:       "updated",
		Description: "Updated user " + u.Email,
		SubjectType: "User",
		SubjectID:   u.AuthIdentifier(),
		Properties: map[string]any{
			"old":          map[string]any{"name": oldName},
			"attributes":   map[string]any{"name": u.Name, "roles": form.Roles},
			"data_sources": form.DataSources,
		},
	})
	return web.Redirect("/user").With("success", "User updated successfully.")
}

func Destroy(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	u, err := model.Find[models.User](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.DeleteUser(&u)); err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &u); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "user",
		Event:       "deleted",
		Description: "Deleted user " + u.Email,
		SubjectType: "User",
		SubjectID:   u.AuthIdentifier(),
		Properties:  map[string]any{"name": u.Name, "email": u.Email},
	})
	return web.Redirect("/user").With("success", "User deleted successfully.")
}

func Impersonate(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	current, _ := models.CurrentUser(r)
	id, err := strconv.ParseInt(r.PathValue("user"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if current.ID == id {
		return web.Back().With("error", "You cannot impersonate yourself.")
	}
	target, err := model.Find[models.User](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	activitylog.Record(r, activitylog.Entry{
		LogName:     "auth",
		Event:       "impersonated",
		Description: "Started impersonating " + target.Email,
		SubjectType: "User",
		SubjectID:   target.AuthIdentifier(),
		Causer:      current,
		Properties:  map[string]any{"target_email": target.Email},
	})

	if existing, ok := r.Session().Get(authhandler.SessionImpersonatorID).(string); !ok || existing == "" {
		r.Session().Put(authhandler.SessionImpersonatorID, strconv.FormatInt(current.ID, 10))
	}
	if err := auth.Login(r, &target, false); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/dashboard").With("info", "Now impersonating "+target.Name+".")
}

func StopImpersonate(r *web.Request) *web.Response {
	impersonated, _ := models.CurrentUser(r)
	raw, ok := r.Session().Get(authhandler.SessionImpersonatorID).(string)
	if !ok || raw == "" {
		return web.Redirect("/dashboard")
	}
	r.Session().Forget(authhandler.SessionImpersonatorID)
	adminID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return web.Redirect("/login")
	}
	admin, err := model.Find[models.User](r, adminID)
	if err != nil {
		return web.Redirect("/login")
	}
	if err := auth.Login(r, &admin, false); err != nil {
		return web.Fail(err)
	}
	var subjectID string
	var targetEmail string
	if impersonated != nil {
		subjectID = impersonated.AuthIdentifier()
		targetEmail = impersonated.Email
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "auth",
		Event:       "impersonation_stopped",
		Description: "Stopped impersonating " + targetEmail,
		SubjectType: "User",
		SubjectID:   subjectID,
		Causer:      &admin,
		Properties:  map[string]any{"target_email": targetEmail},
	})
	return web.Redirect("/user").With("success", "Stopped impersonating user.")
}

func syncRoles(ctx context.Context, userID int64, roleIDs []int64, now time.Time) error {
	if _, err := db.Table("role_user").WhereEq("user_id", userID).Delete(ctx); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, rid := range roleIDs {
		if rid <= 0 || seen[rid] {
			continue
		}
		seen[rid] = true
		if err := db.Table("role_user").Insert(ctx, db.Values{
			"user_id":    userID,
			"role_id":    rid,
			"created_at": now,
			"updated_at": now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func syncUserDataSources(ctx context.Context, userID int64, dsIDs []string, now time.Time) error {
	if _, err := db.Table("data_source_user").WhereEq("user_id", userID).Delete(ctx); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range dsIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if err := db.Table("data_source_user").Insert(ctx, db.Values{
			"data_source_id": id,
			"user_id":        userID,
			"created_at":     now,
			"updated_at":     now,
		}); err != nil {
			return err
		}
	}
	return nil
}
