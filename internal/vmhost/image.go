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

// FetchImage gives the image's file in dir, downloading it when it is not
// there or is not the file its checksum names. Nothing that does not match
// is left for a later run to trust.
func FetchImage(ctx context.Context, dir string, image Image) (string, error) {
	path := filepath.Join(dir, "image-"+image.SHA256[:12]+".img")
	if image.matches(path) {
		return path, nil
	}
	failed := func(err error) (string, error) {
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
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer os.Remove(part) // gone already once it has been moved into place
	// One byte more than the image has, so that a longer answer is seen and not stored.
	_, err = io.Copy(f, io.LimitReader(response.Body, image.Size+1))
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return failed(err)
	}
	if !image.matches(part) {
		return "", errImageChecksum
	}
	os.Remove(path)
	return path, os.Rename(part, path)
}
