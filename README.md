# PDF

<!-- crenspire:header -->
[![Go Reference](https://pkg.go.dev/badge/github.com/crenspire/laravel-go-pdf.svg)](https://pkg.go.dev/github.com/crenspire/laravel-go-pdf) ![Laravel Go 0.4](https://img.shields.io/badge/Laravel%20Go-0.4-ff2d20) ![Go 1.27+](https://img.shields.io/badge/go-1.27%2B-00add8) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Also available for Laravel Rust: [crenspire/laravel-rust-pdf](https://github.com/crenspire/laravel-rust-pdf).

<!-- crenspire:docs -->
**Documentation:** [crenspire.github.io/laravel-go-pdf](https://crenspire.github.io/laravel-go-pdf/)

Generate PDFs from your views in [Laravel Go](https://laravel.com/go), in the spirit of `spatie/laravel-pdf` and `barryvdh/laravel-dompdf`. You write the document as an ordinary `html/template` view, and a driver prints it with Chromium, either a headless Chrome on the same machine or a [Gotenberg](https://gotenberg.dev) server.

> [!NOTE]
> Laravel Go is in beta (0.x). This package targets `go.laravel.com` v0.4 and may need changes when the framework releases breaking changes.

- [Installation](#installation)
- [Configuration](#configuration)
- [Drivers](#drivers)
- [Creating PDFs](#creating-pdfs)
    - [Page settings](#page-settings)
    - [Headers and footers](#headers-and-footers)
- [Responding with a PDF](#responding-with-a-pdf)
- [Saving to storage](#saving-to-storage)
- [Queueing generation](#queueing-generation)
- [Deployment](#deployment)
    - [Docker and Gotenberg](#docker-and-gotenberg)
    - [Laravel Cloud](#laravel-cloud)
- [Writing a driver](#writing-a-driver)
- [Testing](#testing)
- [Roadmap](#roadmap)

## Installation

```shell
go get github.com/crenspire/laravel-go-pdf
```

List the package in `bootstrap/app.go`:

```go
import "github.com/crenspire/laravel-go-pdf"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{pdf.New()},
		// ...
	}
}
```

The package uses only the standard library and the framework. Run `go mod tidy` after adding it.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `PDF_DRIVER` | `chrome` | `chrome`, `gotenberg`, `fake`, or a driver of your own. |
| `PDF_FORMAT` | `A4` | Paper format of documents that don't choose one: `A0`–`A6`, `Letter`, `Legal`, `Tabloid`, `Ledger`. |
| `PDF_TIMEOUT` | `60s` | How long printing one document may take. |
| `PDF_CHROME_PATH` | found automatically | The Chrome or Chromium binary. |
| `PDF_CHROME_ARGS` | none | Extra Chrome flags, separated by commas, such as `--disable-dev-shm-usage`. |
| `PDF_CHROME_NO_SANDBOX` | `false` | Run Chrome with `--no-sandbox`, which it needs as root (common in containers). |
| `PDF_GOTENBERG_URL` | none | The Gotenberg server, such as `http://gotenberg:3000`. Required by the `gotenberg` driver. |
| `PDF_GOTENBERG_USERNAME`, `PDF_GOTENBERG_PASSWORD` | none | Basic auth for a Gotenberg server started with `--api-enable-basic-auth`. |

You may also change settings in code:

```go
pdf.New(func(cfg *pdf.Config) {
	cfg.Format = "Letter"
	cfg.ChromeArgs = append(cfg.ChromeArgs, "--font-render-hinting=none")
})
```

The application refuses to start when `PDF_DRIVER` names no driver, when `PDF_FORMAT` isn't a paper format, or when the `gotenberg` driver has no valid `PDF_GOTENBERG_URL`. A missing Chrome binary doesn't stop it, because a web server may never print: generating a PDF then returns `pdf.ErrChromeNotFound`, which says what to install or set.

To check a server, run the `pdf:check` command, which prints a sample document with the configured driver and optionally writes it to a file:

```shell
./app pdf:check storage/app/check.pdf
```

## Drivers

| Driver | Prints with | Headers and footers | Best for |
| --- | --- | --- | --- |
| `chrome` | A headless Chrome or Chromium binary run with Laravel's `process` package | No | Development, and servers where you install Chromium |
| `gotenberg` | A Gotenberg server, through Laravel's HTTP client | Yes, with page numbers | Production, especially containers |
| `fake` | Nothing: it records the document and returns a blank page | n/a | Tests and machines without a browser |

When `PDF_CHROME_PATH` isn't set, the `chrome` driver looks for `chromium`, `chromium-browser`, `google-chrome`, `google-chrome-stable`, `chrome`, and `chrome-headless-shell` in the `PATH`, then in the usual install locations on Linux, macOS, and Windows.

A single document may use another driver than the application's with `Driver`:

```go
pdf.View("reports.annual", report).Driver("gotenberg").Save(ctx, "s3", "reports/2026.pdf")
```

## Creating PDFs

Start a document from a view and its data, or from a string of HTML:

```go
doc := pdf.View("invoices.show", invoice)
doc := pdf.View("billing::invoice", invoice) // a package's view
doc := pdf.HTML("<h1>Hello</h1>")
```

A document is a whole HTML page. Link no stylesheets that the printer can't reach: inline your CSS in a `<style>` element, and embed images as `data:` URLs or link them by absolute URL.

When you generate a document from a queued job or a command, the view renders without a request, so the helpers that read the request (`csrfField`, `auth`, `head`) fail. Give your documents a small layout of their own that doesn't call them.

<a name="page-settings"></a>
### Page settings

Chain the page settings, then finish the document (see below):

```go
pdf.View("invoices.show", invoice).
	Format("A4").                                // A0–A6, Letter, Legal, Tabloid, Ledger
	Landscape().
	Margins(20, 15, 20, 15, pdf.Millimeters).    // top, right, bottom, left
	Name("invoice-42.pdf")
```

`PaperSize(4, 6, pdf.Inches)` sets a custom size instead of a format. Units are `pdf.Millimeters`, `pdf.Centimeters`, `pdf.Inches`, `pdf.Points`, and `pdf.Pixels`. Without `Margins`, Chromium's default margins apply. Backgrounds always print.

The settings become a CSS `@page` rule for the `chrome` driver, placed before your own styles, so an `@page` rule in your view still wins. With `PreferCSSPageSize()`, the `gotenberg` driver lets your `@page` size win too.

An invalid setting, such as an unknown format or unit, is returned as an error when the document is generated.

<a name="headers-and-footers"></a>
### Headers and footers

With the `gotenberg` driver, HTML repeats at the top and bottom of every page. Chromium fills in elements with the classes `pageNumber`, `totalPages`, `date`, `title`, and `url`:

```go
pdf.View("invoices.show", invoice).
	Margins(25, 15, 25, 15, pdf.Millimeters).
	Header(`<div style="font-size: 9px">ACME Inc.</div>`).
	FooterView("invoices.footer") // rendered with the invoice too
```

```html
<!-- resources/views/invoices/footer.html -->
<div style="font-size: 9px; text-align: right; width: 100%">
    Invoice {{.Number}} · Page <span class="pageNumber"></span> of <span class="totalPages"></span>
</div>
```

Leave margins large enough for the header and footer. Chromium prints them at a font size of zero unless you set one, so a fragment gets `font-size: 10px` by default, and a header that is a whole HTML document is sent as you wrote it. Headers can't load external stylesheets or images; use inline styles and `data:` URLs.

The `chrome` driver can't print headers and footers from the command line, so it returns `pdf.ErrUnsupported` for a document that has them.

## Responding with a PDF

`Download` responds with the PDF as a file to save, and `Inline` lets the browser show it:

```go
func Download(r *web.Request) *web.Response {
	invoice, err := model.Find[models.Invoice](r, r.PathValue("invoice"))
	if err != nil {
		return web.Fail(err)
	}

	return pdf.View("invoices.show", invoice).
		Name(fmt.Sprintf("invoice-%d.pdf", invoice.ID)).
		Download(r)
}
```

If generation fails, the response is the error's, as `web.Fail` renders it. For the bytes themselves, call `Bytes(ctx)`, for example to attach the PDF to an email.

## Saving to storage

`Save` writes the PDF to a storage disk. An empty disk name means the default disk:

```go
err := pdf.View("invoices.show", invoice).Save(ctx, "s3", "invoices/42.pdf")
```

## Queueing generation

Printing takes from a few hundred milliseconds to several seconds, so for anything that the user doesn't wait for, generate the document on a queue worker. `Queue` dispatches a `pdf.GenerateJob` that saves it to a disk:

```go
_, err := pdf.View("reports.monthly", report).Queue(r, "s3", "reports/2026-11.pdf")
```

For a queue, connection, or delay of your own, dispatch the job that `Job` returns:

```go
_, err := queue.OnQueue("pdfs").Dispatch(r, pdf.View("reports.monthly", report).Job("s3", "reports/2026-11.pdf"))
```

The job stores the view's data as JSON, so the view receives it as a map. Pass data the view reads by field name (`{{.Total}}`), not values whose methods the view calls. When you need models or methods, write a job of your own that loads the data and calls `Save`. The job tries three times and allows each attempt three minutes; if `PDF_TIMEOUT` is longer, write your own job.

## Deployment

<a name="docker-and-gotenberg"></a>
### Docker and Gotenberg

In containers, run Gotenberg beside your application rather than installing Chromium into your application's image. Your image stays small, and Chromium's memory use is limited to its own container:

```yaml
# compose.yaml
services:
  app:
    build: .
    environment:
      PDF_DRIVER: gotenberg
      PDF_GOTENBERG_URL: http://gotenberg:3000
    depends_on: [gotenberg]

  gotenberg:
    image: gotenberg/gotenberg:8
    command: ["gotenberg", "--api-timeout=60s"]
```

Don't expose Gotenberg to the internet: it prints any HTML it's sent, and may fetch the URLs in it. Keep it on a private network, or turn on its basic auth and set `PDF_GOTENBERG_USERNAME` and `PDF_GOTENBERG_PASSWORD`.

If you'd rather install Chromium into your image, set `PDF_CHROME_NO_SANDBOX=true` when the container runs as root, and add `--disable-dev-shm-usage` to `PDF_CHROME_ARGS` when `/dev/shm` is small:

```dockerfile
RUN apt-get update && apt-get install -y --no-install-recommends chromium fonts-liberation fonts-noto-color-emoji \
    && rm -rf /var/lib/apt/lists/*
ENV PDF_CHROME_PATH=/usr/bin/chromium PDF_CHROME_NO_SANDBOX=true PDF_CHROME_ARGS=--disable-dev-shm-usage
```

Either way, install the fonts your documents use, because the printer can only use fonts it has.

<a name="laravel-cloud"></a>
### Laravel Cloud

Don't count on a Chromium binary in your application's Cloud environment. Run Gotenberg as a service your application reaches privately (for example, on a container host of your choice), and set `PDF_DRIVER=gotenberg`, `PDF_GOTENBERG_URL`, and the basic auth variables in your environment. Save documents to Cloud Object Storage rather than the local disk, which belongs to one instance, and generate them on Cloud's managed queues with `Queue`, so requests don't wait on printing.

## Writing a driver

A driver turns a `*pdf.Document` (the rendered HTML, header, footer, and page settings) into PDF bytes:

```go
type Wkhtmltopdf struct{}

func (Wkhtmltopdf) Generate(ctx context.Context, doc *pdf.Document) ([]byte, error) {
	width, height, err := doc.Options.PaperSize() // in millimeters
	if err != nil {
		return nil, err
	}

	// Write doc.HTML to a temporary file, run wkhtmltopdf with
	// process.Run(ctx, ...), and return the PDF it writes...
}
```

Add it to `Config.Drivers` and select it with `PDF_DRIVER` or `Driver`:

```go
pdf.New(func(cfg *pdf.Config) {
	cfg.Drivers["wkhtmltopdf"] = Wkhtmltopdf{}
})
```

Run processes and HTTP requests with the `ctx` that `Generate` receives, so your tests can fake them with `processtest` and `httpclienttest`.

## Testing

`pdftest.New` replaces every driver with a fake that records each document and returns a blank PDF. Views still render, so a broken view still fails your test:

```go
import (
	"github.com/crenspire/laravel-go-pdf"
	"github.com/crenspire/laravel-go-pdf/pdftest"
)

func TestInvoicesDownloadAsPDF(t *testing.T) {
	client := tests.New(t)
	pdfs := pdftest.New(t, client)

	client.Get("/invoices/42/pdf").
		AssertOK().
		AssertHeader("Content-Type", "application/pdf").
		AssertDownload("invoice-42.pdf")

	pdfs.AssertViewIs("invoices.show")
	pdfs.AssertSee("Invoice 42")
	pdfs.AssertGenerated(func(doc pdf.Document) bool {
		return doc.Options.Format == "A4" && doc.Options.Landscape
	})
}
```

The fake also offers `AssertGeneratedCount`, `AssertNothingGenerated`, `AssertSaved(disk, path, match...)`, and `AssertNotSaved`, and `FailWith(err)` makes every print fail. Combine it with `laraveltest.FakeDisk` to check the saved file, and with `queuetest` to check that a `pdf.GenerateJob` was queued.

The package's own tests show how to test the real drivers without a browser or server: the `chrome` driver with a `processtest` fake that writes the PDF where `--print-to-pdf` says, and the `gotenberg` driver with an `httpclienttest` fake that inspects the multipart request.

## Roadmap

- A `wkhtmltopdf` driver, and a pure-Go driver for simple documents.
- Headers and footers for the `chrome` driver through the DevTools protocol.
- Gotenberg's other options: wait delays, emulated media type, PDF/A, metadata, and merging.
- Streaming large PDFs to storage instead of holding them in memory.

## More packages

This package is one of crenspire's community packages for Laravel Go. See them all at [github.com/crenspire](https://github.com/crenspire).

## License

MIT. See [LICENSE](LICENSE).
