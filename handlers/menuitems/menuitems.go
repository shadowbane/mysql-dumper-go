package menuitems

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
	"app/services/activitylog"
	"app/services/menu"
)

type MenuItemForm struct {
	Name       string  `json:"name"`
	Grouping   string  `json:"grouping"`
	Type       string  `json:"type"`
	Link       string  `json:"link"`
	ParentID   *int64  `json:"parent_id"`
	Icon       string  `json:"icon"`
	AdminRoute bool    `json:"admin_route"`
	Roles      []int64 `json:"roles"`
}

func (f *MenuItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
	)
}

type FlatReorderItem struct {
	ItemID   int64  `json:"item_id"`
	ParentID *int64 `json:"parent_id"`
	Depth    int    `json:"depth"`
	Left     int    `json:"left"`
	Right    int    `json:"right"`
}

type ReorderForm struct {
	Items []menu.ReorderNode `json:"items"`
	Tree  []FlatReorderItem  `json:"tree"`
}

func fullPermissions() map[string]bool {
	return map[string]bool{
		"create": true,
		"read":   true,
		"update": true,
		"delete": true,
	}
}

func (f *ReorderForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	page, perPage, offset := paginate.Params(r, 25)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))

	items, err := menu.AllWithRoles(r)
	if err != nil {
		return web.Fail(err)
	}
	byID := make(map[int64]models.MenuItem, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	for i := range items {
		if items[i].ParentID != nil {
			if p, ok := byID[*items[i].ParentID]; ok {
				pCopy := p
				items[i].Parent = &pCopy
			}
		}
	}
	filtered := items
	if search != "" {
		filtered = make([]models.MenuItem, 0, len(items))
		for _, it := range items {
			link := ""
			if it.Link != nil {
				link = *it.Link
			}
			if strings.Contains(strings.ToLower(it.Name), search) || strings.Contains(strings.ToLower(link), search) {
				filtered = append(filtered, it)
			}
		}
	}

	total := int64(len(filtered))
	var paged []models.MenuItem
	if offset < len(filtered) {
		end := offset + perPage
		if end > len(filtered) {
			end = len(filtered)
		}
		paged = filtered[offset:end]
	}

	return inertia.Render("admin/menu-items/index", inertia.Props{
		"menuItems":   paginate.Build(r, paged, total, page, perPage),
		"permissions": fullPermissions(),
		"filters":     map[string]string{"search": search},
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	roles, _ := model.Query[models.Role]().OrderBy("name").Get(r)
	if roles == nil {
		roles = []models.Role{}
	}
	parents, _ := menu.AllWithRoles(r)
	if parents == nil {
		parents = []models.MenuItem{}
	}
	return inertia.Render("admin/menu-items/create", inertia.Props{
		"roles":       roles,
		"parents":     parents,
		"permissions": fullPermissions(),
	})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[MenuItemForm]()
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	itemType := strings.TrimSpace(form.Type)
	if itemType == "" {
		itemType = "internal_link"
	}
	item := models.MenuItem{
		Name:       strings.TrimSpace(form.Name),
		Grouping:   optStr(form.Grouping),
		Type:       optStr(itemType),
		Link:       optStr(form.Link),
		ParentID:   form.ParentID,
		Icon:       optStr(form.Icon),
		AdminRoute: form.AdminRoute,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Create(tx, &item); err != nil {
			return err
		}
		return syncMenuRoles(tx, item.ID, form.Roles)
	})
	if err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "menu_item",
		Event:       "created",
		Description: "Created menu item " + item.Name,
		SubjectType: "MenuItem",
		SubjectID:   strconv.FormatInt(item.ID, 10),
		Properties:  map[string]any{"name": item.Name, "link": item.Link},
	})
	return web.Redirect("/menu-item").With("success", "Menu item created successfully.")
}

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("menu_item"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	item, err := model.Find[models.MenuItem](r, id)
	if err != nil || item.DeletedAt != nil {
		return web.Abort(http.StatusNotFound)
	}
	roleIDs, _ := db.Table("menu_item_role").WhereEq("menu_item_id", item.ID).Pluck[int64](r, "role_id")
	roles, _ := model.Query[models.Role]().OrderBy("name").Get(r)
	if roles == nil {
		roles = []models.Role{}
	}
	parents, _ := menu.AllWithRoles(r)
	if parents == nil {
		parents = []models.MenuItem{}
	}
	roleSet := make(map[int64]bool, len(roleIDs))
	for _, rid := range roleIDs {
		roleSet[rid] = true
	}
	item.Roles = []models.Role{}
	for _, rl := range roles {
		if roleSet[rl.ID] {
			item.Roles = append(item.Roles, rl)
		}
	}

	return inertia.Render("admin/menu-items/edit", inertia.Props{
		"menuItem":    item,
		"roleIds":     roleIDs,
		"roles":       roles,
		"parents":     parents,
		"permissions": fullPermissions(),
	})
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("menu_item"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	item, err := model.Find[models.MenuItem](r, id)
	if err != nil || item.DeletedAt != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[MenuItemForm]()
	if err != nil {
		return web.Fail(err)
	}
	item.Name = strings.TrimSpace(form.Name)
	item.Grouping = optStr(form.Grouping)
	item.Type = optStr(form.Type)
	item.Link = optStr(form.Link)
	item.ParentID = form.ParentID
	item.Icon = optStr(form.Icon)
	item.AdminRoute = form.AdminRoute
	item.UpdatedAt = time.Now().UTC()

	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Save(tx, &item); err != nil {
			return err
		}
		return syncMenuRoles(tx, item.ID, form.Roles)
	})
	if err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "menu_item",
		Event:       "updated",
		Description: "Updated menu item " + item.Name,
		SubjectType: "MenuItem",
		SubjectID:   strconv.FormatInt(item.ID, 10),
		Properties:  map[string]any{"name": item.Name, "link": item.Link},
	})
	return web.Redirect("/menu-item").With("success", "Menu item updated successfully.")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("menu_item"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	item, err := model.Find[models.MenuItem](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	now := time.Now().UTC()
	item.DeletedAt = &now
	item.UpdatedAt = now
	if err := model.Save(r, &item); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "menu_item",
		Event:       "deleted",
		Description: "Deleted menu item " + item.Name,
		SubjectType: "MenuItem",
		SubjectID:   strconv.FormatInt(item.ID, 10),
	})
	return web.Redirect("/menu-item").With("success", "Menu item deleted successfully.")
}

