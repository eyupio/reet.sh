package vmhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Image is one stock cloud image reet may download for a template. reet
// takes no address and no checksum from anywhere else.
type Image struct {
	URL    string
	SHA256 string // hex
	Size   int64
}

// StockImage is Ubuntu 24.04 minimal, the build the spike booted.
var StockImage = Image{
	URL:    "https://cloud-images.ubuntu.com/minimal/releases/noble/release-20261211/ubuntu-24.04-minimal-cloudimg-amd64.img",
	SHA256: "998917f30f02a11770923b651ee0b8526b54096b375981b4b3d1fbf232e59b60",
	Size:   244645888,
}

var errImageChecksum = errors.New("the stock image did not match its recorded checksum")

func (i Image) matches(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	return err == nil && n == i.Size && hex.EncodeToString(sum.Sum(nil)) == i.SHA256
}

// ImageFetched is whether dir holds a stock image reet fetched: one stays there after every template made from one.
func ImageFetched(dir string) bool {
	found, _ := filepath.Glob(filepath.Join(dir, "image-*.img"))
	return len(found) > 0
}

// FetchImage gives the image's file in dir, downloading it when it is not
// there or is not the file its checksum names. Nothing that does not match
// is left for a later run to trust. progress is written what arrives, as it
// arrives, and nothing where the file is there already.
func FetchImage(ctx context.Context, dir string, image Image, progress io.Writer) (string, error) {
	path := filepath.Join(dir, "image-"+image.SHA256[:12]+".img")
	if image.matches(path) {
		return path, nil
	}
	// A server that goes silent part way is given up on.
	ctx, giveUp := context.WithCancelCause(ctx)
	defer giveUp(nil)
	silent := time.AfterFunc(imageSilence, func() { giveUp(errors.New("the server stopped answering")) })
	defer silent.Stop()
	failed := func(err error) (string, error) {
		if why := context.Cause(ctx); why != nil {
			err = why
		}
		return "", fmt.Errorf("the stock image could not be downloaded: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, image.URL, nil)
	if err != nil {
		return failed(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return failed(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return failed(fmt.Errorf("the server answered %s", response.Status))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "image-*.part") // another download may be under way
	if err != nil {
		return "", err
	}
	part := f.Name()
	defer os.Remove(part) // gone already once it has been moved into place
	// One byte more than the image has, so that a longer answer is seen and not stored.
	_, err = io.Copy(io.MultiWriter(f, progress), putsOff{io.LimitReader(response.Body, image.Size+1), silent})
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return failed(err)
	}
	if !image.matches(part) {
		return "", errImageChecksum
	}
	if err := os.Rename(part, path); err != nil {
		return "", err
	}
	// Earlier images, which nothing reads again (a template is a copy), and downloads that were cut off.
	old, _ := filepath.Glob(filepath.Join(dir, "image-*"))
	for _, file := range old {
		info, err := os.Lstat(file)
		if file != path && err == nil && (strings.HasSuffix(file, ".img") || time.Since(info.ModTime()) > 24*time.Hour) {
			os.Remove(file)
		}
	}
	return path, nil
}

// imageSilence is how long a download may bring nothing. Tests shorten it.
var imageSilence = time.Minute

// putsOff puts off the giving up each time something comes.
type putsOff struct {
	io.Reader
	silent *time.Timer
}

func (h putsOff) Read(b []byte) (int, error) {
	n, err := h.Reader.Read(b)
	if n > 0 {
		h.silent.Reset(imageSilence)
	}
	return n, err
}
