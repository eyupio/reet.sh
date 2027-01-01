package vmegress

import (
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var base64Encodings = []*base64.Encoding{
	base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
}

func isBase64Byte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("+/=_-", c) >= 0
}

// swapIn puts k's real value in place of its fake in s, plain and inside base64 tokens, and reports whether the fake
// was there.
func swapIn(s string, k Key) (string, bool) {
	if k.Fake == "" {
		return s, false
	}
	found := strings.Contains(s, k.Fake)
	s = strings.ReplaceAll(s, k.Fake, k.Real)
	var b strings.Builder
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && isBase64Byte(s[j]) {
			j++
		}
		tok := s[i:j]
		if j-i >= 16 {
			var hit bool
			tok, hit = swapInBase64(tok, k)
			found = found || hit
		}
		b.WriteString(tok)
		if j < len(s) {
			b.WriteByte(s[j])
		}
		i = j + 1
	}
	return b.String(), found
}

func swapInBase64(tok string, k Key) (string, bool) {
	for _, enc := range base64Encodings {
		raw, err := enc.DecodeString(tok)
		if err != nil {
			continue
		}
		if !strings.Contains(string(raw), k.Fake) {
			return tok, false
		}
		return enc.EncodeToString([]byte(strings.ReplaceAll(string(raw), k.Fake, k.Real))), true
	}
	return tok, false
}

// cleanPath reports whether u's path needs no resolving: an upstream may resolve
// dot segments and encoded slashes differently from a prefix test.
func cleanPath(u *url.URL) bool {
	// What is left after one decoding, some servers decode again, and some end a segment at a semicolon.
	if strings.ContainsFunc(u.Path, func(r rune) bool {
		// Past ASCII only what names are written in: a look-alike of a dot or a slash is neither letter nor number.
		return r < 0x20 || r == 0x7f || r > 0x7f && !unicode.In(r, unicode.L, unicode.M, unicode.N) || r == '%' || r == ';' || r == '\\'
	}) {
		return false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg != "" && strings.Trim(seg, ".+ ") == "" {
			return false
		}
	}
	for _, seg := range strings.Split(u.EscapedPath(), "/") {
		l := strings.ToLower(seg)
		if l == "." || l == ".." || l == "%2e" || l == ".%2e" || l == "%2e." || l == "%2e%2e" ||
			strings.Contains(l, "%2f") || strings.Contains(l, "%5c") {
			return false
		}
	}
	c := path.Clean(u.Path)
	if strings.HasSuffix(u.Path, "/") && c != "/" {
		c += "/"
	}
	return u.Path == "" || c == u.Path
}

// under is whether path is route or beneath it. A repository's address may end in .git, and is the same repository.
func under(path, route string) bool {
	rest, ok := strings.CutPrefix(path, route)
	return ok && (rest == "" || strings.HasSuffix(route, "/") || rest[0] == '/' || rest == ".git" || strings.HasPrefix(rest, ".git/"))
}

// credentialHeaders are where any key's fake is swapped on its route.
var credentialHeaders = []string{"Authorization", "X-Api-Key"}

// spots are the headers and query parameters where k's fake may be swapped on a request to host:port for u, and ok
// is whether k is routed there at all. elsewhere is the path a route of k names on host when u is not under it.
func spots(k Key, host string, port int, u *url.URL) (headers, query []string, ok bool, elsewhere string) {
	p := ""
	if u != nil {
		p = u.Path
	}
	for _, rt := range k.Routes {
		rp := rt.Port
		if rp == 0 {
			rp = 443
		}
		if rp != port || !hostMatches(rt.Host, host) {
			continue
		}
		if rt.Path != "" && !under(p, rt.Path) {
			elsewhere = rt.Path
			continue
		}
		if rt.Path != "" && !cleanPath(u) {
			elsewhere = rt.Path + ", on a path no service could read as another"
			continue
		}
		ok = true
		headers, query = append(headers, rt.Headers...), append(query, rt.Query...)
	}
	return append(headers, credentialHeaders...), query, ok, elsewhere
}

