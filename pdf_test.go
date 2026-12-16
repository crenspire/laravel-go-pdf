package pdf_test

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"github.com/crenspire/laravel-go-pdf"
	"github.com/crenspire/laravel-go-pdf/pdftest"
)

func TestADocumentDownloadsAsAPDF(t *testing.T) {
	client := newApp(t)
	pdfs := pdftest.New(t, client)

	res := client.Get("/invoice/download").
		AssertOK().
		AssertHeader("Content-Type", "application/pdf").
		AssertDownload("invoice-7.pdf")

	if !strings.HasPrefix(res.Body, "%PDF-") {
		t.Errorf("the body starts with %q, want a PDF", res.Body[:min(len(res.Body), 8)])
	}
	pdfs.AssertGeneratedCount(1)
	pdfs.AssertViewIs("invoice")
	pdfs.AssertSee("Invoice INV-7")
	pdfs.AssertGenerated(func(doc pdf.Document) bool {
		return doc.Name == "invoice-7.pdf" && doc.Options.Format == "A4" && !doc.Options.Landscape
	})
}

func TestADocumentShowsInline(t *testing.T) {
	client := newApp(t)
	pdftest.New(t, client)

	client.Get("/invoice/inline").
		AssertOK().
		AssertHeader("Content-Type", "application/pdf").
		AssertHeaderContains("Content-Disposition", "inline").
		AssertHeaderContains("Content-Disposition", "invoice-7.pdf")
}

func TestPageSettingsReachTheDriver(t *testing.T) {
	client := newApp(t)
	pdfs := pdftest.New(t, client)

	_, err := pdf.HTML("<p>Hello</p>").
		Format("letter").
		Landscape().
		Margins(1, 2, 1, 2, pdf.Centimeters).
		Header("<p>Header</p>").
		FooterView("footer").
		Bytes(client.Context())
	must(t, err)

	pdfs.AssertGenerated(func(doc pdf.Document) bool {
		m := doc.Options.Margins
		width, height, err := doc.Options.PaperSize()

		return err == nil && doc.Options.Landscape &&
			width == 279.4 && height == 215.9 &&
			m != nil && m.Top == 10 && m.Right == 20 && m.Bottom == 10 && m.Left == 20 &&
			doc.Header == "<p>Header</p>" &&
			strings.Contains(doc.Footer, `<span class="pageNumber"></span>`)
	})
}

func TestACustomPaperSize(t *testing.T) {
	client := newApp(t)
	pdfs := pdftest.New(t, client)

	data, err := pdf.HTML("<p>Label</p>").PaperSize(4, 6, pdf.Inches).Bytes(client.Context())
	must(t, err)

	if !bytes.Contains(data, []byte("/MediaBox [0 0 288.00 432.00]")) {
		t.Errorf("the fake PDF isn't 4x6in: %s", data)
	}
	pdfs.AssertGenerated(func(doc pdf.Document) bool {
		return math.Abs(doc.Options.Width-101.6) < 1e-9 && math.Abs(doc.Options.Height-152.4) < 1e-9
	})
}

func TestAPackageViewRenders(t *testing.T) {
	client := newApp(t)
	pdfs := pdftest.New(t, client)

	_, err := pdf.View("billing::invoice", invoice).Bytes(client.Context())
	must(t, err)

	pdfs.AssertViewIs("billing::invoice")
	pdfs.AssertSee("Billing INV-7")
}

func TestAMissingViewFails(t *testing.T) {
	client := newApp(t)
	pdfs := pdftest.New(t, client)

	if _, err := pdf.View("missing", nil).Bytes(client.Context()); err == nil {
		t.Fatal("want an error for a missing view")
	}
	pdfs.AssertNothingGenerated()
}

func TestInvalidSettingsFail(t *testing.T) {
	client := newApp(t)
	pdfs := pdftest.New(t, client)
	ctx := client.Context()

	if _, err := pdf.HTML("<p>x</p>").Format("B7").Bytes(ctx); err == nil {
		t.Error("want an error for an unknown format")
	}
	if _, err := pdf.HTML("<p>x</p>").Margins(1, 1, 1, 1, "furlongs").Bytes(ctx); err == nil {
		t.Error("want an error for an unknown unit")
	}
	if _, err := pdf.HTML("").Bytes(ctx); err == nil {
		t.Error("want an error for an empty document")
	}
	pdfs.AssertNothingGenerated()
}

