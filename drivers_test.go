package pdf_test

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/process"
	"go.laravel.com/processtest"

	"github.com/crenspire/laravel-go-pdf"
)

func chromeApp(t *testing.T) *laraveltest.Client {
	t.Helper()

	return newApp(t, laraveltest.Env(map[string]string{
		"PDF_DRIVER":            "chrome",
		"PDF_CHROME_PATH":       "/opt/chromium/chrome",
		"PDF_CHROME_NO_SANDBOX": "true",
		"PDF_CHROME_ARGS":       "--disable-dev-shm-usage",
	}))
}

// printed answers a faked Chrome by writing a PDF where --print-to-pdf says,
// and keeps the HTML file Chrome was given.
func printed(html *string) processtest.AnswerFunc {
	return func(cmd *process.Command) processtest.Answer {
		var output string
		for _, arg := range cmd.Args {
			if path, ok := strings.CutPrefix(arg, "--print-to-pdf="); ok {
				output = path
			}
		}
		input := strings.TrimPrefix(cmd.Args[len(cmd.Args)-1], "file://")
		contents, err := os.ReadFile(input)
		if err != nil || output == "" {
			return processtest.Result{ExitCode: 1, ErrorOutput: "no input"}
		}
		*html = string(contents)
		if err := os.WriteFile(output, pdf.BlankPDF(210, 297), 0o600); err != nil {
			return processtest.Result{ExitCode: 1, ErrorOutput: err.Error()}
		}

		return processtest.Result{ErrorOutput: "written to file " + output}
	}
}

func TestChromePrintsTheDocument(t *testing.T) {
	client := chromeApp(t)
	var html string
	processes := processtest.New(client).
		Respond("/opt/chromium/chrome *", printed(&html)).
		PreventStrayProcesses()

	data, err := pdf.View("invoice", invoice).
		Format("A4").
		Landscape().
		Margins(10, 15, 10, 15, pdf.Millimeters).
		Bytes(client.Context())
	must(t, err)

	if !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("got %q, want a PDF", data)
	}
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "/opt/chromium/chrome" &&
			slices.Contains(cmd.Args, "--headless") &&
			slices.Contains(cmd.Args, "--no-pdf-header-footer") &&
			slices.Contains(cmd.Args, "--no-sandbox") &&
			slices.Contains(cmd.Args, "--disable-dev-shm-usage") &&
			strings.HasPrefix(cmd.Args[len(cmd.Args)-1], "file://")
	})
	if !strings.Contains(html, "@page { size: 297mm 210mm; margin: 10mm 15mm 10mm 15mm; }") {
		t.Errorf("the page style is missing from the HTML Chrome printed:\n%s", html)
	}
	if !strings.HasPrefix(html, "<!DOCTYPE html><html><head><style>") {
		t.Errorf("the page style isn't at the start of <head>:\n%s", html)
	}
	if !strings.Contains(html, "Invoice INV-7") {
		t.Errorf("the view isn't in the HTML Chrome printed:\n%s", html)
	}
}

func TestChromeFailuresAreReported(t *testing.T) {
	client := chromeApp(t)
	processtest.New(client).Respond("/opt/chromium/chrome *", processtest.Result{ExitCode: 1, ErrorOutput: "crashed"})

	_, err := pdf.HTML("<p>x</p>").Bytes(client.Context())
	var failed *process.ExitError
	if !errors.As(err, &failed) {
		t.Fatalf("got %v, want a *process.ExitError", err)
	}
}

func TestAMissingChromeIsReportedWhenPrinting(t *testing.T) {
	client := chromeApp(t)
	processtest.New(client).Respond("/opt/chromium/chrome *", processtest.FailedToStart(exec.ErrNotFound))

	_, err := pdf.HTML("<p>x</p>").Bytes(client.Context())
	if !errors.Is(err, pdf.ErrChromeNotFound) {
		t.Fatalf("got %v, want ErrChromeNotFound", err)
	}
}

