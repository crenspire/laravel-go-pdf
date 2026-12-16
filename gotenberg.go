package pdf

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/httpclient"
)

// GotenbergDriver prints documents with a Gotenberg server
// (https://gotenberg.dev), which runs Chromium in a container of its own. It
// sends each document to the server's /forms/chromium/convert/html route
// through the httpclient package, so tests may fake it with httpclienttest.
// It's the driver to use in production containers, where the application's
// image doesn't need a browser.
type GotenbergDriver struct {
	// URL is the server's base URL, such as http://gotenberg:3000.
	URL string
	// Username and Password are sent as basic auth when Username is set.
	Username string
	// Password is the basic auth password. See Username.
	Password string
	// Timeout limits each request. Zero means 60 seconds.
	Timeout time.Duration
}

// Generate prints doc and returns the PDF.
func (d *GotenbergDriver) Generate(ctx context.Context, doc *Document) ([]byte, error) {
	if d.URL == "" {
		return nil, errors.New("pdf: the gotenberg driver needs the server's URL: set PDF_GOTENBERG_URL")
	}

	fields, err := gotenbergFields(doc.Options)
	if err != nil {
		return nil, err
	}

	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	client := httpclient.Timeout(timeout).
		Accept("application/pdf").
		Form(fields).
		Attach("files", httpclient.AttachData([]byte(doc.HTML), "index.html").WithMime("text/html"))
	if doc.Header != "" {
		client = client.Attach("files", httpclient.AttachData([]byte(wrapFragment(doc.Header)), "header.html").WithMime("text/html"))
	}
	if doc.Footer != "" {
		client = client.Attach("files", httpclient.AttachData([]byte(wrapFragment(doc.Footer)), "footer.html").WithMime("text/html"))
	}
	if d.Username != "" {
		client = client.BasicAuth(d.Username, d.Password)
	}

	res, err := client.Post(ctx, d.URL+"/forms/chromium/convert/html")
	if err != nil {
		return nil, fmt.Errorf("pdf: gotenberg couldn't be reached: %w", err)
	}
	if err := res.EnsureSuccessful(); err != nil {
		return nil, fmt.Errorf("pdf: gotenberg couldn't print the document: %w", err)
	}

	return res.Body, nil
}

// gotenbergFields returns the form fields that give Gotenberg the page
// settings. Lengths are in inches, which every Gotenberg version reads.
func gotenbergFields(options Options) (url.Values, error) {
	width, height, err := options.PaperSize()
	if err != nil {
		return nil, err
	}
	if options.Landscape && width > height {
		// Gotenberg turns the paper itself, so send it upright.
		width, height = height, width
	}

	fields := url.Values{
		"paperWidth":        {inches(width)},
		"paperHeight":       {inches(height)},
		"landscape":         {strconv.FormatBool(options.Landscape)},
		"printBackground":   {"true"},
		"preferCssPageSize": {strconv.FormatBool(options.PreferCSSPageSize)},
	}
	if m := options.Margins; m != nil {
		fields.Set("marginTop", inches(m.Top))
		fields.Set("marginRight", inches(m.Right))
		fields.Set("marginBottom", inches(m.Bottom))
		fields.Set("marginLeft", inches(m.Left))
	}

	return fields, nil
}