func TestADocumentSavesToADisk(t *testing.T) {
	client := newApp(t, laraveltest.FakeDisk("local"))
	pdfs := pdftest.New(t, client)

	client.Get("/invoice/save").AssertOK()

	client.Disk("local").AssertExists("invoices/7.pdf")
	pdfs.AssertSaved("local", "invoices/7.pdf", func(doc pdf.Document) bool { return doc.View == "invoice" })
	pdfs.AssertNotSaved("public", "invoices/7.pdf")
}

func TestAFailedPrintRespondsWithAnError(t *testing.T) {
	client := newApp(t)
	pdftest.New(t, client).FailWith(errors.New("the printer is on fire"))

	client.Get("/invoice/download").AssertInternalServerError()
}

func TestADocumentCanBeQueued(t *testing.T) {
	client := newApp(t, laraveltest.FakeDisk("local"))
	queued := queuetest.New(client)

	client.Get("/invoice/queue").AssertOK()

	queued.AssertPushed(func(job queuetest.Job[pdf.GenerateJob]) bool {
		return job.Job.Disk == "local" && job.Job.Path == "invoices/7.pdf" &&
			job.Job.Spec.View == "invoice" && job.Job.Spec.Options.Format == "Letter"
	})
}

func TestTheJobSavesTheDocument(t *testing.T) {
	client := newApp(t, laraveltest.FakeDisk("local"))
	pdfs := pdftest.New(t, client)

	job := pdf.View("invoice", map[string]any{"Number": "INV-8", "Total": "$1"}).Job("local", "invoices/8.pdf")
	client.Attempt(job).AssertSucceeded()

	client.Disk("local").AssertExists("invoices/8.pdf")
	pdfs.AssertSee("Invoice INV-8")
}

func TestTheCheckCommandPrintsASample(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"PDF_DRIVER": "fake"}))

	client.Command("pdf:check").AssertSuccessful().AssertErrorOutputContains("Printed a")
}

func TestTheFakeDriverCanBeChosen(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"PDF_DRIVER": "fake", "PDF_FORMAT": "A5"}))

	data, err := pdf.HTML("<p>x</p>").Bytes(client.Context())
	must(t, err)
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) {
		t.Fatalf("got %q, want a PDF", data)
	}

	driver, err := pdf.From(client.Context()).Driver("")
	must(t, err)
	docs := driver.(*pdf.FakeDriver).Documents()
	if len(docs) != 1 || docs[0].Options.Format != "A5" {
		t.Fatalf("got %+v, want one A5 document", docs)
	}
}

func TestAnApplicationDriverCanBeAdded(t *testing.T) {
	custom := &pdf.FakeDriver{}
	client := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Packages = []laravel.Package{pdf.New(func(cfg *pdf.Config) {
			cfg.Drivers["wkhtmltopdf"] = custom
			cfg.Driver = "wkhtmltopdf"
		})}
	}))

	_, err := pdf.HTML("<p>x</p>").Bytes(client.Context())
	must(t, err)
	if len(custom.Documents()) != 1 {
		t.Fatal("the application's driver didn't print the document")
	}
}

func startupError(vars map[string]string) error {
	app, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(vars),
		Packages: []laravel.Package{pdf.New()},
	})
	if err == nil {
		_ = app.Close()
	}

	return err
}

func TestAnUnknownDriverStopsTheApplication(t *testing.T) {
	err := startupError(map[string]string{"PDF_DRIVER": "printer"})
	if err == nil || !strings.Contains(err.Error(), `no driver named "printer"`) {
		t.Fatalf("got %v, want an error about the driver", err)
	}
}

func TestGotenbergWithoutAURLStopsTheApplication(t *testing.T) {
	err := startupError(map[string]string{"PDF_DRIVER": "gotenberg"})
	if err == nil || !strings.Contains(err.Error(), "PDF_GOTENBERG_URL") {
		t.Fatalf("got %v, want an error about PDF_GOTENBERG_URL", err)
	}
}

func TestAnUnknownFormatStopsTheApplication(t *testing.T) {
	err := startupError(map[string]string{"PDF_FORMAT": "B7"})
	if err == nil || !strings.Contains(err.Error(), "PDF_FORMAT") {
		t.Fatalf("got %v, want an error about PDF_FORMAT", err)
	}
}

func TestChromeWithoutABinaryStillStarts(t *testing.T) {
	if err := startupError(map[string]string{"PDF_DRIVER": "chrome", "PDF_CHROME_PATH": ""}); err != nil {
		t.Fatalf("the application didn't start: %v", err)
	}
}
