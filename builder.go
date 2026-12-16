package pdf

import (
	"context"
	"errors"
	"fmt"
	"mime"

	"go.laravel.com/config"
	"go.laravel.com/queue"
	"go.laravel.com/storage"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

// DefaultName is the file name of a document that doesn't choose one with
// [Builder.Name].
const DefaultName = "document.pdf"

// Spec describes a document to generate: what to render and how to print it.
// A [Builder] holds one, and [GenerateJob] carries one through the queue.
type Spec struct {
	// View is the name of the view to render, such as invoices.show or
	// billing::invoice. HTML is used when View is empty.
	View string `json:"view,omitzero"`
	// Data is the data passed to View, HeaderView, and FooterView.
	Data any `json:"data,omitzero"`
	// HTML is the document's markup, for a document without a view.
	HTML string `json:"html,omitzero"`
	// Header is HTML repeated at the top of each page.
	Header string `json:"header,omitzero"`
	// HeaderView is a view rendered with Data for the header. It replaces
	// Header.
	HeaderView string `json:"header_view,omitzero"`
	// Footer is HTML repeated at the bottom of each page.
	Footer string `json:"footer,omitzero"`
	// FooterView is a view rendered with Data for the footer. It replaces
	// Footer.
	FooterView string `json:"footer_view,omitzero"`
	// Name is the file name of the document, DefaultName when empty.
	Name string `json:"name,omitzero"`
	// Driver names the driver that prints the document, or the
	// application's PDF_DRIVER when empty.
	Driver string `json:"driver,omitzero"`
	// Options are the page settings.
	Options Options `json:"options,omitzero"`
}

// Builder builds a PDF document with a fluent API. Start one with [View] or
// [HTML], chain page settings, then finish with [Builder.Download],
// [Builder.Inline], [Builder.Save], [Builder.Bytes], or [Builder.Queue].
// Each setting changes the builder and returns it.
type Builder struct {
	spec Spec
	err  error
}

// View starts a document rendered from the view named name with data, as
// web.View renders a page. Package views work too, such as
// pdf.View("billing::invoice", invoice).
//
// Views render without a request when the document is generated in a job or
// command, so give a document a layout of its own that doesn't call the
// request's helpers (csrfField, auth, head).
func View(name string, data any) *Builder {
	return &Builder{spec: Spec{View: name, Data: data}}
}

// HTML starts a document from a complete HTML document.
func HTML(html string) *Builder {
	return &Builder{spec: Spec{HTML: html}}
}

// FromSpec starts a document from spec, such as one a job carried.
func FromSpec(spec Spec) *Builder {
	return &Builder{spec: spec}
}

// Spec returns what the builder describes.
func (b *Builder) Spec() Spec {
	return b.spec
}

// Format sets the paper format, such as A4, A3, Letter, or Legal.
func (b *Builder) Format(format string) *Builder {
	if _, _, err := paperSize(format); err != nil {
		b.fail(fmt.Errorf("pdf: the format is %w", err))
	}
	b.spec.Options.Format = format
	b.spec.Options.Width, b.spec.Options.Height = 0, 0

	return b
}

// PaperSize sets a custom paper size in unit (Millimeters, Centimeters,
// Inches, Points, or Pixels), which replaces the format.
func (b *Builder) PaperSize(width, height float64, unit string) *Builder {
	w, err := millimeters(width, unit)
	if err != nil {
		b.fail(err)
	}
	h, _ := millimeters(height, unit)
	if err == nil && (w <= 0 || h <= 0) {
		b.fail(errors.New("pdf: the paper size must be larger than zero"))
	}
	b.spec.Options.Width, b.spec.Options.Height = w, h

	return b
}

// Landscape turns the paper sideways.
func (b *Builder) Landscape() *Builder {
	b.spec.Options.Landscape = true

	return b
}

// Portrait keeps the paper upright, which is the default.
func (b *Builder) Portrait() *Builder {
	b.spec.Options.Landscape = false

	return b
}

// Margins sets the page margins in unit (Millimeters, Centimeters, Inches,
// Points, or Pixels), in CSS order:
//
//	pdf.View("invoices.show", invoice).Margins(20, 15, 20, 15, pdf.Millimeters)
func (b *Builder) Margins(top, right, bottom, left float64, unit string) *Builder {
	var margins Margins
	for _, side := range []struct {
		value float64
		into  *float64
	}{{top, &margins.Top}, {right, &margins.Right}, {bottom, &margins.Bottom}, {left, &margins.Left}} {
		mm, err := millimeters(side.value, unit)
		if err != nil {
			b.fail(err)
			return b
		}
		if mm < 0 {
			b.fail(errors.New("pdf: margins can't be negative"))
			return b
		}
		*side.into = mm
	}
	b.spec.Options.Margins = &margins

	return b
}

// PreferCSSPageSize lets an @page size rule in the document's CSS decide the
// paper size.
func (b *Builder) PreferCSSPageSize() *Builder {
	b.spec.Options.PreferCSSPageSize = true

	return b
}

// Header sets HTML printed at the top of each page. With the gotenberg driver
// it may hold the elements Chrome fills in: <span class="pageNumber"></span>,
// totalPages, date, title, and url. The chrome driver can't print headers.
func (b *Builder) Header(html string) *Builder {
	b.spec.Header, b.spec.HeaderView = html, ""

	return b
}

// HeaderView renders the view named name with the document's data for the
// header. See [Builder.Header].
func (b *Builder) HeaderView(name string) *Builder {
	b.spec.Header, b.spec.HeaderView = "", name

	return b
}

// Footer sets HTML printed at the bottom of each page. See [Builder.Header].
func (b *Builder) Footer(html string) *Builder {
	b.spec.Footer, b.spec.FooterView = html, ""

	return b
}

// FooterView renders the view named name with the document's data for the
// footer. See [Builder.Header].
func (b *Builder) FooterView(name string) *Builder {
	b.spec.Footer, b.spec.FooterView = "", name

	return b
}

// Name sets the file name that browsers and downloads use, such as
// invoice.pdf.
func (b *Builder) Name(name string) *Builder {
	b.spec.Name = name

	return b
}

// Driver prints this document with the driver named name instead of the
// application's PDF_DRIVER.
func (b *Builder) Driver(name string) *Builder {
	b.spec.Driver = name

	return b
}

// fail keeps the first error of a setting, for the document to return.
func (b *Builder) fail(err error) {
	if b.err == nil {
		b.err = err
	}
}

// Bytes generates the document and returns the PDF.
func (b *Builder) Bytes(ctx context.Context) ([]byte, error) {
	_, data, err := b.generate(ctx)

	return data, err
}

// Download generates the document and returns a response that the browser
// saves as a file named after [Builder.Name]. When generating fails, the
// response is the error's, as web.Fail renders it.
func (b *Builder) Download(r *web.Request) *web.Response {
	return b.respond(r, "attachment")
}

// Inline generates the document and returns a response that the browser
// shows in its PDF viewer. See [Builder.Download].
func (b *Builder) Inline(r *web.Request) *web.Response {
	return b.respond(r, "inline")
}

func (b *Builder) respond(r *web.Request, kind string) *web.Response {
	doc, data, err := b.generate(r)
	if err != nil {
		return web.Fail(err)
	}

	res := web.Text("")
	res.Body = data

	return res.
		WithHeader("Content-Type", "application/pdf").
		WithHeader("Content-Disposition", disposition(kind, doc.Name))
}

// Save generates the document and writes it to path on the storage disk
// named disk, or on the default disk when disk is empty:
//
//	err := pdf.View("invoices.show", invoice).Save(ctx, "s3", "invoices/1.pdf")
func (b *Builder) Save(ctx context.Context, disk, path string) error {
	doc, data, err := b.generate(ctx)
	if err != nil {
		return err
	}

	target := storage.From(ctx)
	if disk == "" {
		disk = config.From(ctx).Filesystems.Default
	} else {
		target = target.Disk(disk)
	}
	if err := target.Put(ctx, path, data); err != nil {
		return fmt.Errorf("pdf: the document can't be saved to %s on the %s disk: %w", path, disk, err)
	}

	if recorder, ok := b.driver(ctx).(SaveRecorder); ok {
		recorder.RecordSaved(ctx, disk, path, doc)
	}

	return nil
}

// Job returns a queued job that generates the document and saves it to path
// on disk, for dispatching with options of your own:
//
//	_, err := queue.OnQueue("pdfs").Dispatch(r, pdf.View("reports.monthly", report).Job("s3", "reports/2026-11.pdf"))
//
// The job stores the view's data as JSON, so the view reads it as a map: pass
// data whose fields the view reads by name, rather than values whose methods
// the view calls.
func (b *Builder) Job(disk, path string) GenerateJob {
	return GenerateJob{Spec: b.spec, Disk: disk, Path: path}
}

// Queue dispatches a job that generates the document and saves it to path on
// disk, so a request doesn't wait for printing. See [Builder.Job].
func (b *Builder) Queue(ctx context.Context, disk, path string) (queue.JobID, error) {
	if b.err != nil {
		return "", b.err
	}

	return queue.Dispatch(ctx, b.Job(disk, path))
}

// Document renders the views and returns what the driver would print,
// without printing it.
func (b *Builder) Document(ctx context.Context) (*Document, error) {
	if b.err != nil {
		return nil, b.err
	}

	body, err := b.render(ctx, b.spec.View, b.spec.HTML)
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, errors.New("pdf: the document is empty: start it with pdf.View or pdf.HTML")
	}
	header, err := b.render(ctx, b.spec.HeaderView, b.spec.Header)
	if err != nil {
		return nil, err
	}
	footer, err := b.render(ctx, b.spec.FooterView, b.spec.Footer)
	if err != nil {
		return nil, err
	}

	options := b.spec.Options
	if options.Format == "" && (options.Width <= 0 || options.Height <= 0) {
		options.Format = From(ctx).Config().Format
	}
	if _, _, err := options.PaperSize(); err != nil {
		return nil, fmt.Errorf("pdf: the format is %w", err)
	}

	name := b.spec.Name
	if name == "" {
		name = DefaultName
	}

	return &Document{
		HTML:    body,
		Header:  header,
		Footer:  footer,
		Name:    name,
		Options: options,
		View:    b.spec.View,
		Data:    b.spec.Data,
	}, nil
}

// render renders the view named name, or returns html when name is empty.
func (b *Builder) render(ctx context.Context, name, html string) (string, error) {
	if name == "" {
		return html, nil
	}

	rendered, err := view.Render(ctx, name, b.spec.Data)
	if err != nil {
		return "", fmt.Errorf("pdf: the view %s can't be rendered: %w", name, err)
	}

	return string(rendered), nil
}

func (b *Builder) driver(ctx context.Context) Driver {
	driver, _ := From(ctx).Driver(b.spec.Driver)

	return driver
}

func (b *Builder) generate(ctx context.Context) (*Document, []byte, error) {
	doc, err := b.Document(ctx)
	if err != nil {
		return nil, nil, err
	}
	driver, err := From(ctx).Driver(b.spec.Driver)
	if err != nil {
		return nil, nil, err
	}

	data, err := driver.Generate(ctx, doc)
	if err != nil {
		return nil, nil, err
	}

	return doc, data, nil
}

// disposition returns a Content-Disposition header value for name.
func disposition(kind, name string) string {
	if value := mime.FormatMediaType(kind, map[string]string{"filename": name}); value != "" {
		return value
	}

	return mime.FormatMediaType(kind, map[string]string{"filename": DefaultName})
}
