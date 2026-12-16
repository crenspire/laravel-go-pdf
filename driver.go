package pdf

import (
	"context"
	"errors"
)

// Driver turns a rendered HTML document into PDF bytes. The package ships
// [ChromeDriver], [GotenbergDriver], and [FakeDriver]. To add another, such as
// one that runs wkhtmltopdf, implement Driver and add it to Config.Drivers:
//
//	type Wkhtmltopdf struct{}
//
//	func (Wkhtmltopdf) Generate(ctx context.Context, doc *pdf.Document) ([]byte, error) {
//		// Write doc.HTML to a file, then run wkhtmltopdf with the
//		// process package and read the PDF it writes...
//	}
//
// Generate receives the context of the request, job, or command that asked
// for the document, so run processes and HTTP requests with it.
type Driver interface {
	Generate(ctx context.Context, doc *Document) ([]byte, error)
}

// SaveRecorder is a [Driver] that wants to know where documents are saved,
// such as [FakeDriver], so tests can assert on it. [Builder.Save] calls
// RecordSaved after it writes the file.
type SaveRecorder interface {
	RecordSaved(ctx context.Context, disk, path string, doc *Document)
}

// Document is what a driver prints: the rendered HTML and the page settings.
type Document struct {
	// HTML is the complete document to print.
	HTML string
	// Header and Footer are HTML documents repeated at the top and bottom of
	// each page, or empty. Drivers that can't print them return
	// [ErrUnsupported].
	Header string
	// Footer is the HTML printed at the bottom of each page. See Header.
	Footer string
	// Name is the file name the document is downloaded or shown as.
	Name string
	// Options are the page settings, with the application's default format
	// filled in.
	Options Options
	// View and Data are the view that rendered HTML and the data passed to
	// it, or empty for a document built with [HTML]. Drivers ignore them,
	// and fakes record them for assertions.
	View string
	// Data is the data the view received. See View.
	Data any
}

// ErrUnsupported is returned by a driver asked for something it can't print,
// such as the chrome driver asked for a header.
var ErrUnsupported = errors.New("pdf: the driver doesn't support this")

// ErrChromeNotFound is returned by the chrome driver when no Chrome or
// Chromium binary is installed where it looked.
var ErrChromeNotFound = errors.New("pdf: no Chrome or Chromium binary was found: install Chromium, set PDF_CHROME_PATH to its binary, or set PDF_DRIVER=gotenberg")
