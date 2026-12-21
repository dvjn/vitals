// Package lists pages and searches lists that can grow without bound.
package lists

import (
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/pagination"
	"go.laravel.com/web"
)

// PageSize is how many rows a list page shows at a time.
const PageSize = 50

// Search is the text a list page is narrowed by, from ?q=.
func Search(r *web.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("q"))
}

// Matching narrows a query to the rows where one of the columns contains the
// text; no text matches every row.
func Matching(q *db.Query, text string, columns ...string) *db.Query {
	if text == "" {
		return q
	}
	return q.WhereGroup(func(q *db.Query) *db.Query {
		for _, column := range columns {
			q = q.OrWhereRaw(column+" ilike ?", containing(text))
		}
		return q
	})
}

func containing(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
}

// Page is one page of a list, whose links to the other pages keep the search.
func Page[T any](p *pagination.Paginator[T], search string) *pagination.Paginator[T] {
	return p.Appends(url.Values{"q": {search}})
}
