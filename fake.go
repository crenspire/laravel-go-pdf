package pdf

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"sync"
)

// FakeDriver records each document it's asked to print and returns a blank
// one-page PDF of the document's paper size. PDF_DRIVER=fake selects it, for
// machines without a browser, and pdftest.New installs one with assertions
// for tests. FakeDriver is safe for concurrent use.
type FakeDriver struct {
	// Err, when set, is returned by every print instead of a PDF, to test
	// how the application handles a failure.
	Err error

	mu        sync.Mutex
	documents []Document
	saves     []Saved
}

// Saved is a document that [Builder.Save] wrote to a disk.
type Saved struct {
	// Disk is the name of the disk, with the default disk's name filled in.
	Disk string
	// Path is the file's path on the disk.
	Path string
	// Document is what was printed.
	Document Document
}

// Generate records doc and returns a blank PDF, or Err.
func (f *FakeDriver) Generate(_ context.Context, doc *Document) ([]byte, error) {
	f.mu.Lock()
	f.documents = append(f.documents, *doc)
	err := f.Err
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}

	width, height, err := doc.Options.PaperSize()
	if err != nil {
		return nil, err
	}

	return BlankPDF(width, height), nil
}

// RecordSaved records that doc was saved to path on disk.
func (f *FakeDriver) RecordSaved(_ context.Context, disk, path string, doc *Document) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves = append(f.saves, Saved{Disk: disk, Path: path, Document: *doc})
}

// Documents returns a copy of every document printed, in order.
func (f *FakeDriver) Documents() []Document {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]Document(nil), f.documents...)
}

// Saves returns a copy of every document saved, in order.
func (f *FakeDriver) Saves() []Saved {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]Saved(nil), f.saves...)
}

// BlankPDF returns a valid PDF with one empty page of the given size in
// millimeters.
func BlankPDF(width, height float64) []byte {
	points := func(mm float64) string { return strconv.FormatFloat(mm*72/25.4, 'f', 2, 64) }
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 " + points(width) + " " + points(height) + "] /Resources << >> >>",
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)

	return out.Bytes()
}
