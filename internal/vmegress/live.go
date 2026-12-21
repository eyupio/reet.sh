package vmegress

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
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

// resolve gives keys with the value each has on the machine now as Real, for those whose stand-in r carries: a live
// key's is renewed where it has run out, and is none, with the line saying why, when it cannot be. Only those:
// renewing waits on the sign-in service, and no other request should. keys is not changed.
func (p *Proxy) resolve(r *http.Request, keys []Key) (resolved []Key, line string) {
	keys = slices.Clone(keys)
	for i, k := range keys {
		if !carries(r, k) {
			continue
		}
		if k.Live == "" {
			if v := p.fresh(k, ""); v != "" {
				keys[i].Real = v
			}
			continue
		}
		var err error
		switch keys[i].Real, err = p.store(k.Live).Current(r.Context(), ""); {
		case errors.Is(err, claudesignin.ErrNotRenewed):
			line = notRenewed
		case err != nil:
			line = signedOut
		}
	}
	return keys, line
}

func (p *Proxy) fresh(k Key, refused string) string {
	if p.Fresh == nil {
		return ""
	}
	return p.Fresh(k, refused)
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

// maxRetryBody is the largest request body kept so that the request can be sent again, and maxHeld how much of them
// is kept at once for one VM: the memory is the machine's.
const (
	maxRetryBody = 8 << 20
	maxHeld      = 64 << 20
)

// keyedTrip sends a request that carries a real key. It is sent again where the service never took it, and once more
// with the key's new value where the service refused the old one: renewed meanwhile by another VM's proxy, or set
// again on the machine. It changes swapped in place, so the response's headers get the stand-in back for the value
// that was last sent.
type keyedTrip struct {
	p       *Proxy
	base    http.RoundTripper
	host    string
	port    int
	swapped []Key
	held    int64
}

// release gives back the memory kept for the body, once the request is answered.
func (t *keyedTrip) release() { t.p.held.Add(-t.held) }

func (t *keyedTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil && req.Body != http.NoBody {
		// Only a body whose length is known is kept: one that streams may wait on the answer before it ends.
		n := req.ContentLength
		if n < 0 || n > maxRetryBody {
			return t.told(t.base.RoundTrip(req))
		}
		t.held = n
		if t.p.held.Add(n) > maxHeld {
			return t.told(t.base.RoundTrip(req))
		}
		body, err := io.ReadAll(io.LimitReader(req.Body, maxRetryBody))
		if err != nil {
			return nil, err
		}
		req.Body.Close()
		// The transport asks for the body again when a connection ends before the service took the request.
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		req.Body, _ = req.GetBody()
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil || !refusedKey(t.host, resp, req) {
		return t.told(resp, err)
	}
	again := req.Clone(req.Context())
	renewed := false
	for i, k := range t.swapped {
		fresh := ""
		if k.Live == "" {
			fresh = t.p.fresh(k, k.Real)
		} else if v, err := t.p.store(k.Live).Current(req.Context(), k.Real); err == nil {
			fresh = v
		}
		if fresh == "" || fresh == k.Real {
			continue
		}
		// The value sent is put in place of the one refused, wherever Swap put it, base64 included.
		change := Key{Fake: k.Real, Real: fresh}
		for _, vals := range again.Header {
			for j, v := range vals {
				vals[j], _ = swapIn(v, change)
			}
		}
		pairs := strings.Split(again.URL.RawQuery, "&")
		for j, pair := range pairs {
			name, v, _ := strings.Cut(pair, "=")
			if plain, err := url.QueryUnescape(v); err == nil { // Swap put it there escaped
				if v, found := swapIn(plain, change); found {
					pairs[j] = name + "=" + url.QueryEscape(v)
				}
			}
		}
		again.URL.RawQuery = strings.Join(pairs, "&")
		t.swapped[i].Real, renewed = fresh, true
	}
	if !renewed {
		return t.told(resp, nil)
	}
	resp.Body.Close()
	if req.GetBody != nil {
		again.Body, _ = req.GetBody()
	}
	return t.told(t.base.RoundTrip(again))
}

// told keeps what the answer says of the keys sent.
func (t *keyedTrip) told(resp *http.Response, err error) (*http.Response, error) {
	if err == nil {
		t.p.noteKeys(t.host, t.port, t.swapped, resp)
	}
	return resp, err
}

// refusedKey is whether resp refuses the sign-in: a 401 anywhere, or a 403 on Anthropic's messages API, which answers
// a revoked subscription token so.
func refusedKey(host string, resp *http.Response, req *http.Request) bool {
	return resp.StatusCode == http.StatusUnauthorized ||
		resp.StatusCode == http.StatusForbidden && host == "api.anthropic.com" && strings.HasPrefix(req.URL.Path, "/v1/messages")
}

// RefusedKey is a key a service refused the last time it was sent there. It never holds the value.
type RefusedKey struct {
	Key, Host string
	Status    int
	At        time.Time
}

// noteKeys keeps which keys a service refuses now, in the log and in KeysFile, until it takes them again.
func (p *Proxy) noteKeys(host string, port int, sent []Key, resp *http.Response) {
	refused := resp.Request != nil && refusedKey(host, resp, resp.Request)
	if !refused && resp.StatusCode >= 400 {
		return // it says nothing of the key
	}
	p.keysMu.Lock()
	defer p.keysMu.Unlock()
	changed := false
	for _, k := range sent {
		id := k.Name + " " + host
		_, was := p.refusedKeys[id]
		if refused {
			l := p.newStream(host, port, Open, "reet: "+k.Name+" was refused by "+host+" ("+strconv.Itoa(resp.StatusCode)+").").line
			l.Keys = []string{k.Name}
			p.log(l)
			if !was {
				if p.refusedKeys == nil {
					p.refusedKeys = map[string]RefusedKey{}
				}
				p.refusedKeys[id] = RefusedKey{Key: k.Name, Host: host, Status: resp.StatusCode, At: p.now().UTC()}
			}
		} else if was {
			delete(p.refusedKeys, id)
		}
		changed = changed || refused != was
	}
	if changed && p.KeysFile != "" {
		b, _ := json.Marshal(slices.Collect(maps.Values(p.refusedKeys)))
		if os.WriteFile(p.KeysFile+".new", b, 0o600) == nil {
			os.Rename(p.KeysFile+".new", p.KeysFile)
		}
	}
}
