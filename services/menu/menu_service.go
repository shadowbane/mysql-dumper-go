package menu

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

type ReorderNode struct {
	ID       int64         `json:"id"`
	Children []ReorderNode `json:"children"`
}

// SidebarNode matches the shape expected by initial-project-rilt's nav-main-dynamic.tsx.
type SidebarNode struct {
	ID         int64         `json:"id"`
	Name       string        `json:"name"`
	Grouping   *string       `json:"grouping"`
	Type       *string       `json:"type"`
	Link       *string       `json:"link"`
	ParentID   *int64        `json:"parent_id"`
	Depth      int           `json:"depth"`
	Icon       *string       `json:"icon"`
	AdminRoute bool          `json:"admin_route"`
	Children   []SidebarNode `json:"children"`
}

type menuRoleRow struct {
	MenuItemID int64 `db:"menu_item_id"`
	RoleID     int64 `db:"role_id"`
}

// Tree returns the role-filtered nested sidebar menu tree for user (or nil if guest).
func Tree(ctx context.Context, user *models.User) ([]SidebarNode, error) {
	if user == nil {
		return []SidebarNode{}, nil
	}

	roles, err := user.LoadRoles(ctx)
	if err != nil {
		return nil, err
	}
	isAdmin := user.IsAdministrator
	roleIDs := make([]int64, 0, len(roles))
	for _, r := range roles {
		roleIDs = append(roleIDs, r.ID)
	}

	items, err := model.Query[models.MenuItem]().
		WhereNull("deleted_at").
		OrderBy("lft").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	pivotRows, err := db.Table("menu_item_role").
		Select("menu_item_id", "role_id").
		Get[menuRoleRow](ctx)
	if err != nil {
		return nil, err
	}
	itemRoles := map[int64][]int64{}
	for _, row := range pivotRows {
		itemRoles[row.MenuItemID] = append(itemRoles[row.MenuItemID], row.RoleID)
	}

	allowed := make([]models.MenuItem, 0, len(items))
	for _, item := range items {
		if isAdmin {
			allowed = append(allowed, item)
			continue
		}
		if item.AdminRoute {
			continue
		}
		assigned := itemRoles[item.ID]
		if len(assigned) == 0 {
			allowed = append(allowed, item)
			continue
		}
		for _, rid := range assigned {
			if slices.Contains(roleIDs, rid) {
				allowed = append(allowed, item)
				break
			}
		}
	}

	return buildTree(allowed, nil), nil
}

// AllWithRoles returns a flat ordered list of non-deleted menu items with roles loaded.
func AllWithRoles(ctx context.Context) ([]models.MenuItem, error) {
	items, err := model.Query[models.MenuItem]().
		WhereNull("deleted_at").
		OrderBy("lft").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	roles, err := model.Query[models.Role]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	roleMap := map[int64]models.Role{}
	for _, r := range roles {
		roleMap[r.ID] = r
	}

	pivotRows, err := db.Table("menu_item_role").Select("menu_item_id", "role_id").Get[menuRoleRow](ctx)
	if err != nil {
		return nil, err
	}
	itemRoles := map[int64][]models.Role{}
	for _, row := range pivotRows {
		if r, exists := roleMap[row.RoleID]; exists {
			itemRoles[row.MenuItemID] = append(itemRoles[row.MenuItemID], r)
		}
	}

	for i := range items {
		items[i].Roles = itemRoles[items[i].ID]
		if items[i].Roles == nil {
			items[i].Roles = []models.Role{}
		}
	}
	return items, nil
}

// NestedItems returns a nested tree of models.MenuItem for the admin reorder UI.
func NestedItems(ctx context.Context) ([]models.MenuItem, error) {
	flat, err := AllWithRoles(ctx)
	if err != nil {
		return nil, err
	}
	return buildModelTree(flat, nil), nil
}

// SaveReorder recalculates parent_id, lft, rgt, and depth nested set values.
func SaveReorder(ctx context.Context, nodes []ReorderNode) error {
	now := time.Now().UTC()
	counter := 1

	var walk func(tctx context.Context, list []ReorderNode, parentID *int64, depth int) error
	walk = func(tctx context.Context, list []ReorderNode, parentID *int64, depth int) error {
		for _, node := range list {
			lft := counter
			counter++
			if err := walk(tctx, node.Children, &node.ID, depth+1); err != nil {
				return err
			}
			rgt := counter
			counter++

			vals := db.Values{
				"parent_id":  parentID,
				"lft":        lft,
				"rgt":        rgt,
				"depth":      depth,
				"updated_at": now,
			}
			if _, err := db.Table("menu_items").WhereEq("id", node.ID).Update(tctx, vals); err != nil {
				return err
			}
		}
		return nil
	}

	return db.Transaction(ctx, func(tx context.Context) error {
		return walk(tx, nodes, nil, 0)
	})
}

func buildTree(items []models.MenuItem, parentID *int64) []SidebarNode {
	var out []SidebarNode
	for _, it := range items {
		if !sameParent(it.ParentID, parentID) {
			continue
		}
		id := it.ID
		depth := 0
		if it.Depth != nil {
			depth = *it.Depth
		}
		children := buildTree(items, &id)
		if children == nil {
			children = []SidebarNode{}
		}
		out = append(out, SidebarNode{
			ID:         it.ID,
			Name:       it.Name,
			Grouping:   it.Grouping,
			Type:       it.Type,
			Link:       it.Link,
			ParentID:   it.ParentID,
			Depth:      depth,
			Icon:       it.Icon,
			AdminRoute: it.AdminRoute,
			Children:   children,
		})
	}
	if out == nil {
		return []SidebarNode{}
	}
	return out
}

func buildModelTree(items []models.MenuItem, parentID *int64) []models.MenuItem {
	var out []models.MenuItem
	for _, it := range items {
		if !sameParent(it.ParentID, parentID) {
			continue
		}
		id := it.ID
		cp := it
		cp.Children = buildModelTree(items, &id)
		if cp.Children == nil {
			cp.Children = []models.MenuItem{}
		}
		out = append(out, cp)
	}
	if out == nil {
		return []models.MenuItem{}
	}
	return out
}

func sameParent(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
