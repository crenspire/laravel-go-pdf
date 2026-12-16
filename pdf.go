// Package pdf generates PDF documents from views in a Laravel Go application.
//
// Render a view (or a string of HTML) and turn it into a PDF with a driver,
// such as headless Chrome or a Gotenberg server:
//
//	func Show(r *web.Request) *web.Response {
//		invoice, err := model.Find[models.Invoice](r, r.PathValue("invoice"))
//		if err != nil {
//			return web.Fail(err)
//		}
//
//		return pdf.View("invoices.show", invoice).
//			Format("A4").
//			Name(fmt.Sprintf("invoice-%d.pdf", invoice.ID)).
//			Download(r)
//	}
//
// Install it by listing it in laravel.Options.Packages:
//
//	Packages: []laravel.Package{pdf.New()},
package pdf

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
)

// The names of the built-in drivers.
const (
	// DriverChrome prints with a headless Chrome or Chromium binary that runs
	// on the same machine as the application.
	DriverChrome = "chrome"
	// DriverGotenberg sends the HTML to a Gotenberg server, which prints it
	// with its own Chromium.
	DriverGotenberg = "gotenberg"
	// DriverFake records each document and returns a blank PDF, for tests
	// and for machines without a browser.
	DriverFake = "fake"
)

// Config is the package's settings.
type Config struct {
	// Driver names the driver that prints documents: DriverChrome,
	// DriverGotenberg, DriverFake, or a name in Drivers. PDF_DRIVER sets it,
	// and it is DriverChrome unless set.
	Driver string
	// Format is the paper format of documents that don't choose one, such as
	// A4 or Letter. PDF_FORMAT sets it, and it is A4 unless set.
	Format string
	// Timeout limits how long printing one document may take. PDF_TIMEOUT
	// sets it as a Go duration such as 90s, and it is 60s unless set.
	Timeout time.Duration
	// ChromePath is the Chrome or Chromium binary the chrome driver runs.
	// PDF_CHROME_PATH sets it. Unless set, the driver looks for a browser in
	// the PATH and the usual install locations when it first prints.
	ChromePath string
	// ChromeArgs are extra command-line flags for Chrome, such as
	// --disable-dev-shm-usage. PDF_CHROME_ARGS sets them, separated by commas.
	ChromeArgs []string
	// ChromeNoSandbox runs Chrome with --no-sandbox, which Chrome needs when
	// it runs as root, as it often does in a container. PDF_CHROME_NO_SANDBOX
	// sets it, and it is off unless set.
	ChromeNoSandbox bool
	// GotenbergURL is the base URL of the Gotenberg server, such as
	// http://gotenberg:3000. PDF_GOTENBERG_URL sets it. The gotenberg driver
	// needs it.
	GotenbergURL string
	// GotenbergUsername and GotenbergPassword are the basic auth credentials
	// of a Gotenberg server started with --api-enable-basic-auth.
	// PDF_GOTENBERG_USERNAME and PDF_GOTENBERG_PASSWORD set them.
	GotenbergUsername string
	// GotenbergPassword is the basic auth password. See GotenbergUsername.
	GotenbergPassword string
	// Drivers are the application's own drivers by name, such as a
	// wkhtmltopdf driver. A driver here replaces a built-in driver of the
	// same name. Set them in code with New's configure functions.
	Drivers map[string]Driver
}

