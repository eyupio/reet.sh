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
// renewing waits on the sign-in service, and no other request should. A project's is none where the machine does not say
// that it is still what it was. keys is not changed.
func (p *Proxy) resolve(r *http.Request, keys []Key) (resolved []Key, line string) {
	keys = slices.Clone(keys)
	for i, k := range keys {
		if !carries(r, k) {
			continue
		}
		if k.Project != "" {
			keys[i].Real = p.varNow(k)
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

// varNow is the value a project's variable has now, or "" where the machine does not say that it is still there, for the
// same sites.
func (p *Proxy) varNow(k Key) string {
	if p.Var == nil {
		return ""
	}
	v, ok := p.Var(k)
	if !ok {
		return ""
	}
	return v
}

// goneError is a project's variable that a request carries and the machine no longer has as it was: the line that the
// guest is shown. It names the variable only.
type goneError string

const notSent = "not sent"

func (e goneError) Error() string { return string(e) }

func gone(k Key, so string) goneError {
	return goneError("reet: " + k.Name + " was removed or changed in reet, so this request was " + so + ".")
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
	refused func(line string) // logs a refusal
}

// unchanged is an error once a project's variable that the request carries is not what was put in it, and logs it. It is
// asked last before each sending: a guest decides how long a request's body takes, and a service how long its answer does.
func (t *keyedTrip) unchanged(so string) error {
	for _, k := range t.swapped {
		if k.Project != "" && t.p.varNow(k) != k.Real {
			err := gone(k, so)
			t.refused(string(err))
			return err
		}
	}
	return nil
}

// bodyCheck is how long pieces of a body go on after the machine last said that a variable is there. Asking reads a file.
const bodyCheck = 250 * time.Millisecond

// watchedBody is a body that is sent as it comes, which ends within bodyCheck of a variable that went ahead of it no longer
// being what it was, and never finishes after that. What the service has by then it keeps.
type watchedBody struct {
	io.ReadCloser
	trip  *keyedTrip
	asked time.Time
	cut   bool
}

func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == nil && time.Since(b.asked) < bodyCheck {
		return n, nil
	}
	b.asked = time.Now()
	if gone := b.trip.unchanged("cut off"); gone != nil {
		b.cut = true
		return 0, gone
	}
	return n, err
}

// Close leaves a body that was cut off to the guest's server: closing it reads on for the rest, and until then the
// transport would keep the site's connection open.
func (b *watchedBody) Close() error {
	if b.cut {
		return nil
	}
	return b.ReadCloser.Close()
}

// send sends req, whose body is not kept.
func (t *keyedTrip) send(req *http.Request) (*http.Response, error) {
	if slices.ContainsFunc(t.swapped, func(k Key) bool { return k.Project != "" }) {
		req.Body = &watchedBody{ReadCloser: req.Body, trip: t}
	}
	return t.told(t.base.RoundTrip(req))
}

// release gives back the memory kept for the body, once the request is answered.
func (t *keyedTrip) release() { t.p.held.Add(-t.held) }

func (t *keyedTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil && req.Body != http.NoBody {
		// Only a body whose length is known is kept: one that streams may wait on the answer before it ends.
		n := req.ContentLength
		if n < 0 || n > maxRetryBody {
			return t.send(req)
		}
		t.held = n
		if t.p.held.Add(n) > maxHeld {
			return t.send(req)
		}
		body, err := io.ReadAll(io.LimitReader(req.Body, maxRetryBody))
		if err != nil {
			return nil, err
		}
		req.Body.Close()
		// The transport asks for the body again when a connection ends before the service took the request.
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		req.Body, _ = req.GetBody()
		if err := t.unchanged(notSent); err != nil {
			return nil, err
		}
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil || !refusedKey(t.host, resp, req) {
		return t.told(resp, err)
	}
	again := req.Clone(req.Context())
	renewed, before := false, slices.Clone(t.swapped)
	for i, k := range t.swapped {
		// A project's variable was read just before it was sent. A sign-in whose value it has, or holds, cannot be told from
		// it below, and is taken from the machine by the next request instead.
		if k.Project != "" || slices.ContainsFunc(t.swapped, func(v Key) bool { return v.Project != "" && strings.Contains(v.Real, k.Real) }) {
			continue
		}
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
	if renewed && t.unchanged(notSent) != nil {
		copy(t.swapped, before) // what resp may tell of is what was sent
		renewed = false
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
