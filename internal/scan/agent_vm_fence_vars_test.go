package scan

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
	"golang.org/x/net/http2"
)

// vmRouted is long enough for a stand-in, and vmSite where it may go.
const vmRouted, vmSite = "tok_x9" + vmMarker + "b1e8d64c0a9f5372", "api.example.com"

// newFencedVars is a machine whose VMs are fenced, with a machine's sign-in, a template that takes variables, TOKEN of
// project A for vmSite and its DB_URL as a real value.
func newFencedVars(t *testing.T) *varsMachine {
	t.Helper()
	config, h, _ := fencedMachine(t)
	m := &varsMachine{config: config, h: h, store: projectvars.Beside(config)}
	if err := editAgentConfig(config, func(c *agentConfig) error {
		c.VMs.TemplateFenceable, c.VMs.TemplateVars = true, templated(t, h)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	vmOK(t, config, "fence", "on")
	m.route(t, "TOKEN", vmRouted, vmSite)
	m.put(t, vmProjectA, "DB_URL", vmMarker+"-db")
	vmServe = func(_ context.Context, h *vmhost.Host, name string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		m.handed = append(m.handed, values)
		noteTaken(t, h, name)
		return vmhost.Served{Enrolled: true}, nil
	}
	return m
}

func (m *varsMachine) route(t *testing.T, name, value string, sites ...string) {
	t.Helper()
	if err := m.store.Put(vmProjectA, projectvars.Variable{Name: name, Value: value, Routes: sites}); err != nil {
		t.Fatal(err)
	}
}

// fencedStart runs req and gives what the guest was handed and its proxy given.
func (m *varsMachine) fencedStart(t *testing.T, req terminalproto.VMMake) (map[string]string, vmegress.Config) {
	t.Helper()
	m.handed = nil
	os.Remove(filepath.Join(m.h.Dir, req.Name, "given.json"))
	if r := m.run(t, req); r != (terminalproto.VMMakeResult{Booted: true}) || len(m.handed) != 1 {
		t.Fatalf("%+v, handed %d times", r, len(m.handed))
	}
	return m.handed[0], egressGiven(t, m.h, req.Name)
}

func keysNamed(cfg vmegress.Config, name string) (found []vmegress.Key) {
	for _, k := range cfg.Rules.Keys {
		if k.Name == name {
			found = append(found, k)
		}
	}
	return found
}

func fencedMake(name, names string) terminalproto.VMMake {
	return terminalproto.VMMake{Name: name, Project: vmProjectA, VarNames: names}
}

func TestAFencedVMIsHandedAStandInForAVariable(t *testing.T) {
	m := newFencedVars(t)
	handed, cfg := m.fencedStart(t, fencedMake("vm-a", "DB_URL,TOKEN"))
	fake := handed["TOKEN"]
	if len(fake) != len(vmRouted) || strings.Contains(fake, "marker") {
		t.Fatalf("handed %q", fake)
	}
	if handed["DB_URL"] != vmMarker+"-db" || handed[vmhost.ProjectVarsName] != "DB_URL,TOKEN" || handed["ANTHROPIC_API_KEY"] == fenceKey || handed["REET_EGRESS_CA"] == "" {
		t.Fatalf("handed %v", handed)
	}
	keys := keysNamed(cfg, "TOKEN")
	if len(keys) != 1 || keys[0].Fake != fake || keys[0].Real != "" || keys[0].Project != vmProjectA || keys[0].ID == "" ||
		len(keys[0].Routes) != 1 || keys[0].Routes[0].Host != vmSite {
		t.Fatalf("its proxy was given %+v", keys)
	}
	if len(keysNamed(cfg, "DB_URL")) != 0 || len(keysNamed(cfg, "ANTHROPIC_API_KEY")) != 1 || len(cfg.Rules.Keys) != 2 {
		t.Fatalf("its proxy was given %d keys", len(cfg.Rules.Keys))
	}
	// Another VM of the project has another, and so has another variable of the same value.
	m.route(t, "TOKEN_TOO", vmRouted, vmSite)
	other, _ := m.fencedStart(t, fencedMake("vm-b", "TOKEN,TOKEN_TOO"))
	if other["TOKEN"] == fake || other["TOKEN_TOO"] == other["TOKEN"] || other["DB_URL"] != "" {
		t.Fatalf("handed %v", other)
	}
	// Started again it keeps its own, for a new value too. One removed and added again is another variable.
	m.stop(t, "vm-a")
	m.route(t, "TOKEN", vmRouted+"ff", vmSite)
	wake := fencedMake("vm-a", "DB_URL,TOKEN")
	wake.Again = true
	if again, _ := m.fencedStart(t, wake); again["TOKEN"] != fake {
		t.Fatalf("handed %q, which was %q", again["TOKEN"], fake)
	}
	m.stop(t, "vm-a")
	if err := m.store.Remove(vmProjectA, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	m.route(t, "TOKEN", vmRouted, vmSite)
	if again, _ := m.fencedStart(t, wake); again["TOKEN"] == fake {
		t.Fatal("another variable has the stand-in of one that was removed")
	}
	if out := vmOK(t, m.config, "status"); strings.Contains(out, vmMarker) {
		t.Fatalf("said %q", out)
	}
}

// Where both have the name, the project's is the only one there: no key of the machine's goes to the project's sites, nor
// the other way.
func TestAVariableInPlaceOfASignInIsTheOnlyKeyOfItsName(t *testing.T) {
	m := newFencedVars(t)
	const own = "own_0123456789abcdefghijklmn"
	typed(t, own+"\n")
	vmOK(t, m.config, "signin", "set", "SHARED", "--to", "own.example.com")
	before, cfg := m.fencedStart(t, terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN"})
	if keys := keysNamed(cfg, "SHARED"); len(keys) != 1 || keys[0].Project != "" || keys[0].Real != own {
		t.Fatalf("the machine's own: %d keys", len(keys))
	}
	m.stop(t, "vm-a")
	wake := fencedMake("vm-a", "SHARED,TOKEN")
	wake.Again = true
	// Its value is the machine's too, and still it is no key of the machine's.
	m.route(t, "SHARED", own, vmSite)
	handed, cfg := m.fencedStart(t, wake)
	keys := keysNamed(cfg, "SHARED")
	if len(keys) != 1 || keys[0].Project != vmProjectA || keys[0].Real != "" || keys[0].Routes[0].Host != vmSite || handed["SHARED"] != keys[0].Fake || handed["SHARED"] == before["SHARED"] {
		t.Fatalf("handed %q, its proxy was given %+v", handed["SHARED"], keys)
	}
	m.stop(t, "vm-a")
	m.put(t, vmProjectA, "SHARED", vmMarker+"-real")
	if handed, cfg = m.fencedStart(t, wake); handed["SHARED"] != vmMarker+"-real" || len(keysNamed(cfg, "SHARED")) != 0 {
		t.Fatalf("a real value: handed %q, %d keys", handed["SHARED"], len(keysNamed(cfg, "SHARED")))
	}
}

func TestAFencedVMWhoseVarsCannotBeGivenIsNotStarted(t *testing.T) {
	write := func(entry string) func(*testing.T, *varsMachine) {
		return func(t *testing.T, m *varsMachine) {
			if err := os.WriteFile(filepath.Join(m.store.Dir, vmProjectA+".json"), []byte("["+entry+"]"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for what, c := range map[string]struct {
		spoil func(*testing.T, *varsMachine)
		says  string
	}{
		"gone":                           {func(t *testing.T, m *varsMachine) { _ = m.store.Remove(vmProjectA, "TOKEN") }, "no value for TOKEN"},
		"no site and no choice":          {write(`{"name":"TOKEN","value":"` + vmRouted + `"}`), "For TOKEN, name the sites"},
		"too plain to stand in for":      {write(`{"name":"TOKEN","value":"` + vmMarker[:5] + `","routes":["` + vmSite + `"]}`), "TOKEN is too short"},
		"a site no fence can hold it to": {write(`{"name":"TOKEN","value":"` + vmRouted + `","routes":["*.example.com"]}`), "Site 1"},
		"too many": {func(t *testing.T, m *varsMachine) {
			if err := editAgentConfig(m.config, func(c *agentConfig) error {
				c.VMs.Plain = map[string]bool{}
				for i := range vmhost.MaxSignIns - 1 {
					name := "B_KEY_" + string(rune('A'+i))
					c.VMs.SignIns[name], c.VMs.Plain[name] = "x", true
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}, "TOKEN is one too many"},
	} {
		t.Run(what, func(t *testing.T) {
			m := newFencedVars(t)
			m.fencedStart(t, fencedMake("vm-a", "TOKEN"))
			m.stop(t, "vm-a")
			c.spoil(t, m)
			m.refuses(t, fencedMake("vm-b", "TOKEN"), "TOKEN", c.says)
			wake := fencedMake("vm-a", "TOKEN")
			wake.Again = true
			m.refuses(t, wake, "TOKEN", c.says)
			if _, err := vm(t, m.config, "start", "vm-a"); err == nil || !strings.Contains(err.Error(), "TOKEN") || strings.Contains(err.Error(), vmMarker) {
				t.Fatal(err)
			}
		})
	}
}

// One is as good as in the VM once its proxy says it is what the machine has. In every doubt it says that it is not.
func TestAVMsProxyIsGivenAVariableOnlyAsItWas(t *testing.T) {
	config := enrolledMachine(t, "https://example.invalid")
	store := projectvars.Beside(config)
	m := &varsMachine{config: config, store: store}
	file := filepath.Join(store.Dir, vmProjectA+".json")
	fresh := func(t *testing.T) vmegress.Key {
		t.Helper()
		if err := os.RemoveAll(store.Dir); err != nil {
			t.Fatal(err)
		}
		m.route(t, "TOKEN", vmRouted, vmSite, "b.example.com/v1?header=X-Token")
		v, err := store.Current(vmProjectA, "TOKEN")
		if err != nil {
			t.Fatal(err)
		}
		routes, err := parseRoutes("TOKEN", v.Routes)
		if err != nil {
			t.Fatal(err)
		}
		return vmegress.Key{Name: "TOKEN", Project: vmProjectA, ID: v.ID, Routes: routes}
	}
	k := fresh(t)
	if v, ok := vmVarNow(config, k); !ok || v != vmRouted {
		t.Fatal("not given as it is")
	}
	m.route(t, "TOKEN", vmRouted+"2", vmSite, "b.example.com/v1?header=X-Token")
	m.put(t, vmProjectB, "OTHER", vmMarker)
	if v, ok := vmVarNow(config, k); !ok || v != vmRouted+"2" {
		t.Fatal("replaced: not given as it is")
	}
	for what, change := range map[string]func(*testing.T, *vmegress.Key) error{
		"removed":            func(*testing.T, *vmegress.Key) error { return store.Remove(vmProjectA, "TOKEN") },
		"its project's gone": func(*testing.T, *vmegress.Key) error { return store.Remove(vmProjectA, "") },
		"all cleared":        func(*testing.T, *vmegress.Key) error { return store.Clear() },
		"no folder":          func(*testing.T, *vmegress.Key) error { return os.RemoveAll(store.Dir) },
		"fewer sites":        func(t *testing.T, _ *vmegress.Key) error { m.route(t, "TOKEN", vmRouted, vmSite); return nil },
		"another path": func(t *testing.T, _ *vmegress.Key) error {
			m.route(t, "TOKEN", vmRouted, vmSite, "b.example.com/v2?header=X-Token")
			return nil
		},
		"another site": func(t *testing.T, _ *vmegress.Key) error {
			m.route(t, "TOKEN", vmRouted, "c.example.com", "b.example.com/v1?header=X-Token")
			return nil
		},
		"a real value now": func(t *testing.T, _ *vmegress.Key) error { m.put(t, vmProjectA, "TOKEN", vmRouted); return nil },
		"its name reused": func(t *testing.T, _ *vmegress.Key) error {
			err := store.Remove(vmProjectA, "TOKEN")
			m.route(t, "TOKEN", vmRouted+"3", vmSite, "b.example.com/v1?header=X-Token")
			return err
		},
		"another project's": func(t *testing.T, k *vmegress.Key) error { k.Project = vmProjectB; return nil },
		"no project's":      func(t *testing.T, k *vmegress.Key) error { k.Project = ""; return nil },
		"half written": func(t *testing.T, _ *vmegress.Key) error {
			b, err := os.ReadFile(file)
			return errors.Join(err, os.WriteFile(file, b[:len(b)-1], 0o600))
		},
		"loose":                 func(*testing.T, *vmegress.Key) error { return os.Chmod(file, 0o640) },
		"the folder is loose":   func(*testing.T, *vmegress.Key) error { return os.Chmod(store.Dir, 0o755) },
		"a folder in its place": func(*testing.T, *vmegress.Key) error { return errors.Join(os.Remove(file), os.Mkdir(file, 0o700)) },
		"a link": func(*testing.T, *vmegress.Key) error {
			return errors.Join(os.Rename(file, file+".moved"), os.Symlink(file+".moved", file))
		},
	} {
		t.Run(what, func(t *testing.T) {
			k := fresh(t)
			if err := change(t, &k); err != nil {
				t.Fatal(err)
			}
			if v, ok := vmVarNow(config, k); ok || v != "" {
				t.Fatal("given all the same")
			}
		})
	}
}

// The whole way: what the guest was handed, sent through a proxy with what the start gave it, to a site.
func TestAFencedVMsRequestReachesOnlyItsSiteWithTheRealValue(t *testing.T) {
	m := newFencedVars(t)
	handed, cfg := m.fencedStart(t, fencedMake("vm-a", "DB_URL,TOKEN"))
	seen := make(chan string, 9)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen <- r.Header.Get("Authorization") }))
	t.Cleanup(srv.Close)
	trusted := x509.NewCertPool()
	trusted.AddCert(srv.Certificate())
	logged := filepath.Join(t.TempDir(), "egress.log")
	log, err := vmegress.OpenLog(logged)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	p := &vmegress.Proxy{Rules: cfg.Rules, CAs: cfg.CAs, Log: log, Upstream: &tls.Config{RootCAs: trusted, ServerName: "example.com"},
		Dial: func(ctx context.Context, _ string, _ int) (net.Conn, string) {
			c, err := (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
			if err != nil {
				return nil, "reet: no."
			}
			return c, ""
		},
		Var: func(k vmegress.Key) (string, bool) { return vmVarNow(cfg.Settings, k) }}
	near, far := net.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan struct{})
	go func() { p.ServeConn(ctx, far); close(served) }()
	guest, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(near)
	if err != nil {
		t.Fatal(err)
	}
	open := func(host string) *http2.ClientConn {
		t.Helper()
		body, w := io.Pipe()
		resp, err := guest.RoundTrip(&http.Request{Method: http.MethodConnect, Host: host + ":443", URL: &url.URL{Host: host + ":443"}, Header: http.Header{}, Body: body})
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %v %v", host, resp, err)
		}
		roots := x509.NewCertPool()
		roots.AppendCertsFromPEM(vmegress.Anchors(cfg.CAs, time.Now()))
		cc, err := (&http2.Transport{}).NewClientConn(tls.Client(streamConn{resp.Body, w}, &tls.Config{RootCAs: roots, ServerName: host, NextProtos: []string{"h2"}}))
		if err != nil {
			t.Fatal(err)
		}
		return cc
	}
	send := func(cc *http2.ClientConn, host string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", "https://"+host+"/", nil)
		req.Header.Set("Authorization", "Bearer "+handed["TOKEN"])
		resp, err := cc.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	own, other := open(vmSite), open("api.anthropic.com") // the machine's own sign-in opens that one
	if code, body := send(own, vmSite); code != 200 || <-seen != "Bearer "+vmRouted {
		t.Fatalf("%d %q", code, body)
	}
	if code, body := send(other, "api.anthropic.com"); code != 403 || !strings.Contains(body, "TOKEN is not routed to api.anthropic.com") {
		t.Fatalf("%d %q", code, body)
	}
	m.route(t, "TOKEN", vmRouted+"new", vmSite)
	if code, _ := send(own, vmSite); code != 200 || <-seen != "Bearer "+vmRouted+"new" {
		t.Fatal("the new value was not used")
	}
	if err := m.store.Remove(vmProjectA, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if code, body := send(own, vmSite); code != 403 || !strings.Contains(body, "reet: TOKEN was removed or changed in reet, so this request was not sent.") {
		t.Fatalf("%d %q", code, body)
	}
	cancel()
	<-served
	if b, err := os.ReadFile(logged); err != nil || len(seen) != 0 || !strings.Contains(string(b), "TOKEN was removed") || strings.Contains(string(b), vmMarker) {
		t.Fatalf("the site saw %d more, the log has %s, %v", len(seen), b, err)
	}
}

// streamConn is the guest's end of a tunnel.
type streamConn struct {
	io.ReadCloser
	w *io.PipeWriter
}

func (c streamConn) Write(b []byte) (int, error)      { return c.w.Write(b) }
func (c streamConn) Close() error                     { c.w.Close(); return c.ReadCloser.Close() }
func (c streamConn) LocalAddr() net.Addr              { return portAddr }
func (c streamConn) RemoteAddr() net.Addr             { return portAddr }
func (c streamConn) SetDeadline(time.Time) error      { return nil }
func (c streamConn) SetReadDeadline(time.Time) error  { return nil }
func (c streamConn) SetWriteDeadline(time.Time) error { return nil }

// As TestAVMsVarsAreLeftNowhereOnItsHost, where the proxy has its configuration on a pipe: here the stand-in proxy
// writes that down, so its file shows what a proxy is given.
func TestAFencedVMsVarsAreLeftNowhereOnItsHost(t *testing.T) {
	m := newFencedVars(t)
	m.fencedStart(t, fencedMake("vm-a", "DB_URL,TOKEN"))
	m.stop(t, "vm-a")
	out := vmOK(t, m.config, "start", "vm-a")
	egressGiven(t, m.h, "vm-a")
	if strings.Contains(out, vmMarker) || !strings.Contains(out, "DB_URL, TOKEN") {
		t.Fatalf("said %q", out)
	}
	for _, dir := range []string{m.h.Dir, filepath.Dir(m.config)} {
		if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || filepath.Dir(path) == m.store.Dir {
				return err
			}
			if b, err := os.ReadFile(path); err != nil || bytes.Contains(b, []byte(vmMarker)) {
				t.Errorf("%s holds a value, or cannot be read: %v", path, err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	// What an older reet reads of the record is as it was: stand-ins by name, one of them with a space in it.
	if fakes := m.h.Fakes("vm-a"); fakes["ANTHROPIC_API_KEY"] == "" || len(fakes) != 2 {
		t.Fatalf("kept %v", fakes)
	}
}

// countedRandom is what stand-ins are made from, and how many bytes of it were used.
type countedRandom struct {
	io.Reader
	used int
}

func (c *countedRandom) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.used += n
	return n, err
}

// One takes a while for a long value, and the start makes them with the machine's VMs held to it.
func TestOneStandInIsMadeForEachVariable(t *testing.T) {
	m := newFencedVars(t)
	value := strings.Repeat("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", 20)
	m.route(t, "TOKEN", value, vmSite)
	random := &countedRandom{Reader: rand.Reader}
	rand.Reader = random
	t.Cleanup(func() { rand.Reader = random.Reader })
	if _, err := vmegress.KeepVariable(value, ""); err != nil {
		t.Fatal(err)
	}
	one := random.used
	random.used = 0
	o := vmhost.StartOptions{Project: vmProjectA, VarNames: "TOKEN", Fence: &vmegress.Config{}}
	if _, keys, err := withProjectVars(m.config, nil, nil, nil, o); err != nil || len(keys) != 1 {
		t.Fatal(len(keys), err)
	}
	if random.used > one*3/2 {
		t.Errorf("%d bytes, where one stand-in takes %d", random.used, one)
	}
}

func TestSharedVMVariables(t *testing.T) {
	m := newVarsMachine(t)
	scope := terminalproto.SharedVMVarsPrefix + loaded(t, m.config).ID
	m.put(t, scope, "TOKEN", "shared")
	m.put(t, scope, "REGION", "west")
	m.put(t, scope+"other", "OTHER", "private")
	m.gets(t, terminalproto.VMMake{Name: "vm-a"}, map[string]string{"A_KEY": "one", "TOKEN": "shared", "REGION": "west", vmhost.ProjectVarsName: "REGION,TOKEN"})
	m.stop(t, "vm-a")
	m.gets(t, terminalproto.VMMake{Name: "vm-b", Project: vmProjectA, VarNames: "TOKEN"}, map[string]string{"A_KEY": "one", "TOKEN": vmMarker + "-a", "REGION": "west", vmhost.ProjectVarsName: "REGION,TOKEN"})
	m.stop(t, "vm-b")
	if err := m.store.Remove(scope, "REGION"); err != nil {
		t.Fatal(err)
	}
	m.gets(t, terminalproto.VMMake{Name: "vm-a", Again: true}, map[string]string{"A_KEY": "one", "TOKEN": "shared", vmhost.ProjectVarsName: "TOKEN"})
}

func TestSharedVMVariableUsesItsOwnRoute(t *testing.T) {
	m := newFencedVars(t)
	scope := terminalproto.SharedVMVarsPrefix + loaded(t, m.config).ID
	if err := m.store.Put(scope, projectvars.Variable{Name: "SHARED_KEY", Value: vmRouted, Routes: []string{vmSite}}); err != nil {
		t.Fatal(err)
	}
	handed, cfg := m.fencedStart(t, fencedMake("vm-a", "DB_URL"))
	keys := keysNamed(cfg, "SHARED_KEY")
	if len(keys) != 1 || keys[0].Project != scope || handed["SHARED_KEY"] == vmRouted || handed["SHARED_KEY"] == "" {
		t.Fatal("missing shared stand-in")
	}
	if value, ok := vmVarNow(m.config, keys[0]); !ok || value != vmRouted {
		t.Fatal("shared key could not be read")
	}
	if err := m.store.Remove(scope, "SHARED_KEY"); err != nil {
		t.Fatal(err)
	}
	if _, ok := vmVarNow(m.config, keys[0]); ok {
		t.Fatal("removed key still in use")
	}
}
