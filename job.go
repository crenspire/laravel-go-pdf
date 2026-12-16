package pdf

import (
	"context"
	"time"

	"go.laravel.com/queue"
)

// GenerateJob is a queued job that generates a document and saves it to a
// storage disk. Build one with [Builder.Job], or dispatch one with
// [Builder.Queue].
type GenerateJob struct {
	// Spec describes the document.
	Spec Spec
	// Disk names the storage disk to save to, or the default disk when
	// empty.
	Disk string
	// Path is where the document is saved on the disk.
	Path string
}

// JobName keeps the job's name stable in queued payloads.
func (GenerateJob) JobName() string { return "pdf.generate" }

// JobOptions retries a failed print twice, and gives each attempt time for a
// slow browser.
func (GenerateJob) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{10 * time.Second, time.Minute},
		Timeout: 3 * time.Minute,
	}
}

// Handle generates the document and saves it.
func (j GenerateJob) Handle(ctx context.Context) error {
	return FromSpec(j.Spec).Save(ctx, j.Disk, j.Path)
}
