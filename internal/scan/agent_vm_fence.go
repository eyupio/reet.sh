package scan

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
	"github.com/tailscale/tailcat"
)

// caRollWithin is how long before the newest authority expires that a new one is made.
const caRollWithin = 30 * 24 * time.Hour

// defaultPlain are the names handed as they are unless the owner routes them.
var defaultPlain = map[string]bool{"ANTHROPIC_CUSTOM_HEADERS": true}

func (s *vmSettings) isPlain(name string) bool {
	return s.Plain[name] || defaultPlain[name] && len(s.Routes[name]) == 0
}

// unrouted is the names of the sign-ins that are neither plain nor routed anywhere.
func (s *vmSettings) unrouted() []string {
	var names []string
	for name := range s.SignIns {
		if !s.isPlain(name) && len(s.Routes[name]) == 0 && len(vmegress.DefaultRoutes[name]) == 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func (s *vmSettings) routesOf(name string) []string {
	if r := s.Routes[name]; len(r) > 0 {
		return r
	}
	return vmegress.DefaultRoutes[name]
}

func (s *vmSettings) parsedRoutes(name string) ([]vmegress.Route, error) {
	return parseRoutes(name, s.routesOf(name))
}

func parseRoutes(name string, given []string) (routes []vmegress.Route, err error) {
	for _, r := range given {
		rt, err := vmegress.ParseRoute(r)
		if err != nil {
			return nil, fmt.Errorf("%s has a route that does not read: %v", name, err)
		}
		routes = append(routes, rt)
	}
	return routes, nil
}

// newestCA is the authority that expires last.
func (s *vmSettings) newestCA() (vmegress.CA, bool) {
	var best vmegress.CA
	found := false
	for _, c := range s.CAs {
		if !found || c.Expires().After(best.Expires()) {
			best, found = c, true
		}
	}
	return best, found
}

// egressConfig is what the egress process is given and what the guest is handed: fakes, plain values and
// REET_EGRESS_CA. It hands the fake kept for a name again (vmegress.Keep) and mints one for a name with none, and
// changes s.CAs (drops authorities already expired, adds one when the newest has under 30 days left), so the caller
// saves the settings. No error quotes a value.
func (s *vmSettings) egressConfig(controller string, relays []string, kept map[string]string, now time.Time) (vmegress.Config, map[string]string, error) {
	if names := s.unrouted(); len(names) > 0 {
		return vmegress.Config{}, nil, fmt.Errorf("%s has no route. Give it one with reet agent vm signin set %s --to HOST, or --plain.", names[0], names[0])
	}
	s.CAs = slices.DeleteFunc(s.CAs, func(c vmegress.CA) bool { return !c.Expires().After(now) })
	if newest, ok := s.newestCA(); !ok || newest.Expires().Sub(now) < caRollWithin {
		ca, err := vmegress.NewCA(now)
		if err != nil {
			return vmegress.Config{}, nil, err
		}
		s.CAs = append(s.CAs, ca)
	}
	names, _ := s.signIns()
	handed := map[string]string{}
	var keys []vmegress.Key
	for _, name := range names {
		value := s.SignIns[name]
		if s.isPlain(name) {
			handed[name] = value
			continue
		}
		fake, err := vmegress.Keep(value, kept[name])
		if err != nil {
			return vmegress.Config{}, nil, fmt.Errorf("%s cannot be swapped for a stand-in: %v. reet agent vm signin set %s sets it again, and with --plain hands it as it is.", name, err, name)
		}
		routes, err := s.parsedRoutes(name)
		if err != nil {
			return vmegress.Config{}, nil, err
		}
		keys = append(keys, vmegress.Key{Name: name, Real: value, Fake: fake, Routes: routes})
		handed[name] = fake
	}
	handed["REET_EGRESS_CA"] = base64.StdEncoding.EncodeToString(vmegress.Anchors(s.CAs, now))
	cfg := vmegress.Config{
		Rules:      vmegress.Rules{Allow: s.Allow, Splice: append([]string{controller}, relays...), Keys: keys},
		CAs:        s.CAs,
		Controller: controller,
	}
	// The proxy uses at most this many, and its log names any it leaves out.
	s.Relays = slices.Clone(relays[:min(len(relays), vmegress.MaxRelays)])
	for _, a := range s.Allow {
		if _, err := netip.ParseAddr(a); err == nil {
			cfg.Listed = append(cfg.Listed, a)
		}
	}
	return cfg, handed, nil
}

// vmStart starts name, fenced where the machine is unless unfenced is set, and gives what its guest is to be handed:
// the real sign-ins unfenced, the stand-ins, plain values and REET_EGRESS_CA fenced. A fenced start saves the
// settings first, as their authority may have rolled. o carries a folder to copy into a new VM, and the project whose
// variables the VM is handed as well (startWithVars), which are read at each start.
func vmStart(ctx context.Context, config, version string, c agentConfig, h *vmhost.Host, name string, unfenced bool, o vmhost.StartOptions) (map[string]string, error) {
	fenced := !unfenced && c.VMs != nil && c.VMs.Fence
	// The controller is asked while gh is: each can take seconds.
	type answer struct {
		relays []string
		err    error
	}
	asked := make(chan answer, 1)
	var controller string
	if fenced {
		var err error
		if controller, err = vmSpliced(c.Server); err != nil {
			return nil, err
		}
		go func(c agentConfig) {
			relays, err := vmRelays(ctx, c, version)
			asked <- answer{relays, err}
		}(c)
	}
	if err := vmFreshGHLogin(config, &c); err != nil {
		return nil, err
	}
	o.Fenceable = c.VMs != nil && c.VMs.TemplateFenceable
	if c.VMs != nil {
		o.VarsTemplate = c.VMs.TemplateVars
	}
	if !fenced {
		_, values := c.VMs.signIns()
		return startWithVars(config, c.ID, h, name, o, values, nil)
	}
	got := <-asked
	if got.err != nil {
		return nil, got.err
	}
	relays := got.relays
	var values map[string]string
	var cfg vmegress.Config
	kept := h.Fakes(name)
	if err := editAgentConfig(config, func(s *agentConfig) error {
		if s.VMs == nil {
			s.VMs = &vmSettings{}
		}
		var err error
		if cfg, values, err = s.VMs.egressConfig(controller, relays, kept, time.Now()); err != nil {
			return err
		}
		return withClaudeLogin(config, s.VMs, &cfg, values, kept)
	}); err != nil {
		return nil, err
	}
	var err error
	if cfg.Settings, err = filepath.Abs(config); err != nil {
		return nil, err
	}
	o.Fence = &cfg
	return startWithVars(config, c.ID, h, name, o, values, kept)
}

// startWithVars starts name and gives what its guest is to be handed: signIns, which are its machine's, and the project's
// variables that o lists. Where it is fenced, o.Fence has the machine's keys, and kept its stand-ins of before.
func startWithVars(config, host string, h *vmhost.Host, name string, o vmhost.StartOptions, signIns, kept map[string]string) (map[string]string, error) {
	var own []vmegress.Key
	if o.Fence != nil {
		own = o.Fence.Rules.Keys
	}
	shared, err := sharedNames(config, host, o.VarNames)
	if err != nil {
		return nil, err
	}
	o.SharedVars = shared != ""
	var values map[string]string
	withVars := func() (err error) {
		var keys []vmegress.Key
		values, keys, err = withVMDefaults(config, host, shared, maps.Clone(signIns), slices.Clone(own), kept, o)
		if err == nil && o.Fence != nil {
			o.Fence.Rules.Keys = keys
		}
		return err
	}
	if err := withVars(); err != nil { // said now, not after minutes of packing a folder
		return nil, err
	}
	// Read again once the start has its turn and nothing but the boot is left, so that one changed meanwhile is not handed
	// as it was.
	refuse := h.Refuse
	defer func() { h.Refuse = refuse }()
	h.Refuse = func() error {
		if refuse != nil {
			if err := refuse(); err != nil {
				return err
			}
		}
		return withVars()
	}
	_, err = h.StartWith(name, o)
	return withOpenCodeModels(withGitIdentity(values)), err
}

// sharedNames excludes overrides before any route or stand-in is created. The
// host's own enrolment selects the file, including for a local CLI start.
func sharedNames(config, host, projectNames string) (string, error) {
	if host == "" {
		return "", nil
	}
	vars, err := projectvars.Beside(config).Read(terminalproto.SharedVMVarsPrefix + host)
	if errors.Is(err, projectvars.ErrNone) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("%w %w", errVMVars, err)
	}
	var names []string
	overrides := strings.Split(projectNames, ",")
	for _, v := range vars {
		if !slices.Contains(overrides, v.Name) {
			names = append(names, v.Name)
		}
	}
	shared := strings.Join(names, ",")
	if shared != "" && !terminalproto.ValidVarNames(joinVarNames(shared, projectNames)) {
		return "", fmt.Errorf("%w Check the shared names. A microVM can take at most %d different variables.", errVMVars, terminalproto.MaxProjectVars)
	}
	return shared, nil
}

func joinVarNames(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "," + b
}

func withVMDefaults(config, host, shared string, values map[string]string, keys []vmegress.Key, kept map[string]string, o vmhost.StartOptions) (map[string]string, []vmegress.Key, error) {
	if shared == "" {
		return withProjectVars(config, values, keys, kept, o)
	}
	defaults := o
	defaults.Project, defaults.VarNames = terminalproto.SharedVMVarsPrefix+host, shared
	values, keys, err := withProjectVars(config, values, keys, kept, defaults)
	if err != nil {
		return nil, nil, err
	}
	values, keys, err = withProjectVars(config, values, keys, kept, o)
	if err != nil {
		return nil, nil, err
	}
	values[vmhost.ProjectVarsName] = joinVarNames(shared, o.VarNames)
	return values, keys, nil
}

// errVMVars is a VM that could not be given its project's variables. What wraps it says why, and holds no value.
var errVMVars = errors.New("reet could not give this microVM its project's variables.")

// withProjectVars adds the project's variables that o lists to values, the sign-ins that a guest is handed, each in place of
// a sign-in of its name, and which names they are. Unfenced they are real values. Fenced, one with sites is a stand-in,
// and a key among keys, the proxy's, without its value: the proxy reads that at each request (vmVarNow).
func withProjectVars(config string, values map[string]string, keys []vmegress.Key, kept map[string]string, o vmhost.StartOptions) (map[string]string, []vmegress.Key, error) {
	if o.VarNames == "" {
		return values, keys, nil
	}
	vars, err := terminalhost.ListedVars(projectvars.Beside(config), o.Project, o.VarNames)
	if err != nil {
		if refused := (terminalhost.ProjectVarsError{}); errors.As(err, &refused) {
			err = refused.Err // without the project's id, which means nothing to a person
		}
		return nil, nil, fmt.Errorf("%w %w", errVMVars, err)
	}
	if values == nil {
		values = map[string]string{}
	}
	room := vmhost.MaxSignIns
	for name := range values {
		if !strings.HasPrefix(name, "REET_") { // reet's own take none, as vmhost counts
			room--
		}
	}
	for _, v := range vars {
		if _, shared := values[v.Name]; !shared {
			if room--; room < 0 {
				return nil, nil, fmt.Errorf("%w It can be handed %d at most, with this machine's sign-ins, and %s is one too many.", errVMVars, vmhost.MaxSignIns, v.Name)
			}
		}
		values[v.Name] = v.Value
		if o.Fence == nil {
			continue
		}
		// The machine's own key of this name goes: the guest is not handed its stand-in.
		keys = slices.DeleteFunc(keys, func(k vmegress.Key) bool { return k.Name == v.Name })
		if err := projectvars.CheckUse(v); err != nil { // StandIn refuses the rest that Check would
			return nil, nil, fmt.Errorf("%w %w", errVMVars, err)
		}
		if v.Real {
			continue
		}
		k := vmegress.Key{Name: v.Name, Project: o.Project, ID: v.ID}
		if k.Routes, err = parseRoutes(v.Name, v.Routes); err == nil {
			k.Fake, err = projectvars.StandIn(v, kept[k.KeptAs()])
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%w %w", errVMVars, err)
		}
		keys, values[v.Name] = append(keys, k), k.Fake
	}
	values[vmhost.ProjectVarsName] = o.VarNames
	return values, keys, nil
}

// withGitIdentity adds who this machine's git commits as to what a guest is handed.
func withGitIdentity(values map[string]string) map[string]string {
	name, email := vmGitIdentity()
	for key, value := range map[string]string{vmGitName: name, vmGitEmail: email} {
		if vmhost.ValidSignIn(key, value) != nil {
			continue
		}
		if values == nil {
			values = map[string]string{}
		}
		values[key] = value
	}
	return values
}

// vmFreshGHLogin reads this machine's gh sign-in again when GH_TOKEN is it, and keeps a new one, so a VM is handed
// the sign-in gh has now rather than the one it had when it was handed. Signed out, the one kept is handed still.
func vmFreshGHLogin(config string, c *agentConfig) error {
	if c.VMs == nil || !c.VMs.GHLogin {
		return nil
	}
	token := vmGHToken()
	if token == "" || token == c.VMs.SignIns["GH_TOKEN"] || vmhost.ValidSignIn("GH_TOKEN", token) != nil {
		return nil
	}
	return editAgentConfig(config, func(s *agentConfig) error {
		if s.VMs == nil {
			return nil
		}
		if s.VMs.GHLogin && s.VMs.SignIns["GH_TOKEN"] != "" {
			s.VMs.SignIns["GH_TOKEN"] = token
		}
		vms := *s.VMs
		c.VMs = &vms
		return nil
	})
}

// vmSpliced is the controller's host:port from the enrolment, which a fenced VM's proxy splices unread. It never
// comes from the guest.
func vmSpliced(server string) (string, error) {
	u, err := url.Parse(server)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("This machine's controller address cannot be read, so a fenced VM cannot reach it.")
	}
	// Spliced unread, the controller's traffic is only as private as its own TLS.
	if u.Scheme != "https" {
		return "", errors.New("A fenced VM needs its controller on https.")
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

// vmRelays are the host:port of each relay the machine's private connection uses, asked of the controller with the
// machine's own enrolment, never of the guest. The address they come in holds a key, so no error says anything of it.
func vmRelays(ctx context.Context, c agentConfig, version string) ([]string, error) {
	address, err := agenthealth.PrivateAddress(ctx, agenthealth.AgentConfig{
		ServerURL: c.Server, Token: c.Token, AgentID: c.ID, Secret: c.Secret, Version: version, HTTPClient: httpClient})
	var info tailcat.ConnInfo
	if err == nil {
		info, err = tailcat.ParseAddr(tailcat.Addr(address))
	}
	var relays []string
	for _, r := range info.Region {
		for _, n := range r.Nodes {
			if n.HostName == "" {
				continue
			}
			port := n.DERPPort
			if port == 0 {
				port = 443
			}
			relays = append(relays, net.JoinHostPort(n.HostName, strconv.Itoa(port)))
		}
	}
	if err != nil || len(relays) == 0 {
		return nil, errors.New("reet could not ask the controller where this VM's private connection goes, so it did not start fenced.")
	}
	return relays, nil
}

// vmNotFenceable is why a kept VM from an old template is not started fenced, with the one-off way to push its work.
func vmNotFenceable(name string) string {
	return fmt.Sprintf("%s was made from a template from before VMs could be fenced, so it cannot start fenced. To push its work, start it once unfenced: reet agent vm start %s --unfenced-once", name, name)
}

// vmFenceOn fences the machine's VMs. A key with no route stops it, and the names are printed.
func vmFenceOn(config string, out io.Writer) error {
	return editAgentConfig(config, func(c *agentConfig) error {
		if c.VMs == nil {
			c.VMs = &vmSettings{}
		}
		s := c.VMs
		names := s.unrouted()
		for _, n := range names {
			fmt.Fprintf(out, "%s has no route. Give it one with reet agent vm signin set %s --to HOST, or --plain.\n", n, n)
		}
		if len(names) > 0 {
			return errors.New("VMs stay unfenced until every sign-in has a route.")
		}
		held, values := s.signIns()
		for _, n := range held {
			if s.isPlain(n) {
				continue
			}
			if err := vmegress.CanFake(values[n]); err != nil {
				return fmt.Errorf("VMs stay unfenced: %s cannot be swapped for a stand-in: %v. reet agent vm signin set %s sets it again, and with --plain hands it as it is.", n, err, n)
			}
		}
		if len(s.Allow) == 0 {
			s.Allow = slices.Clone(vmegress.BaseList)
		}
		if len(s.CAs) == 0 {
			ca, err := vmegress.NewCA(time.Now())
			if err != nil {
				return err
			}
			s.CAs = []vmegress.CA{ca}
		}
		s.Fence = true
		return nil
	})
}

// vmFenceOff keeps the allowed hosts, routes and authorities, for when the fence is turned on again.
func vmFenceOff(config string) error {
	return editAgentConfig(config, func(c *agentConfig) error {
		if c.VMs == nil {
			c.VMs = &vmSettings{}
		}
		c.VMs.Fence = false
		return nil
	})
}

// vmAllow adds or removes one host, or sets the project cap.
func vmAllow(config, verb, host string, projectCap int, capGiven bool) error {
	if capGiven && projectCap < 0 {
		return errors.New("--project-cap needs a number of zero or more. Zero means the default, 20.")
	}
	return editAgentConfig(config, func(c *agentConfig) error {
		if c.VMs == nil {
			c.VMs = &vmSettings{}
		}
		s := c.VMs
		if capGiven {
			s.ProjectCap = projectCap
			return nil
		}
		h, err := vmegress.ParseHost(host, false)
		if err != nil {
			return err
		}
		if verb == "remove" {
			if !slices.Contains(s.Allow, h) {
				return fmt.Errorf("%s is not on the allowed list.", h)
			}
			s.Allow = slices.DeleteFunc(s.Allow, func(a string) bool { return a == h })
		} else if !slices.Contains(s.Allow, h) {
			s.Allow = append(s.Allow, h)
		}
		return nil
	})
}

// vmFenceStatus prints whether VMs are fenced, and the newest authority's fingerprint and expiry.
func vmFenceStatus(out io.Writer, s *vmSettings) {
	if s == nil || !s.Fence {
		fmt.Fprintln(out, "VMs unfenced. Fence them with reet agent vm fence on.")
		return
	}
	if slices.Contains(s.Allow, "*") {
		fmt.Fprintln(out, "VMs fenced, all hosts allowed.")
	} else {
		fmt.Fprintln(out, "VMs fenced.")
	}
	ca, ok := s.newestCA()
	b, _ := pem.Decode(ca.CertPEM)
	if !ok || b == nil {
		return
	}
	sum := sha256.Sum256(b.Bytes)
	hex := make([]string, len(sum))
	for i, x := range sum {
		hex[i] = fmt.Sprintf("%02X", x)
	}
	fmt.Fprintf(out, "Authority SHA-256: %s, expires %s\n", strings.Join(hex, ":"), ca.Expires().Format("2006-01-02"))
	if len(s.Relays) > 0 {
		fmt.Fprintf(out, "Relays from the controller, spliced unread: %s\n", strings.Join(s.Relays, ", "))
	}
}