func Reorder(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	items, err := menu.AllWithRoles(r)
	if err != nil {
		return web.Fail(err)
	}
	if items == nil {
		items = []models.MenuItem{}
	}
	return inertia.Render("admin/menu-items/reorder", inertia.Props{
		"menuItems":   items,
		"permissions": fullPermissions(),
	})
}

func SaveReorder(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageMenuItems()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ReorderForm]()
	if err != nil {
		return web.Fail(err)
	}
	if len(form.Tree) > 0 {
		now := time.Now().UTC()
		err = db.Transaction(r, func(tx context.Context) error {
			for _, node := range form.Tree {
				vals := db.Values{
					"parent_id":  node.ParentID,
					"lft":        node.Left,
					"rgt":        node.Right,
					"depth":      node.Depth,
					"updated_at": now,
				}
				if _, err := db.Table("menu_items").WhereEq("id", node.ItemID).Update(tx, vals); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			slog.ErrorContext(r, "failed to save menu order", "error", err)
			return web.Back().With("error", "Failed to save menu order. Please try again.")
		}
		activitylog.Record(r, activitylog.Entry{
			LogName:     "menu_item",
			Event:       "reordered",
			Description: "Reordered sidebar menu items",
			Properties:  map[string]any{"count": len(form.Tree)},
		})
		return web.Redirect("/menu-item").With("success", "Menu order saved successfully.")
	}
	if err := menu.SaveReorder(r, form.Items); err != nil {
		slog.ErrorContext(r, "failed to save menu order", "error", err)
		return web.Back().With("error", "Failed to save menu order. Please try again.")
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "menu_item",
		Event:       "reordered",
		Description: "Reordered sidebar menu items",
		Properties:  map[string]any{"count": len(form.Items)},
	})
	return web.Redirect("/menu-item").With("success", "Menu order saved successfully.")
}

func syncMenuRoles(ctx context.Context, menuItemID int64, roleIDs []int64) error {
	if _, err := db.Table("menu_item_role").WhereEq("menu_item_id", menuItemID).Delete(ctx); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, rid := range roleIDs {
		if rid <= 0 || seen[rid] {
			continue
		}
		seen[rid] = true
		if err := db.Table("menu_item_role").Insert(ctx, db.Values{
			"menu_item_id": menuItemID,
			"role_id":      rid,
		}); err != nil {
			return err
		}
	}
	return nil
}

func optStr(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}
