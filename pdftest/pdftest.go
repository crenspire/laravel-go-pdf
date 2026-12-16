// Package pdftest replaces an application's PDF driver with a fake that
// records each document instead of printing it, and asserts on what was
// generated and saved:
//
//	func TestInvoicesDownloadAsPDF(t *testing.T) {
//		client := tests.New(t)
//		pdfs := pdftest.New(t, client)
//
//		client.Get("/invoices/1/pdf").AssertOK().AssertDownload("invoice-1.pdf")
//
//		pdfs.AssertGenerated(func(doc pdf.Document) bool {
//			return doc.View == "invoices.show" && doc.Options.Format == "A4"
//		})
//	}
//
// The fake renders views as the real drivers do, so a view that fails to
// render still fails the test, and it returns a blank PDF of the document's
// paper size.
package pdftest

import (
	"context"
	"fmt"
	"html"
	"slices"
	"strings"
	"testing"

	"github.com/crenspire/laravel-go-pdf"
)

// Fake is a [pdf.FakeDriver] with assertions that report to a test. It's safe
// for concurrent use.
type Fake struct {
	*pdf.FakeDriver

	t testing.TB
}

// New installs a [Fake] on the application that client tests, for every
// driver name, until the test ends, and returns it. Assertions report to t.
func New(t testing.TB, client interface{ Context() context.Context }) *Fake {
	t.Helper()

	f := &Fake{FakeDriver: &pdf.FakeDriver{}, t: t}
	restore := pdf.From(client.Context()).Fake(f)
	t.Cleanup(restore)

	return f
}

// FailWith makes every print fail with err, to test how the application
// handles a failure, and returns f.
func (f *Fake) FailWith(err error) *Fake {
	f.Err = err

	return f
}

// AssertGenerated fails the test unless a document was generated, or, with a
// match function, unless match returns true for at least one document.
func (f *Fake) AssertGenerated(match ...func(doc pdf.Document) bool) {
	f.t.Helper()

	docs := f.Documents()
	if len(docs) == 0 {
		f.t.Errorf("pdftest: want a generated PDF, but none was generated")
		return
	}
	if len(match) > 0 && !slices.ContainsFunc(docs, match[0]) {
		f.t.Errorf("pdftest: none of the %d generated PDFs matches:\n%s", len(docs), describe(docs))
	}
}

// AssertGeneratedCount fails the test unless exactly count documents were
// generated.
func (f *Fake) AssertGeneratedCount(count int) {
	f.t.Helper()

	if got := len(f.Documents()); got != count {
		f.t.Errorf("pdftest: %d PDFs were generated, want %d", got, count)
	}
}

// AssertNothingGenerated fails the test if any document was generated.
func (f *Fake) AssertNothingGenerated() {
	f.t.Helper()

	if docs := f.Documents(); len(docs) > 0 {
		f.t.Errorf("pdftest: want no generated PDFs, but %d were generated:\n%s", len(docs), describe(docs))
	}
}

// AssertViewIs fails the test unless a document was rendered from the view
// named name.
func (f *Fake) AssertViewIs(name string) {
	f.t.Helper()

	if !slices.ContainsFunc(f.Documents(), func(doc pdf.Document) bool { return doc.View == name }) {
		f.t.Errorf("pdftest: no PDF was rendered from the view %s:\n%s", name, describe(f.Documents()))
	}
}

// AssertSee fails the test unless a generated document's HTML contains text,
// whether or not the view escaped it.
func (f *Fake) AssertSee(text string) {
	f.t.Helper()

	escaped := html.EscapeString(text)
	if !slices.ContainsFunc(f.Documents(), func(doc pdf.Document) bool {
		return strings.Contains(doc.HTML, text) || strings.Contains(doc.HTML, escaped)
	}) {
		f.t.Errorf("pdftest: no generated PDF contains %q", text)
	}
}

// AssertSaved fails the test unless a document was saved to path on the disk
// named disk (the default disk's name when the application passed ""), and,
// with a match function, unless match returns true for it.
func (f *Fake) AssertSaved(disk, path string, match ...func(doc pdf.Document) bool) {
	f.t.Helper()

	for _, saved := range f.Saves() {
		if saved.Disk == disk && saved.Path == path && (len(match) == 0 || match[0](saved.Document)) {
			return
		}
	}
	f.t.Errorf("pdftest: no matching PDF was saved to %s on the %s disk; saved: %s", path, disk, describeSaves(f.Saves()))
}

// AssertNotSaved fails the test if a document was saved to path on disk.
func (f *Fake) AssertNotSaved(disk, path string) {
	f.t.Helper()

	for _, saved := range f.Saves() {
		if saved.Disk == disk && saved.Path == path {
			f.t.Errorf("pdftest: a PDF was saved to %s on the %s disk", path, disk)
			return
		}
	}
}

func describe(docs []pdf.Document) string {
	if len(docs) == 0 {
		return "  (none)"
	}
	lines := make([]string, len(docs))
	for i, doc := range docs {
		source := "HTML"
		if doc.View != "" {
			source = "view " + doc.View
		}
		lines[i] = fmt.Sprintf("  %s from %s, %s", doc.Name, source, pageOf(doc.Options))
	}

	return strings.Join(lines, "\n")
}

func pageOf(o pdf.Options) string {
	page := o.Format
	if o.Width > 0 && o.Height > 0 {
		page = fmt.Sprintf("%gx%gmm", o.Width, o.Height)
	}
	if o.Landscape {
		page += " landscape"
	}

	return page
}

func describeSaves(saves []pdf.Saved) string {
	if len(saves) == 0 {
		return "none"
	}
	parts := make([]string, len(saves))
	for i, saved := range saves {
		parts[i] = saved.Disk + ":" + saved.Path
	}

	return strings.Join(parts, ", ")
}
