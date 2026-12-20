package destinations

import (
	"fmt"
	"strings"

	"app/models"
	"app/services/backupconfig"
)

type Registry struct {
	list  []Destination
	byID  map[string]Destination
	byDsk map[string]Destination
}

func NewRegistry(cfg backupconfig.Config) *Registry {
	reg := &Registry{
		byID:  map[string]Destination{},
		byDsk: map[string]Destination{},
	}
	for _, dc := range cfg.Destinations {
		d, err := buildDestination(dc, cfg)
		if err != nil {
			continue
		}
		reg.Register(d)
	}
	return reg
}

func (r *Registry) Register(d Destination) {
	id := d.ID()
	if _, exists := r.byID[id]; !exists {
		r.list = append(r.list, d)
	}
	r.byID[id] = d
	r.byDsk[d.Disk()] = d
}

// RegisterInactive registers a destination for download/delete lookups of
// historical backup files without including it in All() for new backups.
func (r *Registry) RegisterInactive(d Destination) {
	if _, exists := r.byID[d.ID()]; !exists {
		r.byID[d.ID()] = d
	}
	if _, exists := r.byDsk[d.Disk()]; !exists {
		r.byDsk[d.Disk()] = d
	}
}

// MergeFallbackInactive registers any destinations from fallback that are not
// already present in r as inactive lookup entries so legacy .env files remain
// downloadable and deletable after migrating to database-managed destinations.
func (r *Registry) MergeFallbackInactive(fallback *Registry) {
	if fallback == nil {
		return
	}
	for _, d := range fallback.byID {
		r.RegisterInactive(d)
	}
}

func (r *Registry) All() []Destination {
	out := make([]Destination, len(r.list))
	copy(out, r.list)
	return out
}

func (r *Registry) Get(id string) (Destination, bool) {
	d, ok := r.byID[id]
	return d, ok
}

func (r *Registry) FromFile(file *models.File) (Destination, error) {
	if d, ok := r.byDsk[file.Disk]; ok {
		return d, nil
	}
	if file.Label != nil {
		if d, ok := r.byID[*file.Label]; ok {
			return d, nil
		}
	}
	return nil, fmt.Errorf("backup disk %q not found — configure it under Backup Destinations or BACKUP_DESTINATIONS", file.Disk)
}

func buildDestination(dc backupconfig.DestinationConfig, cfg backupconfig.Config) (Destination, error) {
	cls := strings.ToLower(strings.TrimSpace(dc.Class))
	disk := strings.TrimSpace(dc.Disk)
	if disk == "" {
		return nil, fmt.Errorf("destination disk cannot be empty")
	}
	switch {
	case cls == "local" || strings.HasSuffix(cls, "localbackupdestination"):
		return NewLocal(disk, dc.Path), nil
	case cls == "s3" || strings.HasSuffix(cls, "s3backupdestination"):
		return NewS3(disk, dc.Path), nil
	case cls == "sftp" || strings.HasSuffix(cls, "sftpbackupdestination"):
		return NewSftp(disk, dc.Path, cfg.SFTP), nil
	default:
		return nil, fmt.Errorf("unknown destination class %q", dc.Class)
	}
}
