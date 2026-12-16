package pdf_test

import (
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/crenspire/laravel-go-pdf"
)

// Invoice is the data the test views render.
type Invoice struct {
	Number string
	Total  string
}

var invoice = Invoice{Number: "INV-7", Total: "$42.00"}

// appViews are the test application's views.
var appViews = fstest.MapFS{
	"invoice.html": {Data: []byte(`<!DOCTYPE html><html><head><title>{{.Number}}</title></head><body><h1>Invoice {{.Number}}</h1><p>Total: {{.Total}}</p></body></html>`)},
	"footer.html":  {Data: []byte(`<p>{{.Number}} page <span class="pageNumber"></span></p>`)},
}

// billing is a package of the test application's own that ships a namespaced
// view, as a real package would.
type billing struct{}

func (billing) Register(app *laravel.Registrar) error {
	app.Views("billing", fstest.MapFS{
		"invoice.html": {Data: []byte(`<!DOCTYPE html><html><head></head><body><h1>Billing {{.Number}}</h1></body></html>`)},
	})

	return nil
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{pdf.New(), billing{}},
		Views:    appViews,
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/invoice/download", func(r *web.Request) *web.Response {
					return pdf.View("invoice", invoice).Name("invoice-7.pdf").Download(r)
				})
				route.Get("/invoice/inline", func(r *web.Request) *web.Response {
					return pdf.View("invoice", invoice).Name("invoice-7.pdf").Inline(r)
				})
				route.Get("/invoice/save", func(r *web.Request) *web.Response {
					if err := pdf.View("invoice", invoice).Save(r, "", "invoices/7.pdf"); err != nil {
						return web.Fail(err)
					}

					return web.Text("saved")
				})
				route.Get("/invoice/queue", func(r *web.Request) *web.Response {
					if _, err := pdf.View("invoice", invoice).Format("Letter").Queue(r, "local", "invoices/7.pdf"); err != nil {
						return web.Fail(err)
					}

					return web.Text("queued")
				})
			},
		},
	}, with...)
}

func must(t testing.TB, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