func TestChromeCantPrintHeaders(t *testing.T) {
	client := chromeApp(t)
	processes := processtest.New(client)

	_, err := pdf.HTML("<p>x</p>").Header("<p>Header</p>").Bytes(client.Context())
	if !errors.Is(err, pdf.ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported", err)
	}
	processes.AssertNothingRan()
}

func gotenbergApp(t *testing.T) *laraveltest.Client {
	t.Helper()

	return newApp(t, laraveltest.Env(map[string]string{
		"PDF_DRIVER":             "gotenberg",
		"PDF_GOTENBERG_URL":      "http://gotenberg:3000/",
		"PDF_GOTENBERG_USERNAME": "pdf",
		"PDF_GOTENBERG_PASSWORD": "secret",
	}))
}

func TestGotenbergPrintsTheDocument(t *testing.T) {
	client := gotenbergApp(t)
	blank := pdf.BlankPDF(210, 297)
	gotenberg := httpclienttest.New(client).
		Respond("gotenberg:3000/forms/chromium/convert/html", httpclienttest.Status(http.StatusOK).
			WithHeader("Content-Type", "application/pdf").
			WithBody(blank)).
		PreventStrayRequests()

	data, err := pdf.View("invoice", invoice).
		Format("A4").
		Landscape().
		Margins(1, 0.5, 1, 0.5, pdf.Inches).
		Header("<p>Header</p>").
		FooterView("footer").
		Bytes(client.Context())
	must(t, err)

	if string(data) != string(blank) {
		t.Fatalf("got %q, want the PDF Gotenberg answered with", data)
	}
	gotenberg.AssertSentCount(1)
	gotenberg.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		inch := func(field string, want float64) bool {
			value, _ := data[field].(string)
			got, err := strconv.ParseFloat(value, 64)
			return err == nil && got > want-0.001 && got < want+0.001
		}

		return req.Method == http.MethodPost &&
			req.URL == "http://gotenberg:3000/forms/chromium/convert/html" &&
			strings.HasPrefix(req.Header.Get("Authorization"), "Basic ") &&
			req.HasFile("files", "index.html") &&
			req.HasFile("files", "header.html") &&
			req.HasFile("files", "footer.html") &&
			inch("paperWidth", 8.2677) && inch("paperHeight", 11.6929) &&
			data["landscape"] == "true" &&
			data["printBackground"] == "true" &&
			inch("marginTop", 1) && inch("marginRight", 0.5) &&
			inch("marginBottom", 1) && inch("marginLeft", 0.5)
	})
	gotenberg.AssertSent(func(req *httpclienttest.Request) bool {
		for _, file := range req.Files {
			switch file.Name {
			case "index.html":
				if file.ContentType != "text/html" || !strings.Contains(string(file.Contents), "Invoice INV-7") {
					return false
				}
			case "footer.html":
				if !strings.Contains(string(file.Contents), `INV-7 page <span class="pageNumber"></span>`) ||
					!strings.Contains(string(file.Contents), "<html>") {
					return false
				}
			}
		}

		return len(req.Files) == 3
	})
}

func TestGotenbergErrorsAreReported(t *testing.T) {
	client := gotenbergApp(t)
	httpclienttest.New(client).
		Respond("gotenberg:3000/*", httpclienttest.Text("Bad Request: invalid paper size").WithStatus(http.StatusBadRequest))

	_, err := pdf.HTML("<p>x</p>").Bytes(client.Context())
	if err == nil || !strings.Contains(err.Error(), "gotenberg couldn't print") {
		t.Fatalf("got %v, want an error from Gotenberg", err)
	}
}

func TestGotenbergConnectionFailuresAreReported(t *testing.T) {
	client := gotenbergApp(t)
	httpclienttest.New(client).Respond("gotenberg:3000/*", httpclienttest.FailedConnection())

	_, err := pdf.HTML("<p>x</p>").Bytes(client.Context())
	if err == nil || !strings.Contains(err.Error(), "couldn't be reached") {
		t.Fatalf("got %v, want a connection error", err)
	}
}
