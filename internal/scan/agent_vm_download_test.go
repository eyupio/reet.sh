package scan

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
)

func TestADownloadIsSaidOncePerTenthAwayFromATerminal(t *testing.T) {
	var out bytes.Buffer
	d := &vmDownload{out: &out, total: 200e6}
	for range 2000 {
		if n, err := d.Write(make([]byte, 1e5)); n != 1e5 || err != nil {
			t.Fatal(n, err)
		}
	}
	d.Write([]byte("longer than it should be"))
	d.end()
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 10 || lines[0] != "  20 of 200 MB (10%)" || lines[9] != "  200 of 200 MB (100%)" || strings.ContainsAny(out.String(), "\r\x1b") {
		t.Fatalf("%q", lines)
	}
}

func TestADownloadIsSaidOnOneLineAtATerminal(t *testing.T) {
	var out bytes.Buffer
	d := &vmDownload{out: &out, total: 200e6, inPlace: true}
	for range 2000 {
		d.Write(make([]byte, 1e5))
	}
	if strings.Contains(out.String(), "\n") || !strings.HasSuffix(out.String(), "\r  200 of 200 MB (100%)\x1b[K") {
		t.Fatalf("%q", out.String())
	}
	d.end()
	d.end()
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatal("what is said next would not start on its own line")
	}
	// Nothing arrived, as when the image is there already: nothing is said.
	out.Reset()
	(&vmDownload{out: &out, total: 1, inPlace: true}).end()
	if out.Len() != 0 {
		t.Fatalf("%q", out.String())
	}
}

// The background rebuild reports prepare's last line, which stays the reason and not how far the download got.
func TestAFailedDownloadStillEndsWithItsReason(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	preparing(t)
	vmFetchImage = func(_ context.Context, _ string, image vmhost.Image, progress io.Writer) (string, error) {
		progress.Write(make([]byte, image.Size/2))
		return "", errors.New("the server stopped answering")
	}
	out, err := vm(t, config, "prepare")
	if err == nil || !strings.HasSuffix(out, "Fetching the stock image.\n  122 of 244 MB (50%)\n") {
		t.Fatalf("%q %v", out, err)
	}
	if got := vmRebuildError(out+err.Error()+"\n", err); got.Error() != "The template could not be made again: the server stopped answering" {
		t.Fatal(got)
	}
}
