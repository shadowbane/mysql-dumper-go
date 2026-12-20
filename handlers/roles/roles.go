package roles

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/paginate"
	"app/models"
	"app/policies"
)

func readOnlyPermissions() map[string]bool {
	return map[string]bool{
		"create": false,
		"read":   true,
		"update": false,
		"delete": false,
	}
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
		"permissions": readOnlyPermissions(),
		"filters":     map[string]string{"search": search},
	})
}
