package vmegress

import (
	"encoding/base64"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var base64Encodings = []*base64.Encoding{
	base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
}

func isBase64Byte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("+/=_-", c) >= 0
}

// replaceFake swaps each key's fake for its real value in s, plain and inside
// base64 tokens, and reports which keys were found.
func replaceFake(s string, keys []Key, found map[int]bool) string {
	for i, k := range keys {
		if k.Fake != "" && strings.Contains(s, k.Fake) {
			found[i] = true
			s = strings.ReplaceAll(s, k.Fake, k.Real)
		}
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && isBase64Byte(s[j]) {
			j++
		}
		tok := s[i:j]
		if j-i < 16 {
			b.WriteString(tok)
		} else {
			b.WriteString(replaceInBase64(tok, keys, found))
		}
		if j < len(s) {
			b.WriteByte(s[j])
		}
		i = j + 1
	}
	return b.String()
}

func replaceInBase64(tok string, keys []Key, found map[int]bool) string {
	for _, enc := range base64Encodings {
		raw, err := enc.DecodeString(tok)
		if err != nil {
			continue
		}
		dec, changed := string(raw), false
		for i, k := range keys {
			if k.Fake != "" && strings.Contains(dec, k.Fake) {
				found[i], changed = true, true
				dec = strings.ReplaceAll(dec, k.Fake, k.Real)
			}
		}
		if changed {
			return enc.EncodeToString([]byte(dec))
		}
		return tok
	}
	return tok
}

func routed(k Key, host string, port int, path string) bool {
	for _, rt := range k.Routes {
		p := rt.Port
		if p == 0 {
			p = 443
		}
		if p == port && hostMatches(rt.Host, host) && strings.HasPrefix(path, rt.Path) {
			return true
		}
	}
	return false
}

// Swap puts the real value in place of each fake in the headers and query of
// req, but only where a route of that key allows host. A non-empty refusal means
// the request must not be sent; it is then left unchanged.
func Swap(req *http.Request, host string, keys []Key) (swapped []Key, refusal string) {
	port := 443
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		if n, err := strconv.Atoi(p); err == nil {
			port = n
		}
	}
	if h, err := ParseHost(host, false); err == nil {
		host = h
	}
	found := map[int]bool{}
	headers := map[string][]string{}
	for name, vals := range req.Header {
		if c := http.CanonicalHeaderKey(name); c == "Connection" || c == "Upgrade" {
			continue
		}
		out := make([]string, len(vals))
		for i, v := range vals {
			out[i] = replaceFake(v, keys, found)
		}
		headers[name] = out
	}
	var query []string
	nameHit := map[int]bool{}
	if req.URL != nil && req.URL.RawQuery != "" {
		for _, pair := range strings.Split(req.URL.RawQuery, "&") {
			n, v, hasV := strings.Cut(pair, "=")
			un, _ := url.QueryUnescape(n)
			uv, _ := url.QueryUnescape(v)
			replaceFake(un, keys, nameHit)
			if nv := replaceFake(uv, keys, found); nv != uv {
				pair = n + "=" + url.QueryEscape(nv)
			} else if hasV {
				pair = n + "=" + v
			}
			query = append(query, pair)
		}
	}
	for i := range nameHit {
		found[i] = true
	}
	path := ""
	if req.URL != nil {
		path = req.URL.Path
	}
	for i, k := range keys {
		if found[i] && (nameHit[i] || !routed(k, host, port, path)) {
			return nil, "reet: the key " + k.Name + " is not routed to " + host + "."
		}
	}
	for name, vals := range headers {
		req.Header[name] = vals
	}
	if query != nil {
		req.URL.RawQuery = strings.Join(query, "&")
	}
	for i, k := range keys {
		if found[i] {
			swapped = append(swapped, k)
		}
	}
	return swapped, ""
}

// Unswap puts the fake back in place of the real value in response headers.
func Unswap(h http.Header, swapped []Key) {
	for _, vals := range h {
		for i, v := range vals {
			for _, k := range swapped {
				if k.Real != "" {
					v = strings.ReplaceAll(v, k.Real, k.Fake)
				}
			}
			vals[i] = v
		}
	}
}
