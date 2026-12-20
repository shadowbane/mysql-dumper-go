package seeders

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

var All = []laravel.Seeder{
	{Name: "roles", Run: seedRoles, WithoutEvents: true},
	{Name: "menu_items", Run: seedMenuItems, WithoutEvents: true},
}

func seedRoles(ctx context.Context) error {
	descAdmin := "Full access to all data sources, schedules, users, roles, and menu items."
	descMember := "Has limited access to only assigned data sources. Can view assigned data sources, run backup, but cannot create or update any data source."

	roles := []models.Role{
		{Name: "Administrator", Slug: "administrator", Description: &descAdmin},
		{Name: "Member", Slug: "member", Description: &descMember},
	}

	for _, r := range roles {
		count, err := db.Table("roles").WhereEq("slug", r.Slug).Count(ctx)
		if err != nil {
			return err
		}
		if count == 0 {
			if err := model.Create(ctx, &r); err != nil {
				return err
			}
		}
	}
	return nil
}

func seedMenuItems(ctx context.Context) error {
	count, err := db.Table("menu_items").Count(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	if err := seedRoles(ctx); err != nil {
		return err
	}

	adminRole, err := model.Query[models.Role]().WhereEq("slug", "administrator").First(ctx)
	if err != nil {
		return err
	}
	memberRole, err := model.Query[models.Role]().WhereEq("slug", "member").First(ctx)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	ptrStr := func(s string) *string { return &s }
	ptrInt := func(i int) *int { return &i }

	type seedEntry struct {
		name       string
		grouping   string
		link       string
		icon       string
		adminRoute bool
		roleIDs    []int64
	}

	entries := []seedEntry{
		{name: "Data Sources", grouping: "Backups", link: "/data-sources", icon: "Database", adminRoute: false, roleIDs: []int64{adminRole.ID, memberRole.ID}},
		{name: "Backup Logs", grouping: "Backups", link: "/backup-logs", icon: "History", adminRoute: false, roleIDs: []int64{adminRole.ID, memberRole.ID}},
		{name: "Schedules", grouping: "Backups", link: "/schedules", icon: "CalendarClock", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Users", grouping: "Administration", link: "/user", icon: "Users", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Roles", grouping: "Administration", link: "/role", icon: "Shield", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Menu Items", grouping: "Administration", link: "/menu-item", icon: "ListTree", adminRoute: true, roleIDs: []int64{adminRole.ID}},
	}

	pos := 1
	for _, e := range entries {
		lft := pos
		rgt := pos + 1
		pos += 2
		item := models.MenuItem{
			Name:       e.name,
			Grouping:   ptrStr(e.grouping),
			Type:       ptrStr("internal_link"),
			Link:       ptrStr(e.link),
			Icon:       ptrStr(e.icon),
			Lft:        ptrInt(lft),
			Rgt:        ptrInt(rgt),
			Depth:      ptrInt(0),
			AdminRoute: e.adminRoute,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := model.Create(ctx, &item); err != nil {
			return err
		}
		for _, rid := range e.roleIDs {
			if err := db.Table("menu_item_role").Insert(ctx, db.Values{
				"menu_item_id": item.ID,
				"role_id":      rid,
			}); err != nil {
				return err
			}
		}
	}

	return nil
}
