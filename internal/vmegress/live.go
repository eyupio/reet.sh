package vmegress

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/claudesignin"
)

const signedOut = "reet: the Claude sign-in made on this machine has expired and could not be renewed. Sign in again on the machine with reet agent vm signin claude."

const notRenewed = "reet: Claude's sign-in service did not answer this machine, so its Claude sign-in could not be renewed. The sign-in is kept. Try again shortly."

// liveClient renews a live sign-in. It goes out from the machine, not through any VM's fence.
var liveClient = &http.Client{Timeout: 30 * time.Second}

// store is the one Store this process keeps for a live sign-in's file, so a failed renewal pauses every request.
func (p *Proxy) store(path string) *claudesignin.Store {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.live == nil {
		p.live = map[string]*claudesignin.Store{}
	}
	s := p.live[path]
	if s == nil {
		s = &claudesignin.Store{Path: path, Client: liveClient, TokenURL: p.liveTokenURL, Now: p.Now}
		p.live[path] = s
	}
	return s
}

// settle waits for each live sign-in's renewal under way, before this process ends.
func (p *Proxy) settle() {
	p.mu.Lock()
	stores := slices.Collect(maps.Values(p.live))
	p.mu.Unlock()
	for _, s := range stores {
		s.Settle()
	}
}

// resolve gives keys with the current value as Real of each live key whose stand-in r carries, or none when it has
// run out, with the line saying why. Only those: renewing waits on the sign-in service, and no other request should.
// keys is not changed.
func (p *Proxy) resolve(r *http.Request, keys []Key) (resolved []Key, line string) {
	if !slices.ContainsFunc(keys, func(k Key) bool { return k.Live != "" }) {
		return keys, ""
	}
	keys = slices.Clone(keys)
	for i, k := range keys {
		if k.Live != "" && carries(r, k) {
			var err error
			switch keys[i].Real, err = p.store(k.Live).Current(r.Context(), ""); {
			case errors.Is(err, claudesignin.ErrNotRenewed):
				line = notRenewed
			case err != nil:
				line = signedOut
			}
		}
	}
	return keys, line
}

// carries is whether k's stand-in is anywhere in r that Swap looks, base64 included.
func carries(r *http.Request, k Key) bool {
	for _, vals := range r.Header {
		for _, v := range vals {
			if _, found := swapIn(v, k); found {
				return true
			}
		}
	}
	if r.URL == nil {
		return false
	}
	_, found := swapIn(r.URL.RawQuery+" "+r.URL.Path+" "+r.URL.EscapedPath(), k)
	return found
}

// maxRetryBody is the largest request body kept so that a request a live sign-in was refused for can be sent again.
const maxRetryBody = 8 << 20

// liveRetry sends a request once more, with the renewed value, when the provider refuses a live sign-in that was
// renewed meanwhile: by another VM's proxy, or by signing in again on the machine. It changes swapped in place, so
// the response's headers get the stand-in back for the value that was last sent.
type liveRetry struct {
	p       *Proxy
	base    http.RoundTripper
	host    string
	swapped []Key
}

func (t *liveRetry) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil && req.Body != http.NoBody {
		// Only a body whose length is known is kept: one that streams may wait on the answer before it ends.
		if req.ContentLength < 0 || req.ContentLength > maxRetryBody {
			return t.base.RoundTrip(req)
		}
		var err error
		if body, err = io.ReadAll(io.LimitReader(req.Body, maxRetryBody)); err != nil {
			return nil, err
		}
		req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil || !t.refused(resp, req) {
		return resp, err
	}
	again := req.Clone(req.Context())
	renewed := false
	for i, k := range t.swapped {
		if k.Live == "" {
			continue
		}
		fresh, err := t.p.store(k.Live).Current(req.Context(), k.Real)
		if err != nil || fresh == k.Real {
			continue
		}
		// The value sent is put in place of the one refused, wherever Swap put it, base64 included.
		change := Key{Fake: k.Real, Real: fresh}
		for _, vals := range again.Header {
			for j, v := range vals {
				vals[j], _ = swapIn(v, change)
			}
		}
		again.URL.RawQuery, _ = swapIn(again.URL.RawQuery, change)
		t.swapped[i].Real, renewed = fresh, true
	}
	if !renewed {
		return resp, nil
	}
	resp.Body.Close()
	if body != nil {
		again.Body = io.NopCloser(bytes.NewReader(body))
	}
	return t.base.RoundTrip(again)
}

// refused is whether resp refuses the sign-in: a 401 anywhere, or a 403 on Anthropic's messages API, which answers
// a revoked subscription token so.
func (t *liveRetry) refused(resp *http.Response, req *http.Request) bool {
	return resp.StatusCode == http.StatusUnauthorized ||
		resp.StatusCode == http.StatusForbidden && t.host == "api.anthropic.com" && strings.HasPrefix(req.URL.Path, "/v1/messages")
}
