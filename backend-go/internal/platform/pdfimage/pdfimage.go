// Package pdfimage renders the pages of a PDF to JPEG images with poppler (pdfinfo + pdftoppm, the poppler-utils
// package of the API image). Providers that take images only (the OpenAI-compatible gateway) read a PDF this way.
//
// The PDF is untrusted input, so every run is bounded: the file travels on stdin and the image comes back on
// stdout (nothing is written to disk), each process has a timeout and an empty environment, the page count is
// capped by the caller, the longest side of a page is fixed (a huge page cannot become a huge image) and the
// output is size-limited. At most maxRenders processes run at once process-wide.
package pdfimage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

// Errors.
var (
	// ErrUnavailable: poppler is not installed on this machine.
	ErrUnavailable = errors.New("pdfimage: pdftoppm / pdfinfo not found")
	// ErrUnreadable: not a PDF poppler can open (damaged, password-protected, no pages).
	ErrUnreadable = errors.New("pdfimage: unreadable pdf")
)

const (
	// LongSide is the longest side of a rendered page in pixels (A4 at ~155 dpi: small print stays legible).
	LongSide = 1800
	// Quality is the JPEG quality of a rendered page.
	Quality = 85
	// MIME is the type of a rendered page.
	MIME = "image/jpeg"
	// stepTimeout bounds one poppler process.
	stepTimeout = 20 * time.Second
	// maxPageBytes bounds one rendered page.
	maxPageBytes = 8 << 20
	// maxRenders caps concurrent poppler processes.
	maxRenders = 2
)

var (
	slots   = make(chan struct{}, maxRenders)
	rePages = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)
)

// Available reports whether poppler is installed.
func Available() bool {
	_, e1 := exec.LookPath("pdftoppm")
	_, e2 := exec.LookPath("pdfinfo")
	return e1 == nil && e2 == nil
}

// Pages renders the first maxPages pages of data, in order. The caller owns (and wipes) the returned images.
func Pages(ctx context.Context, data []byte, maxPages int) ([][]byte, error) {
	if !Available() {
		return nil, ErrUnavailable
	}
	if len(data) == 0 || maxPages <= 0 {
		return nil, ErrUnreadable
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	info, err := run(ctx, data, 64<<10, "pdfinfo", "-")
	if err != nil {
		return nil, err
	}
	m := rePages.FindSubmatch(info)
	if m == nil {
		return nil, ErrUnreadable
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil || n <= 0 {
		return nil, ErrUnreadable
	}
	out := make([][]byte, 0, min(n, maxPages))
	for p := 1; p <= min(n, maxPages); p++ {
		page := strconv.Itoa(p)
		img, err := run(ctx, data, maxPageBytes, "pdftoppm", "-f", page, "-l", page, "-scale-to", strconv.Itoa(LongSide),
			"-jpeg", "-jpegopt", "quality="+strconv.Itoa(Quality), "-")
		if err != nil {
			Wipe(out)
			return nil, err
		}
		if len(img) < 3 || img[0] != 0xFF || img[1] != 0xD8 {
			Wipe(out)
			return nil, ErrUnreadable
		}
		out = append(out, img)
	}
	return out, nil
}

// Wipe zeroes rendered pages.
func Wipe(pages [][]byte) {
	for i := range pages {
		clear(pages[i])
		pages[i] = nil
	}
}

// capped keeps at most limit bytes and remembers an overflow.
type capped struct {
	buf   bytes.Buffer
	limit int
	over  bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > c.limit {
		c.over = true
		return 0, errors.New("pdfimage: output too large")
	}
	return c.buf.Write(p)
}

// run executes one poppler tool with data on stdin and returns its stdout. The tool's own messages (stderr) are
// dropped: they can quote the document.
func run(ctx context.Context, data []byte, limit int, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: fixed tool names and numeric arguments only
	cmd.Env = []string{}
	cmd.Stdin = bytes.NewReader(data)
	out := &capped{limit: limit}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		clear(out.buf.Bytes())
		if cerr := ctx.Err(); cerr != nil && !out.over {
			return nil, fmt.Errorf("pdfimage: %s: %w", name, cerr)
		}
		return nil, ErrUnreadable
	}
	return out.buf.Bytes(), nil
}
