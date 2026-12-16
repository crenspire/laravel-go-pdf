package pdf

import (
	"strings"
)

// pageStyle returns a <style> element that sets the page size and margins of
// doc with an @page rule, and prints backgrounds. The document's own @page
// rules come later, so they win.
func pageStyle(doc *Document) (string, error) {
	var page strings.Builder
	if !doc.Options.PreferCSSPageSize {
		width, height, err := doc.Options.PaperSize()
		if err != nil {
			return "", err
		}
		page.WriteString("size: " + cssLength(width) + " " + cssLength(height) + ";")
	}
	if m := doc.Options.Margins; m != nil {
		page.WriteString(" margin: " + cssLength(m.Top) + " " + cssLength(m.Right) + " " + cssLength(m.Bottom) + " " + cssLength(m.Left) + ";")
	}

	style := "<style>html { -webkit-print-color-adjust: exact; print-color-adjust: exact; }"
	if page.Len() > 0 {
		style += " @page { " + strings.TrimSpace(page.String()) + " }"
	}

	return style + "</style>", nil
}

// injectHead inserts markup at the start of html's <head>, or after its
// doctype when it has no <head>, so the markup comes before the document's
// own styles without moving the doctype.
func injectHead(html, markup string) string {
	lower := strings.ToLower(html)
	for _, tag := range []string{"<head", "<html", "<!doctype"} {
		start := strings.Index(lower, tag)
		if start < 0 {
			continue
		}
		// The tag's name must end here, so <header> isn't taken for <head>.
		if next := start + len(tag); next < len(lower) && !strings.ContainsRune(" \t\r\n>/", rune(lower[next])) {
			continue
		}
		end := strings.IndexByte(lower[start:], '>')
		if end < 0 {
			break
		}
		at := start + end + 1

		return html[:at] + markup + html[at:]
	}

	return markup + html
}

// wrapFragment returns html as a complete document, for the header and
// footer templates that Chrome prints. Chrome prints them with a font size of
// zero unless the template sets one, so a fragment gets a small default.
func wrapFragment(html string) string {
	if strings.Contains(strings.ToLower(html), "<html") {
		return html
	}

	return `<!DOCTYPE html><html><head><meta charset="utf-8"><style>body { font-size: 10px; margin: 0 10mm; }</style></head><body>` + html + `</body></html>`
}