type queryPair struct {
	raw, name, value string
	clean, swapped   bool
}

// Swap puts the real value in place of each fake where a sign-in goes: Authorization and X-Api-Key, and the headers
// and query parameters its route names, and only where a route of that key allows host. A fake anywhere else in
// the headers, the query or the path refuses the request: an upstream could keep a real value there and show it
// back. A non-empty refusal means the request must not be sent; it is then left unchanged.
func Swap(req *http.Request, host string, keys []Key) (swapped []Key, refusal string) {
	port, bad := 443, false
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		n, err := strconv.Atoi(p)
		port, bad = n, err != nil || n < 1 || n > 65535
	}
	if h, err := ParseHost(host, false); err == nil {
		host = h
	} else {
		bad = true
		host = strings.Map(func(r rune) rune {
			if r < 0x20 || r > 0x7e {
				return -1
			}
			return r
		}, host)
	}
	header := req.Header.Clone()
	var query []queryPair
	path := ""
	if req.URL != nil {
		path = req.URL.Path + " " + req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			for _, raw := range strings.Split(req.URL.RawQuery, "&") {
				n, v, _ := strings.Cut(raw, "=")
				un, err1 := url.QueryUnescape(n)
				uv, err2 := url.QueryUnescape(v)
				query = append(query, queryPair{raw: raw, name: un, value: uv, clean: err1 == nil && err2 == nil})
			}
		}
	}
	for _, k := range keys {
		hs, qs, ok, elsewhere := spots(k, host, port, req.URL)
		line := "reet: the key " + k.Name + " may only be sent to " + host + " where a sign-in goes."
		if bad || !ok {
			line = "reet: the key " + k.Name + " is not routed to " + host + "."
			if elsewhere != "" && !bad {
				line = "reet: the key " + k.Name + " may be sent to " + host + " only under " + elsewhere + "."
			}
		}
		hit := false
		for name, vals := range header {
			for i, v := range vals {
				nv, found := swapIn(v, k)
				if !found {
					continue
				}
				if bad || !ok || !slices.Contains(hs, http.CanonicalHeaderKey(name)) {
					return nil, line
				}
				vals[i], hit = nv, true
			}
		}
		for i, q := range query {
			_, inRaw := swapIn(q.raw, k)
			_, inName := swapIn(q.name, k)
			nv, inValue := swapIn(q.value, k)
			if !inRaw && !inName && !inValue {
				continue
			}
			if bad || !ok || inName || !q.clean || !slices.Contains(qs, q.name) {
				return nil, line
			}
			query[i].value, query[i].swapped, hit = nv, true, true
		}
		if _, found := swapIn(path, k); found {
			return nil, line
		}
		if hit {
			swapped = append(swapped, k)
		}
	}
	req.Header = header
	if query != nil {
		pairs := make([]string, len(query))
		for i, q := range query {
			pairs[i] = q.raw
			if q.swapped {
				n, _, _ := strings.Cut(q.raw, "=")
				pairs[i] = n + "=" + url.QueryEscape(q.value)
			}
		}
		req.URL.RawQuery = strings.Join(pairs, "&")
	}
	return swapped, ""
}

// Unswap puts the fake back in place of the real value in response headers, in each form that a site is likely to show
// it in: as it is, percent-escaped by the usual rules, also more than once, or in base64, escaped or not. The base64 of a
// value that was escaped first is not looked for.
func Unswap(h http.Header, swapped []Key) {
	for _, vals := range h {
		for i, v := range vals {
			for _, k := range swapped {
				if k.Real != "" {
					v = unswapIn(v, k)
				}
			}
			vals[i] = v
		}
	}
}

