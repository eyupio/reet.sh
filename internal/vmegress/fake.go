// Package vmegress holds the host side of a fenced microVM's network: the
// stand-in keys the VM sees and the proxy that swaps them for real ones.
package vmegress

import (
	"crypto/rand"
	"errors"
	"math"
	"math/big"
	"strings"
)

const (
	hexLower  = "0123456789abcdef"
	alnum     = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	base64url = alnum + "-_"
	base64std = alnum + "+/="
	window    = 8
	minBits   = 64
)

// Fake returns a stand-in for a real key: same prefix, same length, characters
// from the smallest alphabet that holds the real one. The error never quotes the value.
func Fake(real string) (string, error) {
	head := real[:min(16, len(real))]
	prefix := real[:strings.LastIndexAny(head, "-_")+1]
	rest := real[len(prefix):]

	alphabet := ""
	for _, a := range []string{hexLower, alnum, base64url, base64std} {
		if !strings.ContainsFunc(rest, func(r rune) bool { return !strings.ContainsRune(a, r) }) {
			alphabet = a
			break
		}
	}
	if alphabet == "" {
		return "", errors.New("the value uses characters no key alphabet holds")
	}
	if float64(len(rest))*math.Log2(float64(len(alphabet))) < minBits {
		return "", errors.New("the value is too short to stand in for safely")
	}

	n := big.NewInt(int64(len(alphabet)))
	b := make([]byte, len(rest))
	for {
		for i := range b {
			c, err := rand.Int(rand.Reader, n)
			if err != nil {
				return "", err
			}
			b[i] = alphabet[c.Int64()]
		}
		if !copiesAWindow(real, string(b)) {
			return prefix + string(b), nil
		}
	}
}

func copiesAWindow(real, fake string) bool {
	for i := 0; i+window <= len(fake); i++ {
		if strings.Contains(real, fake[i:i+window]) {
			return true
		}
	}
	return false
}
