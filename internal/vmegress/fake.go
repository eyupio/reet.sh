// Package vmegress holds the host side of a fenced microVM's network: the
// stand-in keys the VM sees and the proxy that swaps them for real ones.
package vmegress

import (
	"crypto/rand"
	"errors"
	"math"
	"math/big"
	"regexp"
	"strings"
	"unicode"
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
	prefix := fakePrefix(real)
	rest := real[len(prefix):]

	alphabet, kept := "", false
	for _, a := range []string{hexLower, alnum, base64url, base64std} {
		if !strings.ContainsFunc(rest, func(r rune) bool { return !strings.ContainsRune(a, r) }) {
			alphabet = a
			break
		}
	}
	if alphabet == "" && strings.ContainsFunc(rest, unicode.IsSpace) {
		// Most often a token copied across a wrapped line.
		return "", errors.New("the value holds a space or line break, which a key never has")
	}
	made := len(rest)
	if alphabet == "" {
		// A printable character no key alphabet holds, such as a #, is a separator: it stays where it is.
		others := strings.Map(func(r rune) rune {
			if separator(r) {
				made--
				return -1
			}
			return r
		}, rest)
		for _, a := range []string{hexLower, alnum, base64url} {
			if !strings.ContainsFunc(others, func(r rune) bool { return !strings.ContainsRune(a, r) }) {
				alphabet, kept = a, true
				break
			}
		}
	}
	if alphabet == "" {
		return "", errors.New("the value uses characters no key alphabet holds")
	}
	if float64(made)*math.Log2(float64(len(alphabet))) < minBits {
		return "", errors.New("the value is too short to stand in for safely")
	}

	n := big.NewInt(int64(len(alphabet)))
	b := make([]byte, len(rest))
	for {
		for i := range b {
			if kept && separator(rune(rest[i])) {
				b[i] = rest[i]
				continue
			}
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

// CanFake is why no stand-in can be made for a key, or nil. The error never quotes the value.
func CanFake(real string) error {
	_, err := Fake(real)
	return err
}

// separator is a printable ASCII character outside base64url, which a fake keeps in its place.
func separator(r rune) bool { return r > ' ' && r <= '~' && !strings.ContainsRune(base64url, r) }

func copiesAWindow(real, fake string) bool {
	for i := 0; i+window <= len(fake); i++ {
		if strings.Contains(real, fake[i:i+window]) {
			return true
		}
	}
	return false
}

// tagWord is one word of a vendor's tag (sk, ant, api03, ghp, github, pat): letters of one case, maybe then digits.
// A word of mixed case, or with digits among its letters, reads as the key's random part.
var tagWord = regexp.MustCompile(`^(?:[a-z]{1,10}|[A-Z]{1,10})[0-9]{0,2}$`)

// fakePrefix is the vendor's tag the fake keeps: within the value's prefix up to and including its last - or _ in
// the first 16 characters, the words that look like a tag, each with its separator, up to the first that does not.
func fakePrefix(real string) string {
	head := real[:max(0, strings.LastIndexAny(real[:min(16, len(real))], "-_"))]
	n := 0
	for _, w := range strings.FieldsFunc(head, func(r rune) bool { return r == '-' || r == '_' }) {
		if !tagWord.MatchString(w) || !strings.HasPrefix(real[n:], w) {
			break
		}
		n += len(w) + 1
	}
	return real[:n]
}

// Keep is kept, the fake made for this key's name before, so that a kept VM's saved logins go on working. The real
// value may have changed since; kept stands in for the new one unless it gives something of it away. Otherwise, or
// with nothing kept, it is a new Fake. The error is Fake's, so a value that cannot be faked is refused either way.
func Keep(real, kept string) (string, error) {
	fresh, err := Fake(real)
	if err != nil || kept == "" || kept == real || copiesAWindow(real, kept[len(fakePrefix(kept)):]) {
		return fresh, err
	}
	return kept, nil
}

// publicTags are starts that say only what kind of token follows, which some tools look for.
var publicTags = []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-", "sk-", "sk-ant-", "sk-ant-api03-", "sk-ant-oat01-",
	"sk-proj-", "sk-svcacct-", "sk_live_", "sk_test_", "pk_live_", "pk_test_", "rk_live_", "rk_test_", "whsec_", "xoxb-", "xoxp-", "xapp-",
	"npm_", "pypi-", "hf_", "shpat_", "shpss_", "SG."}

// KeepVariable is Keep for a project's variable, which may be a phrase that a person made up. Its stand-in shows a public
// tag, the length, and whether the rest is all hexadecimal: none of its words, nor where it has a - or a dot.
func KeepVariable(real, kept string) (string, error) {
	if strings.ContainsFunc(real, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "", errors.New("the value uses characters no key has")
	}
	tag := publicTag(real)
	shape := strings.Map(func(r rune) rune {
		if strings.ContainsRune(alnum, r) {
			return r
		}
		return 'x'
	}, real[len(tag):])
	for {
		// shape has no tag of its own, and is of one alphabet.
		rest, err := Fake(shape)
		if err != nil {
			return "", err
		}
		if kept != "" && kept != real && !copiesAWindow(real, kept[len(publicTag(kept)):]) {
			return kept, nil
		}
		if !copiesAWindow(real, rest) {
			return tag + rest, nil
		}
	}
}

func publicTag(s string) (tag string) {
	for _, t := range publicTags {
		if strings.HasPrefix(s, t) && len(t) > len(tag) {
			tag = t
		}
	}
	return tag
}
