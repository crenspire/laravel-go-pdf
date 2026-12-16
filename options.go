package pdf

import (
	"fmt"
	"strconv"
	"strings"
)

// Units of length that [Builder.Margins] and [Builder.PaperSize] accept.
const (
	Millimeters = "mm"
	Centimeters = "cm"
	Inches      = "in"
	Points      = "pt"
	Pixels      = "px"
)

// Options are a document's page settings. Lengths are in millimeters.
type Options struct {
	// Format is a paper format such as A4, Letter, or Legal. Empty uses the
	// application's PDF_FORMAT.
	Format string `json:"format,omitzero"`
	// Width and Height are a custom paper size, which replaces Format when
	// both are set.
	Width float64 `json:"width,omitzero"`
	// Height is the custom paper height. See Width.
	Height float64 `json:"height,omitzero"`
	// Landscape turns the paper sideways.
	Landscape bool `json:"landscape,omitzero"`
	// Margins are the page margins, or nil for the driver's default.
	Margins *Margins `json:"margins,omitzero"`
	// PreferCSSPageSize lets an @page size rule in the document's CSS win
	// over the paper size.
	PreferCSSPageSize bool `json:"prefer_css_page_size,omitzero"`
}

// Margins are page margins in millimeters.
type Margins struct {
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
}

// PaperSize returns the width and height of the page in millimeters, turned
// sideways when Landscape is set.
func (o Options) PaperSize() (width, height float64, err error) {
	width, height = o.Width, o.Height
	if width <= 0 || height <= 0 {
		width, height, err = paperSize(o.Format)
		if err != nil {
			return 0, 0, err
		}
	}
	if o.Landscape && width < height {
		width, height = height, width
	}

	return width, height, nil
}

// formats are the paper formats in millimeters, by lowercase name.
var formats = map[string][2]float64{
	"a0":      {841, 1189},
	"a1":      {594, 841},
	"a2":      {420, 594},
	"a3":      {297, 420},
	"a4":      {210, 297},
	"a5":      {148, 210},
	"a6":      {105, 148},
	"letter":  {215.9, 279.4},
	"legal":   {215.9, 355.6},
	"tabloid": {279.4, 431.8},
	"ledger":  {431.8, 279.4},
}

// paperSize returns the size of the format named name.
func paperSize(name string) (width, height float64, err error) {
	size, ok := formats[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return 0, 0, fmt.Errorf("%q, which isn't a paper format: use A0 to A6, Letter, Legal, Tabloid, or Ledger", name)
	}

	return size[0], size[1], nil
}

// millimeters converts value in unit to millimeters.
func millimeters(value float64, unit string) (float64, error) {
	switch strings.ToLower(unit) {
	case Millimeters, "":
		return value, nil
	case Centimeters:
		return value * 10, nil
	case Inches:
		return value * 25.4, nil
	case Points:
		return value * 25.4 / 72, nil
	case Pixels:
		return value * 25.4 / 96, nil
	}

	return 0, fmt.Errorf("pdf: %q isn't a unit of length: use mm, cm, in, pt, or px", unit)
}

// inches formats a length in millimeters as inches, as Gotenberg reads it.
func inches(mm float64) string {
	return strconv.FormatFloat(mm/25.4, 'f', -1, 64)
}

// cssLength formats a length in millimeters for CSS.
func cssLength(mm float64) string {
	return strconv.FormatFloat(mm, 'f', -1, 64) + "mm"
}
