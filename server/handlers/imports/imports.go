package imports

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/archives"
	"app/handlers/lists"
	"app/jobs"
	"app/models"
)

// Index lists the person's imports, newest first, a page at a time, narrowed
// by ?q= on the archive's name.
func Index(r *web.Request) *web.Response {
	search := lists.Search(r)
	imports, err := lists.Matching(db.Table("imports"), search, "name").
		WhereEq("user_id", models.CurrentUser(r).ID).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Paginate[models.Import](r, r.Page(lists.PageSize))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Imports", inertia.Props{
		"imports": lists.Page(imports, search),
		"q":       search,
	})
}

type NewImport struct {
	Kind    string      `json:"kind"`
	Archive *web.Upload `json:"archive"`
}

func (f *NewImport) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.In(archives.Kinds...)),
		rule.Field(&f.Archive, rule.Required, rule.File, rule.Mimes("zip")),
	)
}

// Store keeps an uploaded archive and queues reading it.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewImport]()
	if err != nil {
		return web.Fail(err)
	}
	path, err := form.Archive.Store(r, storage.From(r), "imports")
	if err != nil {
		return web.Fail(err)
	}
	imp := models.Import{
		UserID: models.CurrentUser(r).ID,
		Kind:   form.Kind,
		Name:   form.Archive.Name,
		Size:   form.Archive.Size,
		Path:   path,
		Status: models.ImportQueued,
	}
	if err := model.Create(r, &imp); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.RunImport{ImportID: imp.ID}); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/imports")
}
