package paginate

import (
	"fmt"
	"math"
	"net/url"
	"strconv"

	"go.laravel.com/web"
)

type Response[T any] struct {
	Data         []T     `json:"data"`
	CurrentPage  int     `json:"current_page"`
	LastPage     int     `json:"last_page"`
	Total        int64   `json:"total"`
	From         *int64  `json:"from"`
	To           *int64  `json:"to"`
	Path         string  `json:"path"`
	PerPage      int     `json:"per_page"`
	NextPageURL  *string `json:"next_page_url"`
	PrevPageURL  *string `json:"prev_page_url"`
	FirstPageURL *string `json:"first_page_url"`
	LastPageURL  *string `json:"last_page_url"`
	PageName     string  `json:"page_name"`
}

func Params(r *web.Request, defaultPerPage int) (page, perPage, offset int) {
	q := r.URL.Query()
	page = parseInt(q.Get("page"), 1)
	if page < 1 {
		page = 1
	}
	rawPerPage := q.Get("perPage")
	if rawPerPage == "" {
		rawPerPage = q.Get("per_page")
	}
	perPage = parseInt(rawPerPage, defaultPerPage)
	if perPage < 1 {
		perPage = defaultPerPage
	}
	if perPage > 100 {
		perPage = 100
	}
	offset = (page - 1) * perPage
	return page, perPage, offset
}

func Build[T any](r *web.Request, items []T, total int64, page, perPage int) Response[T] {
	if items == nil {
		items = []T{}
	}
	lastPage := int(math.Ceil(float64(total) / float64(perPage)))
	if lastPage < 1 {
		lastPage = 1
	}
	var from, to *int64
	if total > 0 && len(items) > 0 {
		f := int64((page-1)*perPage + 1)
		t := f + int64(len(items)) - 1
		from = &f
		to = &t
	}

	basePath := r.URL.Path
	pageURL := func(p int) *string {
		q := url.Values{}
		for k, vs := range r.URL.Query() {
			if k == "page" {
				continue
			}
			for _, v := range vs {
				q.Add(k, v)
			}
		}
		q.Set("page", strconv.Itoa(p))
		s := fmt.Sprintf("%s?%s", basePath, q.Encode())
		return &s
	}

	var next, prev *string
	if page < lastPage {
		next = pageURL(page + 1)
	}
	if page > 1 {
		prev = pageURL(page - 1)
	}

	return Response[T]{
		Data:         items,
		CurrentPage:  page,
		LastPage:     lastPage,
		Total:        total,
		From:         from,
		To:           to,
		Path:         basePath,
		PerPage:      perPage,
		NextPageURL:  next,
		PrevPageURL:  prev,
		FirstPageURL: pageURL(1),
		LastPageURL:  pageURL(lastPage),
		PageName:     "page",
	}
}

func parseInt(s string, fallback int) int {
	if s == "" {
		return fallback
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return v
}
