package scan

import (
	"fmt"
	"io"
	"time"
)

// vmDownload says how much of a download has arrived: on one line that is
// written over at a terminal, and as a line for each tenth anywhere else, such
// as reet's home, a pipe and the log of a template made in the background.
type vmDownload struct {
	out     io.Writer
	total   int64
	inPlace bool
	arrived int64
	tenth   int64
	last    time.Time
	open    bool // a line is waiting for its newline
}

// Write counts what arrives. It never fails, so that saying so cannot stop the download.
func (d *vmDownload) Write(b []byte) (int, error) {
	d.arrived += int64(len(b))
	tenth := d.arrived * 10 / d.total
	switch {
	case d.inPlace && (d.arrived >= d.total || time.Since(d.last) >= 200*time.Millisecond):
		d.last, d.open = time.Now(), true
		fmt.Fprintf(d.out, "\r  %s\x1b[K", d.line())
	case !d.inPlace && tenth > d.tenth && tenth <= 10:
		d.tenth = tenth
		fmt.Fprintf(d.out, "  %s\n", d.line())
	}
	return len(b), nil
}

func (d *vmDownload) line() string {
	return fmt.Sprintf("%d of %d MB (%d%%)", d.arrived/1e6, d.total/1e6, min(d.arrived*100/d.total, 100))
}

// end leaves the line, so that what is said next starts on its own.
func (d *vmDownload) end() {
	if d.open {
		fmt.Fprintln(d.out)
		d.open = false
	}
}
