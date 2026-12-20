package roles

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/paginate"
	"app/models"
	"app/policies"
	"app/services/menu"
)

type RoleForm struct {
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description string  `json:"description"`
	MenuItems   []int64 `json:"menuItems"`
}

func fullPermissions() map[string]bool {
	return map[string]bool{
		"create": true,
		"read":   true,
		"update": true,
		"delete": true,
	}
}

func (f *RoleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
	)
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageRoles()); err != nil {
		return web.Fail(err)
	}
	page, perPage, offset := paginate.Params(r, 15)
	search := strings.TrimSpace(r.URL.Query().Get("search"))

	q := model.Query[models.Role]()
	if search != "" {
		like := "%" + search + "%"
		q = q.WhereGroup(func(g *model.Builder[models.Role]) *model.Builder[models.Role] {
			return g.Where("name", "like", like).OrWhere("slug", "like", like)
		})
	}
	q = q.OrderBy("name")

	total, err := q.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	items, err := q.Offset(offset).Limit(perPage).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range items {
		cnt, _ := db.Table("role_user").WhereEq("role_id", items[i].ID).Count(r)
		items[i].UsersCount = int64(cnt)
	}
	return inertia.Render("admin/roles/index", inertia.Props{
		"roles":       paginate.Build(r, items, int64(total), page, perPage),
		"permissions": fullPermissions(),
		"filters":     map[string]string{"search": search},
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageRoles()); err != nil {
		return web.Fail(err)
	}
	menuItems, _ := menu.AllWithRoles(r)
	if menuItems == nil {
		menuItems = []models.MenuItem{}
	}
	return inertia.Render("admin/roles/create", inertia.Props{
		"menuItems":      menuItems,
		"allPermissions": []any{},
		"permissions":    fullPermissions(),
	})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageRoles()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[RoleForm]()
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	slug := strings.TrimSpace(form.Slug)
	if slug == "" {
		slug = slugify(form.Name)
	}
	var desc *string
	if strings.TrimSpace(form.Description) != "" {
		d := strings.TrimSpace(form.Description)
		desc = &d
	}
	role := models.Role{
		Name:        strings.TrimSpace(form.Name),
		Slug:        slug,
		Description: desc,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Create(tx, &role); err != nil {
			return err
		}
		if len(form.MenuItems) > 0 {
			return syncRoleMenuItems(tx, role.ID, form.MenuItems)
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(r, "failed to create role", "error", err)
		return web.Back().With("error", "Failed to create role. A role with that name or slug may already exist.")
	}
	return web.Redirect("/role").With("success", "Role created successfully.")
}

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageRoles()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("role"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	role, err := model.Find[models.Role](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	allMenuItems, _ := menu.AllWithRoles(r)
	if allMenuItems == nil {
		allMenuItems = []models.MenuItem{}
	}
	assignedIDs, _ := db.Table("menu_item_role").WhereEq("role_id", role.ID).Pluck[int64](r, "menu_item_id")
	assignedSet := make(map[int64]bool, len(assignedIDs))
	for _, mid := range assignedIDs {
		assignedSet[mid] = true
	}
	role.MenuItems = []models.MenuItem{}
	for _, mi := range allMenuItems {
		if assignedSet[mi.ID] {
			role.MenuItems = append(role.MenuItems, mi)
		}
	}
	role.Permissions = []any{}
	return inertia.Render("admin/roles/edit", inertia.Props{
		"role":           role,
		"menuItems":      allMenuItems,
		"allPermissions": []any{},
		"permissions":    fullPermissions(),
	})
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageRoles()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("role"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	role, err := model.Find[models.Role](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[RoleForm]()
	if err != nil {
		return web.Fail(err)
	}
	role.Name = strings.TrimSpace(form.Name)
	if strings.TrimSpace(form.Slug) != "" {
		role.Slug = strings.TrimSpace(form.Slug)
	}
	if strings.TrimSpace(form.Description) != "" {
		d := strings.TrimSpace(form.Description)
		role.Description = &d
	} else {
		role.Description = nil
	}
	role.UpdatedAt = time.Now().UTC()
	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Save(tx, &role); err != nil {
			return err
		}
		if form.MenuItems != nil {
			return syncRoleMenuItems(tx, role.ID, form.MenuItems)
		}
		return nil
	})
	if err != nil {
		slog.ErrorContext(r, "failed to update role", "role_id", role.ID, "error", err)
		return web.Back().With("error", "Failed to update role. Please check your input and try again.")
	}
	return web.Redirect("/role").With("success", "Role updated successfully.")
}

func syncRoleMenuItems(ctx context.Context, roleID int64, menuItemIDs []int64) error {
	if _, err := db.Table("menu_item_role").WhereEq("role_id", roleID).Delete(ctx); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, mid := range menuItemIDs {
		if mid <= 0 || seen[mid] {
			continue
		}
		seen[mid] = true
		if err := db.Table("menu_item_role").Insert(ctx, db.Values{
			"menu_item_id": mid,
			"role_id":      roleID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageRoles()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("role"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	role, err := model.Find[models.Role](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if role.Slug == "administrator" {
		return web.Back().With("error", "The administrator role cannot be deleted.")
	}
	if err := model.Delete(r, &role); err != nil {
		slog.ErrorContext(r, "failed to delete role", "role_id", role.ID, "error", err)
		return web.Back().With("warning", "This role cannot be deleted because it is still in use.")
	}
	return web.Redirect("/role").With("success", "Role deleted successfully.")
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, ch := range s {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteRune(ch)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}
