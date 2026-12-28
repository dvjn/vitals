package imports

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/str"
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
	Kind  string        `json:"kind"`
	Files []*web.Upload `json:"files"`
}

func (f *NewImport) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Kind, rule.Required, rule.In(archives.Kinds...)),
		rule.Field(&f.Files, rule.Required, rule.Each(rule.File, rule.Func(acceptedUpload))),
	)
}

// acceptedUpload takes a zip for any kind, and for Strava also its original
// activity files, plain or gzipped.
func acceptedUpload(ctx context.Context, field validation.Field) error {
	file, ok := field.File()
	if !ok {
		return nil
	}
	if file.Extension() == "zip" {
		return nil
	}
	if kind := field.Other("kind").String(); kind == archives.Strava {
		if archives.ActivityFile(file.Name()) {
			return nil
		}
		return field.Fail("Choose a zip, or FIT, GPX or TCX files.")
	}
	return field.Fail("Choose a zip archive.")
}

// Store keeps the uploaded files, each in its own numbered directory under
// the import's, and queues reading them.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewImport]()
	if err != nil {
		return web.Fail(err)
	}
	dir := "imports/" + str.Random(40)
	var size int64
	for i, upload := range form.Files {
		if _, err := upload.StoreAs(r, storage.From(r), fmt.Sprintf("%s/%d", dir, i), safeName(upload.Name)); err != nil {
			return web.Fail(err)
		}
		size += upload.Size
	}
	imp := models.Import{
		UserID: models.CurrentUser(r).ID,
		Kind:   form.Kind,
		Name:   uploadsName(form.Files),
		Size:   size,
		Path:   dir,
		Status: models.ImportQueued,
	}
	if err := model.Create(r, &imp); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.RunImport{ImportID: imp.ID}); err != nil {
		if failErr := archives.FailQueued(r, imp.ID); failErr != nil {
			err = errors.Join(err, failErr)
		}
		return web.Fail(err)
	}
	return web.Redirect("/imports")
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._ -]+`)

// safeName is an uploaded file's name made safe to store under: its base
// name, with anything but letters, digits, dots, dashes, underscores and
// spaces replaced.
func safeName(name string) string {
	name = unsafeName.ReplaceAllString(path.Base(strings.ReplaceAll(name, "\\", "/")), "_")
	name = strings.TrimLeft(name, ". ")
	if name == "" {
		return "upload"
	}
	return name
}

// uploadsName names an import by its first file, and how many more came
// with it.
func uploadsName(files []*web.Upload) string {
	name := path.Base(files[0].Name)
	if more := len(files) - 1; more > 0 {
		name += fmt.Sprintf(" and %d more", more)
	}
	return name
}
