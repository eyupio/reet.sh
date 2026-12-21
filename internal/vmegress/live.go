package vmegress

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/eyupio/reet.sh/internal/claudesignin"
)

const signedOut = "reet: the Claude sign-in made on this machine has expired and could not be renewed. Sign in again on the machine with reet agent vm signin claude."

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

// resolve gives keys with each live key's current value as Real, or none when it has run out. keys is not changed.
func (p *Proxy) resolve(ctx context.Context, keys []Key) []Key {
	if !slices.ContainsFunc(keys, func(k Key) bool { return k.Live != "" }) {
		return keys
	}
	keys = slices.Clone(keys)
	for i, k := range keys {
		if k.Live != "" {
			keys[i].Real, _ = p.store(k.Live).Current(ctx, "")
		}
	}
	return keys
}