func unswapIn(v string, k Key) string {
	v = strings.ReplaceAll(v, k.Real, k.Fake)
	real, _, _ := unescapeAll(k.Real) // a value may itself look escaped
	v = replaceEscaped(v, real, real != k.Real, func(text string, i int) (int, int, string) { return i, i + len(real), k.Fake })
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		for before := range 3 {
			// What the value alone decides of its base64, with that many bytes before it in a group of three.
			lead := []int{0, 2, 3}[before]
			core := enc.EncodeToString(append(make([]byte, before), k.Real...))[lead : (before+len(k.Real))*8/6]
			// Where a token ends that was read and had no value to put the fake for, by where in a group of four its reading
			// began, as the value may still stand at another: so each is read at most four times, however often it has core.
			var read [4]int
			v = replaceEscaped(v, core, false, func(text string, i int) (int, int, string) {
				start, end := max(0, i-lead), i+len(core)
				if i < read[start%4] {
					return i, end, ""
				}
				for end < len(text) && isBase64Byte(text[end]) && text[end] != '=' {
					end++
				}
				if (end-start)%4 == 1 {
					end--
				}
				// The value's own part is often the same in both alphabets, so the whole token says which it is in.
				whole := start
				for whole > 0 && isBase64Byte(text[whole-1]) && text[whole-1] != '=' {
					whole--
				}
				alphabets := []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding}
				if strings.ContainsAny(text[whole:end], "-_") {
					slices.Reverse(alphabets)
				}
				for _, enc := range alphabets {
					raw, err := enc.DecodeString(text[start:end])
					if err != nil || !strings.Contains(string(raw), k.Real) {
						continue
					}
					fake := enc.EncodeToString([]byte(strings.ReplaceAll(string(raw), k.Real, k.Fake)))
					if strings.HasPrefix(text[end:], "=") || (end-start)%4 == 0 { // one that needed none is taken for one that would have it
						end += len(text[end:]) - len(strings.TrimLeft(text[end:], "="))
						fake += strings.Repeat("=", (4-len(fake)%4)%4)
					}
					return start, end, fake
				}
				read[start%4] = end
				return i, i + len(core), "" // no whole token, and still most of the value
			})
		}
	}
	return v
}

// replaceEscaped puts what by gives in place of each want that v holds once nothing in it is escaped, and escapes that as
// often as what it replaces was. by is given that text and where want is in it, and gives which part to replace.
func replaceEscaped(v, want string, escaped bool, by func(text string, i int) (from, to int, with string)) string {
	text, at, depths := unescapeAll(v)
	if !strings.Contains(text, want) {
		return v
	}
	orig := func(i int) int {
		if at == nil {
			return i
		}
		return at[i]
	}
	var b strings.Builder
	done := 0
	for {
		i := strings.Index(text[done:], want)
		if i < 0 {
			break
		}
		from, to, with := by(text, done+i)
		from = max(from, done)
		times := 0
		if depths != nil {
			times = slices.Max(append(depths[from:to:to], 0))
		}
		if escaped {
			times--
		}
		for range min(times, 8) { // each makes it longer, and a guest may ask for thousands
			with = url.QueryEscape(with)
		}
		b.WriteString(v[orig(done):orig(from)] + with)
		done = to
	}
	return b.String() + v[orig(done):]
}

// unescapeAll undoes s's percent-escapes, however many times it was escaped: %2B, %252B and %25252b are each a +. at is
// where in s each byte of text began, with s's length last, and depths how many times each was escaped. Both are nil where
// s has no percent sign.
func unescapeAll(s string) (text string, at, depths []int) {
	if !strings.Contains(s, "%") {
		return s, nil, nil
	}
	b := make([]byte, 0, len(s))
	at, depths = make([]int, 0, len(s)+1), make([]int, 0, len(s))
	for i := 0; i < len(s); {
		at = append(at, i)
		if s[i] != '%' {
			b, depths = append(b, s[i]), append(depths, 0)
			i++
			continue
		}
		j, times := i+1, 1
		for strings.HasPrefix(s[j:], "25") {
			j, times = j+2, times+1
		}
		var c [1]byte
		if n, err := hex.Decode(c[:], []byte(s[j:min(j+2, len(s))])); err != nil || n == 0 {
			c[0], times = '%', times-1 // the last 25 was a % of its own, or there is no escape
		} else {
			j += 2
		}
		b, depths, i = append(b, c[0]), append(depths, times), j
	}
	return string(b), append(at, len(s)), depths
}
