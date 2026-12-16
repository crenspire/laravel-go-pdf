package pdf

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"go.laravel.com/process"
)

// ChromeDriver prints documents with a headless Chrome or Chromium binary on
// the same machine, through the process package, so tests may fake it with
// processtest. It sets the paper size and margins with a CSS @page rule, and
// can't print headers and footers: use [GotenbergDriver] for those.
type ChromeDriver struct {
	// Path is the browser's binary. When empty, the driver looks for one
	// with [FindChrome] the first time it prints.
	Path string
	// Args are extra command-line flags.
	Args []string
	// NoSandbox adds --no-sandbox, which Chrome needs when it runs as root.
	NoSandbox bool
	// Timeout limits each print. Zero means 60 seconds.
	Timeout time.Duration
	// TempDir is where the driver writes each document's files while it
	// prints, the system's temporary directory when empty.
	TempDir string

	find  sync.Once
	found string
}

// Generate prints doc and returns the PDF.
func (d *ChromeDriver) Generate(ctx context.Context, doc *Document) ([]byte, error) {
	if doc.Header != "" || doc.Footer != "" {
		return nil, fmt.Errorf("%w: the chrome driver can't print headers and footers: use the gotenberg driver, or put the header in the document", ErrUnsupported)
	}
	binary := d.binary()
	if binary == "" {
		return nil, ErrChromeNotFound
	}

	style, err := pageStyle(doc)
	if err != nil {
		return nil, err
	}

	dir, err := os.MkdirTemp(d.TempDir, "pdf-")
	if err != nil {
		return nil, fmt.Errorf("pdf: the chrome driver can't make a temporary directory: %w", err)
	}
	defer os.RemoveAll(dir)

	input := filepath.Join(dir, "document.html")
	output := filepath.Join(dir, "document.pdf")
	if err := os.WriteFile(input, []byte(injectHead(doc.HTML, style)), 0o600); err != nil {
		return nil, fmt.Errorf("pdf: the chrome driver can't write the document: %w", err)
	}

	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	_, err = process.Timeout(timeout).
		EnsureSuccessful().
		Run(ctx, binary, d.arguments(dir, input, output)...)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, fmt.Errorf("%w (tried %s)", ErrChromeNotFound, binary)
	}
	if err != nil {
		return nil, fmt.Errorf("pdf: chrome couldn't print the document: %w", err)
	}

	pdf, err := os.ReadFile(output)
	if err != nil {
		return nil, fmt.Errorf("pdf: chrome finished without writing the PDF: %w", err)
	}

	return pdf, nil
}

// arguments returns the command-line flags that print input to output.
func (d *ChromeDriver) arguments(dir, input, output string) []string {
	args := []string{
		"--headless",
		"--disable-gpu",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--hide-scrollbars",
		"--mute-audio",
		"--run-all-compositor-stages-before-draw",
		"--user-data-dir=" + filepath.Join(dir, "profile"),
		"--no-pdf-header-footer",
		"--print-to-pdf-no-header",
	}
	if d.NoSandbox {
		args = append(args, "--no-sandbox")
	}
	args = append(args, d.Args...)

	return append(args, "--print-to-pdf="+output, fileURL(input))
}

// binary returns the browser to run, or "" when there's none.
func (d *ChromeDriver) binary() string {
	if d.Path != "" {
		return d.Path
	}
	d.find.Do(func() { d.found = FindChrome() })

	return d.found
}

// fileURL returns the file:// URL of the absolute path.
func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}

	return "file://" + path
}

// FindChrome returns the path of an installed Chrome or Chromium binary, or
// "" when it finds none. It looks in the PATH, then where browsers are usually
// installed on Linux, macOS, and Windows.
func FindChrome() string {
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome", "headless_shell", "chrome-headless-shell"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}

	candidates := []string{
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/snap/bin/chromium",
		"/opt/google/chrome/chrome",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if dir := os.Getenv(env); dir != "" {
			candidates = append(candidates, filepath.Join(dir, "Google", "Chrome", "Application", "chrome.exe"))
		}
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}

	return ""
}