// PDF is the package and its service. Install it with
// laravel.Options.Packages, and reach it from a context with [From].
type PDF struct {
	configure []func(cfg *Config)
	cfg       Config
	drivers   map[string]Driver

	mu   sync.RWMutex
	fake Driver
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment:
//
//	pdf.New(func(cfg *pdf.Config) {
//		cfg.Drivers = map[string]pdf.Driver{"wkhtmltopdf": wkhtml.Driver{}}
//		cfg.Driver = "wkhtmltopdf"
//	})
func New(configure ...func(cfg *Config)) *PDF {
	return &PDF{configure: configure}
}

// Register installs the package in an application.
func (p *PDF) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Driver:            env.String("PDF_DRIVER", DriverChrome),
		Format:            env.String("PDF_FORMAT", "A4"),
		Timeout:           env.Value("PDF_TIMEOUT", 60*time.Second, parseTimeout),
		ChromePath:        env.String("PDF_CHROME_PATH", ""),
		ChromeArgs:        env.List("PDF_CHROME_ARGS"),
		ChromeNoSandbox:   env.Bool("PDF_CHROME_NO_SANDBOX", false),
		GotenbergURL:      env.String("PDF_GOTENBERG_URL", ""),
		GotenbergUsername: env.String("PDF_GOTENBERG_USERNAME", ""),
		GotenbergPassword: env.String("PDF_GOTENBERG_PASSWORD", ""),
		Drivers:           map[string]Driver{},
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	drivers := map[string]Driver{
		DriverChrome: &ChromeDriver{
			Path:      cfg.ChromePath,
			Args:      slices.Clone(cfg.ChromeArgs),
			NoSandbox: cfg.ChromeNoSandbox,
			Timeout:   cfg.Timeout,
		},
		DriverGotenberg: &GotenbergDriver{
			URL:      strings.TrimRight(cfg.GotenbergURL, "/"),
			Username: cfg.GotenbergUsername,
			Password: cfg.GotenbergPassword,
			Timeout:  cfg.Timeout,
		},
		DriverFake: &FakeDriver{},
	}
	maps.Copy(drivers, cfg.Drivers)

	if err := check(cfg, drivers); err != nil {
		return err
	}

	p.cfg = cfg
	p.drivers = drivers

	app.Services(p)
	app.Jobs(GenerateJob{})
	app.Commands(&CheckCommand{})

	return nil
}

// check returns an error that explains the first setting that can't work.
func check(cfg Config, drivers map[string]Driver) error {
	if _, ok := drivers[cfg.Driver]; !ok {
		names := slices.Sorted(maps.Keys(drivers))
		return fmt.Errorf(
			"pdf: there's no driver named %q: set PDF_DRIVER to one of %s, or add the driver to Config.Drivers",
			cfg.Driver, strings.Join(names, ", "),
		)
	}
	if _, _, err := paperSize(cfg.Format); err != nil {
		return fmt.Errorf("pdf: PDF_FORMAT is %w", err)
	}
	if cfg.Timeout <= 0 {
		return errors.New("pdf: the timeout must be longer than zero: set PDF_TIMEOUT to a duration such as 60s")
	}
	if cfg.Driver == DriverGotenberg || cfg.GotenbergURL != "" {
		link, err := url.Parse(cfg.GotenbergURL)
		if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Host == "" {
			return fmt.Errorf(
				"pdf: the gotenberg driver needs the server's URL, and %q isn't one: set PDF_GOTENBERG_URL to a URL such as http://gotenberg:3000",
				cfg.GotenbergURL,
			)
		}
	}

	return nil
}

func parseTimeout(value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, errors.New("isn't a positive duration such as 60s")
	}

	return d, nil
}

// From returns the PDF service that ctx's application installed. It panics if
// the application didn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *PDF {
	return laravel.ServicesOf[*PDF](ctx)
}

// Config returns the settings the package registered with.
func (p *PDF) Config() Config {
	return p.cfg
}

// Driver returns the driver named name, or the configured driver when name is
// empty. While a fake is installed with [PDF.Fake], Driver returns the fake
// for every name.
func (p *PDF) Driver(name string) (Driver, error) {
	p.mu.RLock()
	fake := p.fake
	p.mu.RUnlock()
	if fake != nil {
		return fake, nil
	}

	if name == "" {
		name = p.cfg.Driver
	}
	driver, ok := p.drivers[name]
	if !ok {
		return nil, fmt.Errorf("pdf: there's no driver named %q", name)
	}

	return driver, nil
}

// Fake prints every document of the application with driver, whichever
// driver the application or the document chose, and returns a function that
// stops faking. Tests usually call pdftest.New instead.
func (p *PDF) Fake(driver Driver) (restore func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	previous := p.fake
	p.fake = driver

	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.fake = previous
	}
}
