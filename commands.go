package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
)

// CheckCommand prints a sample document with the configured driver, to check
// that a server can generate PDFs, and optionally writes it to a file.
type CheckCommand struct{}

// Name returns the command's name.
func (*CheckCommand) Name() string { return "pdf:check" }

// Description returns the command's summary.
func (*CheckCommand) Description() string {
	return "Print a sample PDF with the configured driver"
}

// Arguments describes the optional output file.
func (*CheckCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "output", Description: "A file to write the sample PDF to"},
	}
}

// Run prints the sample document.
func (*CheckCommand) Run(ctx context.Context, c *console.Console) error {
	cfg := From(ctx).Config()
	c.Infof("Printing a sample PDF with the %s driver...", cfg.Driver)
	if cfg.Driver == DriverChrome {
		if cfg.ChromePath != "" {
			c.Linef("Chrome: %s", cfg.ChromePath)
		} else if found := FindChrome(); found != "" {
			c.Linef("Chrome: %s (found)", found)
		}
	}

	data, err := HTML(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>pdf:check</title></head><body><h1>It works.</h1><p>This PDF was printed by the ` + cfg.Driver + ` driver.</p></body></html>`).
		Bytes(ctx)
	if err != nil {
		return err
	}

	if len(c.Args) > 0 {
		output := c.Args[0]
		if !filepath.IsAbs(output) {
			output = filepath.Join(config.From(ctx).App.BasePath, output)
		}
		if err := os.WriteFile(output, data, 0o644); err != nil {
			return fmt.Errorf("pdf: the sample can't be written to %s: %w", output, err)
		}
		c.Successf("Wrote a %d byte PDF to %s.", len(data), output)

		return nil
	}

	c.Successf("Printed a %d byte PDF.", len(data))

	return nil
}
