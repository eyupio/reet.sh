package scan

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"github.com/eyupio/reet.sh/internal/agentaccounts"
	"github.com/eyupio/reet.sh/internal/clientconfig"
	"github.com/eyupio/reet.sh/internal/cliui"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

const agentVMUsage = "reet agent vm setup|status|on|off|only on|only off|limits|prepare|signin set NAME [--to ROUTE]... [--plain]|signin remove NAME|signin claude|fence on|fence off|allow add HOST|allow remove HOST|allow list|allow --project-cap N|start NAME [--unfenced-once]|stop NAME|destroy NAME --confirm [--config PATH]; limits [--vms N] [--cpus N] [--memory-mib N] [--disk-gib N]; prepare [--agent NAME]... [--setup FILE] [--image FILE]; setup [--offer]"

// vmStopGrace is how long a guest gets to shut itself down before its VM is
// ended as a power cut would end it.
const vmStopGrace = 60 * time.Second

// vmBringGrace is how long a copied VM's guest gets to give its work back (what runs in it stops within 20 s, and then reet-work.service within 110 s).
const vmBringGrace = 150 * time.Second

// vmSettings is what this machine's owner decided about VMs here. Only a
// command on the machine changes it. A limit of zero means the default.
type vmSettings struct {
	On        bool `json:"on"`
	MaxVMs    int  `json:"maxVMs,omitempty"`
	CPUs      int  `json:"cpus,omitempty"`
	MemoryMiB int  `json:"memoryMiB,omitempty"`
	DiskGiB   int  `json:"diskGiB,omitempty"`
	// SignIns are the named values each VM is handed when it starts. They
	// are shown nowhere: only their names are.
	SignIns map[string]string `json:"signIns,omitempty"`
	// GHLogin is that GH_TOKEN is this machine's gh sign-in, read again at each start so a VM never gets a stale one.
	GHLogin bool `json:"ghLogin,omitempty"`
	// Only makes the machine refuse to start an agent on itself: agents run
	// in its VMs and nowhere else. Shells and desks are not agents.
	Only bool `json:"only,omitempty"`
	// TemplateAgent is the agent reet put in the template when it last made
	// one: "claude", or "none". Empty for a template made before reet kept this.
	TemplateAgent string `json:"templateAgent,omitempty"`
	// TemplateAgents are every agent reet put in the template when it last made one, empty for none. Nil for a
	// template made before reet kept them, where TemplateAgent says.
	TemplateAgents []string `json:"templateAgents,omitempty"`
	// Fence puts each VM behind the machine's proxy: no network device of its own, fake keys, and
	// only the hosts in Allow.
	Fence      bool                `json:"fence,omitempty"`
	Allow      []string            `json:"allow,omitempty"`
	ProjectCap int                 `json:"projectCap,omitempty"` // 0 means 20
	Routes     map[string][]string `json:"routes,omitempty"`
	Plain      map[string]bool     `json:"plain,omitempty"`
	CAs        []vmegress.CA       `json:"cas,omitempty"`
	// TemplateFenceable is whether the template can run fenced.
	TemplateFenceable bool `json:"templateFenceable,omitempty"`
	// TemplateCopies is whether the template has reet-work.service, so a folder can be copied into a VM.
	TemplateCopies bool `json:"templateCopies,omitempty"`
	// TemplateVars is the template whose reet knows a project's variables (vmhost.StartOptions.VarsTemplate). It names the
	// file, as another put there by hand may hold an older reet. An older reet that makes the template again drops it.
	TemplateVars string `json:"templateVars,omitempty"`
	// TemplateSetup is whether the template was made with a --setup script. reet keeps no copy of the script.
	TemplateSetup bool `json:"templateSetup,omitempty"`
	// TemplateImage is whether the template was made from an --image of the owner's own, which reet does not keep. Nil
	// for a template made before reet kept this.
	TemplateImage *bool `json:"templateImage,omitempty"`
	// TemplateReet is the version of the reet put in the template, as reet version says it without "reet ".
	TemplateReet string `json:"templateReet,omitempty"`
	// Relays are the controller's relays spliced at the last fenced start, for status to show.
	Relays []string `json:"relays,omitempty"`
}

func (s *vmSettings) signIns() (names []string, values map[string]string) {
	if s == nil {
		return nil, nil
	}
	for name := range s.SignIns {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, s.SignIns
}

func (s *vmSettings) limits() vmhost.Limits {
	if s == nil {
		return vmhost.Limits{}.WithDefaults()
	}
	return vmhost.Limits{MaxVMs: s.MaxVMs, CPUs: s.CPUs, MemoryMiB: s.MemoryMiB, DiskGiB: s.DiskGiB}.WithDefaults()
}

// vmHostFor is the machine's own VMs; tests replace it.
var vmHostFor = func(c agentConfig) (*vmhost.Host, error) {
	home := c.Home
	if home == "" {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			return nil, err
		}
	}
	return vmhost.New(home, c.VMs.limits()), nil
}

// vmCheck is why this machine cannot host a VM yet, nothing when it can;
// tests replace it. Making the template is the one thing that needs none.
var vmCheck = func(h *vmhost.Host, c agentConfig, needTemplate bool) []string {
	e := vmhost.LocalEnv(h.Template(), c.Server)
	if !needTemplate {
		e.Stat = func(string) (os.FileInfo, error) { return nil, nil }
	}
	missing := vmhost.CheckWithin(e, 20*time.Second)
	if c.Token != "" {
		missing = append([]string{vmPersonalToken}, missing...)
	}
	return missing
}

// vmPersonalToken is why a machine enrolled with a personal token cannot host VMs: a VM is enrolled
// by the machine's own id and secret, which that machine does not have.
const vmPersonalToken = "This machine is enrolled with a personal token, and a VM needs the machine's own credential. reet agent vm setup enrols it again."

// vmCheckEvery is how long the report below keeps one check's answer.
var vmCheckEvery = time.Minute

// vmKeptFor is how old a check saved in check.json may be and still be shown at once after a restart.
var vmKeptFor = 24 * time.Hour

// vmKeptCheck is check.json: the last answer, and the template it was asked of.
type vmKeptCheck struct {
	Missing      []string
	TemplateSize int64
	TemplateAt   int64 // the template's ModTime, Unix seconds
	CheckedAt    int64 // Unix ms
}

func vmCheckFile(h *vmhost.Host) string { return filepath.Join(h.Dir, "check.json") }

// vmTemplateStamp is the template's size and ModTime in Unix seconds; zero for both when there is none.
func vmTemplateStamp(h *vmhost.Host) (size, at int64) {
	if info, err := os.Stat(h.Template()); err == nil {
		return info.Size(), info.ModTime().Unix()
	}
	return 0, 0
}

// vmKeepCheck saves an answer beside the template; a failure only loses the head start. Tests replace it.
var vmKeepCheck = func(h *vmhost.Host, k vmKeptCheck) {
	b, err := json.Marshal(k)
	if err != nil || os.MkdirAll(h.Dir, 0o700) != nil {
		return
	}
	p := vmCheckFile(h)
	if os.WriteFile(p+".new", b, 0o600) == nil && os.Rename(p+".new", p) != nil {
		os.Remove(p + ".new")
	}
}

// vmChecking is the one reason in a report whose check has not answered yet.
const vmChecking = "It is still checking whether it can run VMs."

// vmHostReport is what this machine tells its controller about hosting VMs:
// what reet agent vm status says, with the names of its sign-ins and never a
// value. Nothing while VMs are off, which is how a controller knows they are.
// Settings are read at each call. The check resolves the controller's name,
// which can take seconds, and the caller also reads the machine's lock: so
// the check runs apart, one at a time, and until it has answered the report
// says only that it is checking. An answer is kept for vmCheckEvery, and
// forgotten when VMs are turned off or the template changes.
func vmHostReport(config string) func() *terminalproto.VMHost {
	var (
		mu       sync.Mutex
		missing  []string
		checked  time.Time
		template int64 // the template's time when the kept answer was asked for
		checking bool
		loaded   bool
		kept     = true // check.json may be there: one from an earlier run, or one written since VMs were last off
		turn     int    // which spell of VMs being on a check belongs to; one from before off is dropped
	)
	forget := func(c agentConfig) {
		mu.Lock()
		defer mu.Unlock()
		checked, turn = time.Time{}, turn+1
		if !kept {
			return
		}
		if h, err := vmHostFor(c); err == nil {
			os.Remove(vmCheckFile(h))
			kept = false
		}
	}
	return func() *terminalproto.VMHost {
		c, err := loadAgentConfig(config)
		if err != nil {
			return nil // settings that cannot be read say nothing about VMs, so the kept check stays
		}
		if c.VMs == nil || !c.VMs.On {
			forget(c)
			return nil
		}
		h, err := vmHostFor(c)
		if err != nil {
			forget(c)
			return nil
		}
		size, made := vmTemplateStamp(h)
		mu.Lock()
		if !loaded {
			loaded = true
			var k vmKeptCheck
			b, err := os.ReadFile(vmCheckFile(h))
			if err == nil && json.Unmarshal(b, &k) == nil && k.TemplateSize == size && k.TemplateAt == made &&
				k.CheckedAt > 0 && time.Since(time.UnixMilli(k.CheckedAt)) < vmKeptFor {
				missing, checked, template = k.Missing, time.UnixMilli(k.CheckedAt), made
			}
		}
		if made != template {
			checked = time.Time{}
		}
		if !checking && time.Since(checked) > vmCheckEvery {
			checking = true
			check, asked := vmCheck, turn
			go func() {
				h.List() // which stops a fenced VM's QEMU whose proxy has gone, and the other way round
				found := check(h, c, true)
				mu.Lock()
				defer mu.Unlock()
				checking = false
				if asked != turn {
					return
				}
				missing, checked, template, kept = found, time.Now(), made, true
				vmKeepCheck(h, vmKeptCheck{Missing: found, TemplateSize: size, TemplateAt: made, CheckedAt: checked.UnixMilli()})
			}()
		}
		known, found := !checked.IsZero(), missing
		mu.Unlock()
		if !known {
			found = []string{vmChecking}
		}
		limits := c.VMs.limits()
		names := vmHandedNames(config, c.VMs)
		// A machine that can host VMs keeps its reet, and the agents it has, in its template by itself.
		lacks := vmMissingAgents(c.VMs, vmMachineAgents())
		// Not while it is locked, when prepare refuses: the wait after a failure would outlast the lock.
		if known && len(found) == 0 && !c.Locked {
			vmKeepTemplate(config, h.Dir, c.VMs, lacks)
		}
		rebuilding, failed := vmRebuilder.state()
		var running *int
		if n, err := h.Running(""); err == nil {
			running = &n
		}
		return &terminalproto.VMHost{
			Missing: found[:min(len(found), terminalproto.MaxVMHostMissing)], TemplateAt: made,
			MaxVMs: limits.MaxVMs, CPUs: limits.CPUs, MemoryMiB: limits.MemoryMiB, DiskGiB: limits.DiskGiB, Running: running,
			SignIns: names, Only: c.VMs.Only, Copy: c.VMs.TemplateCopies,
			Agents: vmTemplateAgents(c.VMs), Lacks: lacks, Rebuilding: rebuilding, RebuildFailed: failed,
		}
	}
}

// vmPrepare and vmFetchImage make the template; tests replace them.
var (
	vmPrepare    = func(ctx context.Context, h *vmhost.Host, o vmhost.PrepareOptions) error { return h.Prepare(ctx, o) }
	vmFetchImage = vmhost.FetchImage
)

// vmServe answers a started VM over its channel, and vmSecretIn is where a
// value is typed or piped; tests replace both.
var (
	vmServe = func(ctx context.Context, h *vmhost.Host, name string, values map[string]string, enrol func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		return h.Serve(ctx, name, values, enrol)
	}
	vmSecretIn io.Reader = os.Stdin
	// vmLand brings a copied VM's work back beside its folder.
	vmLand = vmhost.Land
	// vmSignInWait is how long a start waits for the guest to take them.
	vmSignInWait = 2 * time.Minute
)

// vmRefuseLocked is the machine's lock as a start reads it when it has its
// turn: a lock taken while it waited still refuses it.
func vmRefuseLocked(config string) func() error {
	return func() error {
		if lockedNow(config)() {
			return errors.New("This machine is locked. Run reet agent unlock first.")
		}
		return nil
	}
}

// vmEnrolment asks the controller for a VM's enrolment under this machine,
// when the guest asks to enrol. as is told the name it is enrolled under.
// A refusal is the controller's own sentence, and never holds the code.
func vmEnrolment(ctx context.Context, c agentConfig, name, version string, as *atomic.Pointer[string]) func() (vmhost.Enrolment, error) {
	return func() (vmhost.Enrolment, error) {
		var answer struct{ Code, Host string }
		if err := agentRequestContext(ctx, c, "/api/v2/sync/vm-enrolments", map[string]string{"name": name}, &answer, version); err != nil {
			var refused controllerError
			switch {
			case errors.As(err, &refused) && refused.Message != "":
				return vmhost.Enrolment{}, errors.New(refused.Message)
			case errors.As(err, &refused):
				return vmhost.Enrolment{}, fmt.Errorf("the controller answered %d.", refused.Status)
			}
			return vmhost.Enrolment{}, errors.New("the controller could not be reached.")
		}
		as.Store(&answer.Host)
		return vmhost.Enrolment{Server: c.Server, Code: answer.Code, AllowApply: c.AllowApply, YoloOff: c.YoloOff}, nil
	}
}

// vmMaking is the mark of a VM a controller's request is still making: a
// file beside its directory, under a name no VM can have.
func vmMaking(h *vmhost.Host, name string) string { return filepath.Join(h.Dir, name+".making") }

// vmBringing marks a VM whose work is being brought back.
func vmBringing(h *vmhost.Host, name string) string { return filepath.Join(h.Dir, name+".bringing") }

// vmSweepUnfinished destroys the VMs a request was still making when the
// agent last stopped. Restarted, updated or killed mid-make, it answered
// nobody, QEMU outlived it, and nobody else would remove them. It runs when
// the agent starts, before any request can be making one.
func vmSweepUnfinished(c agentConfig) {
	h, err := vmHostFor(c)
	if err != nil {
		return
	}
	// No bring is under way while the agent starts: a mark is one a stopped agent left.
	bringing, _ := filepath.Glob(filepath.Join(h.Dir, "*.bringing"))
	for _, mark := range bringing {
		os.Remove(mark)
	}
	marks, _ := filepath.Glob(filepath.Join(h.Dir, "*.making"))
	for _, mark := range marks {
		name := strings.TrimSuffix(filepath.Base(mark), ".making")
		if vmhost.ValidName(name) != nil {
			continue
		}
		_, missing := os.Lstat(filepath.Join(h.Dir, name))
		if errors.Is(missing, os.ErrNotExist) || h.Destroy(name) == nil {
			os.Remove(mark)
		}
	}
}

// vmPlain is the machine's own words made fit to send to its controller:
// one line, bounded.
func vmPlain(format string, a ...any) string {
	detail := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(fmt.Sprintf(format, a...), ""))
	if r := []rune(detail); len(r) > terminalproto.MaxVMMakeDetail {
		detail = string(r[:terminalproto.MaxVMMakeDetail])
	}
	return detail
}

// vmEnd ends a VM for the machine's controller: shut down with its disk
// kept, or destroyed. It does not need VMs to be on, which only stops new
// ones. A VM the machine does not have is done already.
func vmEnd(config string) func(context.Context, terminalproto.VMEnd) terminalproto.VMEndResult {
	failed := func(format string, a ...any) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain(format, a...)}
	}
	return func(ctx context.Context, req terminalproto.VMEnd) terminalproto.VMEndResult {
		name, keep := req.Name, req.Keep
		c, err := loadAgentConfig(config)
		if err != nil {
			return terminalproto.VMEndResult{Reason: terminalproto.VMMakeDenied}
		}
		h, err := vmHostFor(c)
		if err != nil {
			return failed("%v", err)
		}
		if req.Bring != nil {
			return vmBring(ctx, config, c, h, name, req.Bring.Dir)
		}
		if !keep {
			// A lock keeps what is on the machine. The gate refuses this too;
			// a lock taken since is read here, and again once the destroy has
			// waited its turn behind a start.
			if c.Locked {
				return failed("This machine is locked. Run reet agent unlock first.")
			}
			if _, err := os.Lstat(filepath.Join(h.Dir, name)); !errors.Is(err, os.ErrNotExist) {
				if err := h.DestroyUnless(name, vmRefuseLocked(config)); err != nil {
					return failed("%v", err)
				}
			}
			os.Remove(vmMaking(h, name))
			return terminalproto.VMEndResult{}
		}
		vms, err := h.List()
		if err != nil {
			return failed("%v", err)
		}
		for _, vm := range vms {
			if vm.Name != name {
				continue
			}
			if err := h.Stop(name, vmStopGrace); err != nil {
				return failed("%v", err)
			}
			// What its disk takes now that nothing writes to it, for the
			// person who is to decide about it.
			kept, _ := h.List()
			for _, vm := range kept {
				if vm.Name == name {
					return terminalproto.VMEndResult{DiskBytes: vm.DiskBytes}
				}
			}
		}
		return terminalproto.VMEndResult{}
	}
}

// vmBring ends a copied VM by bringing its work back: the guest gets vmBringGrace to give its work, which is landed
// beside dir, and only then is the VM destroyed. A VM whose work does not land is kept, shut down with its disk, so
// it can be started again; its in.tar stays beside out.raw, which Land reads.
func vmBring(ctx context.Context, config string, c agentConfig, h *vmhost.Host, name, dir string) terminalproto.VMEndResult {
	failed := func(format string, a ...any) terminalproto.VMEndResult {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain(format, a...)}
	}
	// The kept sentence always ends the detail: what comes before it is cut to make room. One that already says the VM
	// can be started again on Machines, as Land's can, is not told so twice.
	keptAfter := func(format string, a ...any) terminalproto.VMEndResult {
		said, kept := vmPlain(format, a...), " The VM is kept: start it again on Machines."
		if strings.Contains(said, "again on Machines") {
			kept = " The VM is kept."
		}
		cut := []rune(said)
		cut = cut[:min(len(cut), terminalproto.MaxVMMakeDetail-len(kept))]
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: string(cut) + kept}
	}
	// A lock keeps what is on the machine, as it refuses a destroy.
	if c.Locked {
		return failed("This machine is locked. Run reet agent unlock first.")
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, name)); errors.Is(err, os.ErrNotExist) {
		return failed("This machine has no VM called %s, so no work came back from it.", name)
	}
	// The folder first: a bring that cannot land leaves the VM as it was.
	folder, err := terminalhost.ResolveDir(c.Home, dir)
	if home, _ := filepath.EvalSymlinks(c.Home); err == nil && folder == home {
		err = errors.New("home") // a patch beside home would land outside it
	}
	if err != nil {
		return keptAfter("%s is not a project folder in this machine's home, so the work of reet microVM %s was not brought back.", dir, name)
	}
	// Marked while it is under way, so the machine's own command does not start the VM again meanwhile.
	mark := vmBringing(h, name)
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		return keptAfter("%v", err)
	}
	defer os.Remove(mark)
	if err := h.Stop(name, vmBringGrace); err != nil {
		return keptAfter("%v", err)
	}
	landed, err := vmLand(ctx, filepath.Join(h.Dir, name, "out.raw"), folder, name)
	if err != nil {
		return keptAfter("%v", err)
	}
	if err := h.DestroyUnless(name, vmRefuseLocked(config)); err != nil {
		if at := landed.Branch + landed.Patch; at != "" {
			return failed("The work of reet microVM %s came back as %s, and the VM could not be removed: %v", name, at, err)
		}
		return failed("reet microVM %s had no work to bring back, and the VM could not be removed: %v", name, err)
	}
	os.Remove(vmMaking(h, name))
	return terminalproto.VMEndResult{Work: &terminalproto.VMWork{Branch: landed.Branch, Patch: landed.Patch, Files: landed.Files, Names: landed.Names}}
}

// vmAgain boots a VM this machine kept, because the controller asked, and
// hands it its sign-ins again: they were in its memory only. It makes no VM
// and removes none. One that does not take its sign-ins is shut down again,
// so that it is still what its controller calls it: kept.
func vmAgain(ctx context.Context, config, version string, c agentConfig, h *vmhost.Host, req terminalproto.VMMake) terminalproto.VMMakeResult {
	failed := func(format string, a ...any) terminalproto.VMMakeResult {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain(format, a...)}
	}
	name := req.Name
	// A kept disk starts on the base it was made from, so no template is needed.
	if missing := vmCheck(h, c, false); len(missing) > 0 {
		return failed("This machine cannot host VMs now. %s", strings.Join(missing, " "))
	}
	vms, err := h.List()
	if err != nil {
		return failed("%v", err)
	}
	kept := false
	for _, vm := range vms {
		if vm.Name != name {
			continue
		}
		if vm.Running {
			// It keeps what it was handed until it stops. One that was handed none of this project's would say nothing.
			if missing := vmVarNotGiven(h, req); missing != "" {
				return failed("%s is already running and has not been given this project's variable %s. If it is still starting, try again in a minute. If not, stop it and then start it on Machines in reet, which offers that after about five minutes.", name, missing)
			}
			return terminalproto.VMMakeResult{}
		}
		kept = true
	}
	if !kept {
		return failed("This machine has no VM called %s.", name)
	}
	h.Refuse = vmRefuseLocked(config)
	values, err := vmStart(ctx, config, version, c, h, name, false, vmhost.StartOptions{Project: req.Project, VarNames: req.VarNames})
	if errors.Is(err, vmhost.ErrNotFenceable) {
		return failed("%s", vmNotFenceable(name))
	}
	if err != nil {
		return failed("%v", err)
	}
	limited, cancel := context.WithTimeout(ctx, vmSignInWait)
	defer cancel()
	// An enrolled VM asks for no enrolment, and spends no code.
	var as atomic.Pointer[string]
	if _, err := vmServe(limited, h, name, values, vmEnrolment(limited, c, name, version, &as)); err != nil {
		if err := h.Stop(name, vmStopGrace); err != nil {
			return failed("%s started and did not take its sign-ins. It could not be shut down again: %v", name, err)
		}
		return failed("%s started and did not take its sign-ins, so it was shut down again.", name)
	}
	return terminalproto.VMMakeResult{Booted: true}
}

// vmVarNotGiven is the first variable req asks for that its VM, which runs, is not on record as having taken, or "".
func vmVarNotGiven(h *vmhost.Host, req terminalproto.VMMake) string {
	if req.VarNames == "" {
		return ""
	}
	project, names, handed, err := h.VarsOf(req.Name)
	given := strings.Split(names, ",")
	for _, name := range strings.Split(req.VarNames, ",") {
		if err != nil || !handed || project != req.Project || !slices.Contains(given, name) {
			return name
		}
	}
	return ""
}

// vmMake is a VM made because the controller asked: what reet agent vm start
// does for a new VM, answered only when the VM runs, is enrolled under this
// machine and holds its sign-ins. A VM that got less than that is destroyed:
// its controller cannot use it and nobody else would remove it. Settings and
// the lock are read at each call. It never touches a VM the machine already
// has, unless asked to start that one again (vmAgain). ctx is the request's:
// when the controller stops listening, it ends.
func vmMake(config, version string) func(context.Context, terminalproto.VMMake) terminalproto.VMMakeResult {
	failed := func(format string, a ...any) terminalproto.VMMakeResult {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain(format, a...)}
	}
	return func(ctx context.Context, req terminalproto.VMMake) terminalproto.VMMakeResult {
		name, again := req.Name, req.Again
		c, err := loadAgentConfig(config)
		if err != nil || c.VMs == nil || !c.VMs.On {
			return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeDenied}
		}
		h, err := vmHostFor(c)
		if err != nil {
			return failed("%v", err)
		}
		if again {
			return vmAgain(ctx, config, version, c, h, req)
		}
		if missing := vmCheck(h, c, true); len(missing) > 0 {
			return failed("This machine cannot host VMs yet. %s", strings.Join(missing, " "))
		}
		var copied vmhost.StartOptions
		if req.Copy != nil {
			if req.Copy.Dir == "" {
				return failed("No folder was named to copy into a reet microVM.")
			}
			dir, err := terminalhost.ResolveDir(c.Home, req.Copy.Dir)
			if home, _ := filepath.EvalSymlinks(c.Home); err == nil && dir == home {
				return failed("This machine's home folder cannot be copied into a reet microVM.")
			}
			if err != nil {
				return failed("%s is not a folder in this machine's home, so it cannot be copied into a reet microVM.", req.Copy.Dir)
			}
			copied = vmhost.StartOptions{CopyFrom: dir, CopyName: terminalproto.VMWorkName(req.Copy.Dir), Ctx: ctx}
		}
		// Asked when the start has its turn, with the machine's VMs held to
		// it: only a name with nothing under it is started, so nothing the
		// owner made or kept, listed or not, is booted or removed here.
		mark, marked, locked := vmMaking(h, name), false, vmRefuseLocked(config)
		h.Refuse = func() error {
			if err := locked(); err != nil {
				return err
			}
			if _, err := os.Lstat(filepath.Join(h.Dir, name)); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("This machine already has a VM called %s.", name)
			}
			// Marked until it is answered for: an agent that is restarted or
			// killed before then tells nobody, and removes it when it next
			// starts. Written only here, where the name has nothing under it,
			// so a mark is never on a VM this request did not make.
			if err := os.WriteFile(mark, nil, 0o600); err != nil {
				return err
			}
			marked = true
			return nil
		}
		copied.Project, copied.VarNames = req.Project, req.VarNames
		values, err := vmStart(ctx, config, version, c, h, name, false, copied)
		if err != nil {
			if marked {
				os.Remove(mark)
			}
			if large := (vmhost.ErrTooLarge{}); errors.As(err, &large) {
				return failed("%s", vmTooLarge(*req.Copy, large.Bytes))
			}
			if room := (vmhost.ErrNoRoom{}); errors.As(err, &room) {
				return failed("%s needs %s GB free on this machine to be copied into a reet microVM, and %s GB is free. Free some room, then start again.",
					req.Copy.Name, vmGB(room.Need, true), vmGB(room.Free, false))
			}
			if req.Copy != nil && ctx.Err() != nil {
				return failed("%s", vmTooSlow(*req.Copy))
			}
			return failed("%v", err)
		}
		limited, cancel := context.WithTimeout(ctx, vmSignInWait)
		var as atomic.Pointer[string]
		served, err := vmServe(limited, h, name, values, vmEnrolment(limited, c, name, version, &as))
		cancel()
		var why string
		switch {
		case errors.Is(err, vmhost.ErrNoFolder):
			why = name + " could not unpack the folder it was given."
		case served.Refused != nil:
			why = fmt.Sprintf("%s was not enrolled: %v", name, served.Refused)
		case served.Unfinished:
			why = name + " enrolled and did not finish setting itself up."
		case served.Enrolled && err == nil:
			os.Remove(mark)
			return terminalproto.VMMakeResult{Booted: true}
		case req.Copy != nil && ctx.Err() != nil:
			// The window closed: packing, booting and unpacking the copy took it, whatever the guest got to.
			why = vmTooSlow(*req.Copy)
		case served.Enrolled:
			why = name + " enrolled and did not take its sign-ins."
		case as.Load() != nil:
			why = name + " was handed an enrolment and did not enrol."
		case err == nil:
			why = name + " did not ask to enrol. Its template was made before this reet could enrol VMs."
		default:
			why = name + " did not answer. Was its template made before this reet could enrol VMs?"
		}
		if err := h.Destroy(name); err != nil {
			// The mark stays: the agent tries again when it next starts.
			return failed("%s It could not be removed: %v", why, err)
		}
		os.Remove(mark)
		return failed("%s", why)
	}
}

// vmTooLarge is why a folder over the cap was not copied, offering GitHub only where the project has a remote. The
// size is rounded up, so a folder just over the cap never reads as 2.0 GB.
func vmTooLarge(c terminalproto.VMCopy, bytes int64) string {
	return fmt.Sprintf("%s holds %s GB, and a folder copied into a reet microVM may hold 2 GB at most.", c.Name, vmGB(bytes, true)) + vmTrim(c)
}

// vmTooSlow is why a copy that took the whole window for making a VM was not made.
func vmTooSlow(c terminalproto.VMCopy) string {
	return "Copying " + c.Name + " into a reet microVM took too long." + vmTrim(c)
}

// vmTrim is what makes a copy smaller, offering GitHub only where the project has a remote.
func vmTrim(c terminalproto.VMCopy) string {
	if c.NoRemote {
		return " Add what makes it large to .gitignore."
	}
	return " Start from GitHub instead, or add what makes it large to .gitignore."
}

// vmGB is bytes in GB with one decimal place, rounded up or down.
func vmGB(bytes int64, up bool) string {
	tenths := bytes * 10 / (1 << 30)
	if up {
		tenths = (bytes*10 + 1<<30 - 1) / (1 << 30)
	}
	return fmt.Sprintf("%d.%d", tenths/10, tenths%10)
}

// vmSecret reads a value without showing it: typed at a prompt that does not
// echo, or piped. It is never an argument, which a process list would show.
// fromGH is that the value is this machine's gh sign-in.
func vmSecret(name string, out io.Writer) (value string, fromGH bool, err error) {
	if vmAtTerminal() {
		if name == "GH_TOKEN" {
			if token := vmGHToken(); token != "" {
				// The machine is signed in to GitHub already: its token is offered first, never shown.
				yes, err := vmConfirm(vmSecretIn, out, "This machine's gh is signed in to GitHub. Hand each VM its token? It reaches every repository that sign-in can", "yes")
				if err != nil || yes {
					return token, err == nil, err
				}
			}
		}
		if provider, key := vmOpenCodeKeyFor(name); key != "" {
			yes, err := vmConfirm(vmSecretIn, out, "This machine's OpenCode is signed in to "+provider+". Hand each VM its key?", "yes")
			if err != nil || yes {
				return key, false, err
			}
		}
		value, err := clientconfig.Require("", "Value for "+name, true, vmSecretIn, out)
		// A terminal keeps at most 4095 bytes of a line, and drops the rest without saying so.
		if err == nil && len(value) >= 4095 {
			return "", false, fmt.Errorf("A value this long cannot be typed or pasted at the prompt: a terminal cuts it short. Pipe it in instead, as in: cat FILE | reet agent vm signin set %s", name)
		}
		// A paste often brings a space with it, which no key has at either end.
		return strings.TrimSpace(value), false, err
	}
	b, err := io.ReadAll(io.LimitReader(vmSecretIn, 8192+3)) // one byte past the longest value and its line ending
	if err != nil {
		return "", false, errors.New("could not read the value")
	}
	return strings.TrimSpace(string(b)), false, nil
}

// otherClaudeSignIn is, for each of the two ways Claude Code is signed in, the other one.
var otherClaudeSignIn = map[string]string{"ANTHROPIC_API_KEY": "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN": "ANTHROPIC_API_KEY"}

// misnamedAnthropic says what an Anthropic credential kept under the other one's name is, and the name Claude Code
// reads it from: under the wrong name it is sent the wrong way, and Anthropic refuses it. It never returns the value.
func misnamedAnthropic(name, value string) (what, want string) {
	switch {
	case name == "CLAUDE_CODE_OAUTH_TOKEN" && strings.HasPrefix(value, "sk-ant-api"):
		return "an Anthropic API key", "ANTHROPIC_API_KEY"
	case name == "ANTHROPIC_API_KEY" && strings.HasPrefix(value, "sk-ant-oat"):
		return "a Claude subscription token", "CLAUDE_CODE_OAUTH_TOKEN"
	}
	return "", ""
}

// vmOpenPort opens a guest's end of its channel; tests replace it.
var vmOpenPort = func(path string) (io.ReadWriteCloser, error) { return os.OpenFile(path, os.O_RDWR, 0) }

// vmGuestRun runs this reet as a guest's user with exactly env, and gives
// what it printed; tests replace it. Nothing of the host's passes through a
// shell or an argument that another process could read.
var vmGuestRun = func(ctx context.Context, u *user.User, env []string, args ...string) ([]byte, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return nil, err
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, self, args...)
	cmd.Env, cmd.Dir = env, u.HomeDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	return cmd.CombinedOutput()
}

// vmGuestEnrol is a guest's first boot: it asks its host for an enrolment,
// and with one enrols as the guest's user by the commands a person would run,
// so the VM has an agent of its own with terminal access on, following its
// host's consent to file changes and its YOLO setting. It tells the host how
// that went. It reports whether the channel can still be used.
func vmGuestEnrol(channel io.ReadWriter, u *user.User, fenced bool, wait time.Duration, out io.Writer) bool {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	e, err := vmhost.TakeEnrolment(ctx, channel)
	cancel()
	if err != nil || e == nil {
		// Why is not said: an answer that is no enrolment could hold a code.
		fmt.Fprintln(out, "REET-VM: no enrolment came")
		return err == nil
	}
	// Its services keep the environment they are installed with: the user's own shell and a UTF-8 locale are in it.
	env := []string{"HOME=" + u.HomeDir, "USER=" + u.Username, "LOGNAME=" + u.Username, "SHELL=" + loginShell(u.Username), "LANG=C.UTF-8", "PATH=/usr/local/bin:/usr/bin:/bin",
		"XDG_RUNTIME_DIR=/run/user/" + u.Uid, "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/" + u.Uid + "/bus"}
	if fenced { // it reaches its controller by the bridge alone
		env = append(env, vmhost.FenceEnv...)
	}
	type step struct {
		what string
		env  []string
		args []string
	}
	enrol := []string{"agent", "enroll", "--server", e.Server, "--skip-terminal-setup"}
	if e.AllowApply {
		enrol = append(enrol, "--allow-apply")
	}
	// The code is in the environment of the one command that spends it, never an argument.
	steps := []step{{"enrolling", append(env[:len(env):len(env)], "REET_ENROL_CODE="+e.Code), enrol},
		{"turning terminal access on", env, []string{"agent", "terminal", "enable"}}}
	if e.YoloOff {
		steps = append(steps, step{"turning YOLO off", env, []string{"agent", "terminal", "yolo", "off"}})
	}
	steps = append(steps, step{"installing its services", env, []string{"agent", "service", "install"}})
	enrolled, failed := false, false
	for _, s := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		said, err := vmGuestRun(ctx, u, s.env, s.args...)
		cancel()
		if err != nil {
			// The code is taken out before the answer is cut, or the cut could leave its end.
			text := strings.TrimRight(strings.ReplaceAll(string(said), e.Code, "(the code)"), "\n")
			if len(text) > 2000 {
				text = text[len(text)-2000:]
			}
			state := "not enrolled"
			if enrolled {
				state = "enrolled, and not set up"
			}
			fmt.Fprintf(out, "REET-VM: %s: %s failed\n%s\n", state, s.what, text)
			failed = true
			break
		}
		enrolled = true // the first step is the one that enrols
	}
	if !failed {
		fmt.Fprintln(out, "REET-VM: enrolled")
	}
	// A host that has stopped listening is not waited for: the VM is as enrolled as it is either way.
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return vmhost.SayEnrolled(ctx, channel, enrolled, !failed) == nil
}

// vmPasswd lists a guest's users; tests replace it.
var vmPasswd = "/etc/passwd"

// loginShell is the shell a user logs in with, or sh.
func loginShell(name string) string {
	b, _ := os.ReadFile(vmPasswd)
	for _, entry := range strings.Split(string(b), "\n") {
		if f := strings.Split(entry, ":"); len(f) == 7 && f[0] == name && filepath.IsAbs(f[6]) {
			return f[6]
		}
	}
	return "/bin/sh"
}

// vmWaitFor tries until try succeeds, for at most wait or until ctx ends, and
// says whether it did: a port's device appears a moment into the boot.
func vmWaitFor(ctx context.Context, wait time.Duration, try func() error) bool {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for try() != nil {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
		}
	}
	return true
}

// vmGuestRoot is where a guest's system files are, and vmGuestCommand runs
// one of its commands as root; tests replace both.
var (
	vmGuestRoot    = "/"
	vmGuestCommand = func(name string, args ...string) error {
		if err := exec.Command(name, args...).Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(append([]string{name}, args...), " "), err)
		}
		return nil
	}
)

// vmBadAuthority is why a fenced guest stops when what it was handed as its
// proxy's authority is not one. It never quotes the value.
const vmBadAuthority = "The authority this VM was handed for its proxy is not a certificate."

// fenceGuest points a fenced guest's services and sessions at its bridge, by
// systemd's default environment, keeps it across sudo, which starts root's
// environment afresh, and gives it to apt, which reads none of it. It names
// the guest in /etc/hosts: with no network it has no DNS, and sudo looks its own name up.
func fenceGuest() error {
	conf := "[Manager]\nDefaultEnvironment=" + strings.Join(vmhost.FenceEnv, " ") + "\n"
	for _, p := range vmFenceDropIns {
		if err := writeGuestFile(p, conf, 0o644); err != nil {
			return err
		}
	}
	names := make([]string, len(vmhost.FenceEnv))
	for i, entry := range vmhost.FenceEnv {
		names[i], _, _ = strings.Cut(entry, "=")
	}
	if err := writeGuestFile(vmFenceSudoers, "Defaults env_keep += \""+strings.Join(names, " ")+"\"\n", 0o440); err != nil {
		return err
	}
	apt := "Acquire::http::Proxy \"http://127.0.0.1:3128/\";\nAcquire::https::Proxy \"http://127.0.0.1:3128/\";\n"
	if err := writeGuestFile(vmFenceApt, apt, 0o644); err != nil {
		return err
	}
	name, err := os.Hostname()
	if err != nil {
		return err
	}
	hosts := filepath.Join(vmGuestRoot, "etc", "hosts")
	b, err := os.ReadFile(hosts)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	named := false
	for _, line := range strings.Split(string(b), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if f := strings.Fields(line); len(f) > 1 && slices.Contains(f[1:], name) {
			named = true
		}
	}
	if !named {
		if len(b) > 0 && b[len(b)-1] != '\n' {
			b = append(b, '\n')
		}
		if err := os.WriteFile(hosts, append(b, "127.0.1.1 "+name+"\n"...), 0o644); err != nil {
			return err
		}
	}
	return vmGuestCommand("systemctl", "daemon-reexec")
}

// writeGuestFile writes p under vmGuestRoot whole, by a name with a dot first: sudo reads every file in
// sudoers.d but those, and one cut short would stop sudo altogether.
func writeGuestFile(p, content string, mode os.FileMode) error {
	p = filepath.Join(vmGuestRoot, p)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(p), "."+filepath.Base(p)+".new")
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// vmFenceDropIns, vmFenceSudoers, vmFenceApt and vmFenceCA are what fenceGuest and installAuthority write under vmGuestRoot.
var (
	vmFenceDropIns = []string{"etc/systemd/system.conf.d/reet-fence.conf", "etc/systemd/user.conf.d/reet-fence.conf"}
	vmFenceSudoers = "etc/sudoers.d/reet-fence"
	vmFenceApt     = "etc/apt/apt.conf.d/90reet-fence"
	vmFenceCA      = "usr/local/share/ca-certificates/reet-vm-proxy.crt"
)

// unfenceGuest takes away what an earlier fenced start left, which would send
// every service to a bridge that is not there. /etc/hosts is left: its line does no harm.
func unfenceGuest() error {
	remove := func(paths ...string) (bool, error) {
		removed := false
		for _, p := range paths {
			switch err := os.Remove(filepath.Join(vmGuestRoot, p)); {
			case err == nil:
				removed = true
			case !os.IsNotExist(err):
				return removed, err
			}
		}
		return removed, nil
	}
	if _, err := remove(vmFenceSudoers, vmFenceApt); err != nil {
		return err
	}
	if removed, err := remove(vmFenceDropIns...); err != nil {
		return err
	} else if removed {
		if err := vmGuestCommand("systemctl", "daemon-reexec"); err != nil {
			return err
		}
	}
	if removed, err := remove(vmFenceCA); err != nil || !removed {
		return err
	}
	return vmGuestCommand("update-ca-certificates")
}

// installAuthority adds the proxy's authority, handed as base64 of its PEM, to
// the system's store, which FenceEnv names to every program.
func installAuthority(value string) error {
	b, err := base64.StdEncoding.DecodeString(value)
	if err != nil || !certificates(b) {
		return errors.New(vmBadAuthority)
	}
	crt := filepath.Join(vmGuestRoot, vmFenceCA)
	if err := os.MkdirAll(filepath.Dir(crt), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(crt, b, 0o644); err != nil {
		return err
	}
	if err := os.Chmod(crt, 0o644); err != nil {
		return err
	}
	return vmGuestCommand("update-ca-certificates")
}

// certificates reports whether b is one or more PEM certificates and nothing else.
func certificates(b []byte) bool {
	for n := 0; ; n++ {
		block, rest := pem.Decode(b)
		if block == nil {
			return n > 0 && len(bytes.TrimSpace(b)) == 0
		}
		if _, err := x509.ParseCertificate(block.Bytes); block.Type != "CERTIFICATE" || err != nil {
			return false
		}
		b = rest
	}
}

// runVMTakeSignIns is the guest's half of a start, run as root by a unit the
// template has, not by a person and not on an enrolled machine. A guest with
// no enrolment of its own asks its host for one first and enrols. Then it
// asks the host for its sign-ins over the VM's channel and writes what comes
// under /run, which is memory: for the VM's user alone, and gone when the VM
// stops.
func runVMTakeSignIns(args []string, out io.Writer) error {
	f := flag.NewFlagSet("agent vm take-signins", flag.ContinueOnError)
	f.SetOutput(out)
	port := f.String("port", vmhost.GuestPort, "the guest's end of its channel")
	to := f.String("to", vmhost.SignInsFile, "the file the values are written to")
	owner := f.String("for", "ubuntu", "the user the file is for, and the VM's agent runs as")
	enrolment := f.String("enrolment", "", "that user's enrolment file (default: where reet agent enroll writes it)")
	wait := f.Duration("wait", time.Minute, "how long to ask for each")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return errors.New("usage: reet agent vm take-signins [--port PATH] [--to PATH] [--for USER] [--enrolment PATH] [--wait DURATION]")
	}
	u, err := user.Lookup(*owner)
	if err != nil {
		return fmt.Errorf("there is no user %s in this guest", *owner)
	}
	uid, gid, err := vmGuestIDs(u)
	if err != nil {
		return err
	}
	open := func() (channel io.ReadWriteCloser, err error) {
		if !vmWaitFor(context.Background(), *wait, func() error { channel, err = vmOpenPort(*port); return err }) {
			return nil, fmt.Errorf("this guest has no channel from its host at %s", *port)
		}
		return channel, nil
	}
	channel, err := open()
	if err != nil {
		return err
	}
	defer func() {
		if channel != nil { // a port that could not be opened again
			channel.Close()
		}
	}()
	// Decided once the channel is open, so the kernel has named every port; still before enrolment is asked for.
	// A kept VM may be started fenced at one start and unfenced at the next.
	fenced := vmhost.InFencedGuest()
	if fenced {
		err = fenceGuest()
	} else {
		err = unfenceGuest()
	}
	if err != nil {
		return err
	}
	// The folder is unpacked before this runs. A VM without it is not the one that was asked for.
	if _, given := vmhost.GuestDisk("reet-in"); given {
		if _, err := os.Stat(vmWorkState); err != nil {
			vmhost.SayNoFolder(channel, 10*time.Second)
			return errors.New("this guest could not unpack the folder it was given: journalctl -u reet-work says why")
		}
	}
	if *enrolment == "" {
		*enrolment = filepath.Join(u.HomeDir, ".config", "reet", "agent.json")
	}
	if _, err := os.Lstat(*enrolment); os.IsNotExist(err) {
		if !vmGuestEnrol(channel, u, fenced, *wait, out) {
			// Giving up on an answer closes the channel: the sign-ins are asked for on a new one.
			channel.Close()
			if channel, err = open(); err != nil {
				return err
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), *wait)
	defer cancel()
	values, err := vmhost.TakeSignIns(ctx, channel)
	if errors.Is(err, context.DeadlineExceeded) {
		// A host with none to hand over says nothing at all.
		fmt.Fprintln(out, "REET-VM: no sign-ins came")
		return nil
	}
	if err != nil {
		return err
	}
	if ca, ok := values["REET_EGRESS_CA"]; ok && fenced {
		if err := installAuthority(ca); err != nil {
			return err
		}
	}
	vmGuestIdentity(u, values[vmGitName], values[vmGitEmail])
	if err := vmGuestModels(values); err != nil {
		// A chat on a model its OpenCode does not know is refused, and says so; the rest of the VM is as it should be.
		fmt.Fprintf(out, "REET-VM: OpenCode was not given this machine's models: %v\n", err)
	}
	// These are for this step alone. What is known of a Claude sign-in stays, and which are the project's variables: each
	// session's start reads it.
	maps.DeleteFunc(values, func(name, _ string) bool {
		return strings.HasPrefix(name, "REET_") && !strings.HasPrefix(name, "REET_CLAUDE_") && name != vmhost.ProjectVarsName
	})
	var b bytes.Buffer
	encode := json.NewEncoder(&b)
	encode.SetEscapeHTML(false) // or values full of < and & would make a file too long for its reader, which passes it by
	if err := encode.Encode(values); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*to), 0o755); err != nil {
		return err
	}
	// Written whole under another name, private from its first byte.
	tmp, err := os.CreateTemp(filepath.Dir(*to), ".signins-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // gone already once it has been moved into place
	_, err = tmp.Write(b.Bytes())
	if err == nil {
		err = tmp.Chown(uid, gid)
	}
	if closed := tmp.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(tmp.Name(), *to)
	}
	if err != nil {
		return err
	}
	said, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if err := vmhost.SaySignInsKept(said, channel); err != nil {
		return err
	}
	names := make([]string, 0, len(values))
	for name := range values {
		if !strings.HasPrefix(name, "REET_") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	fmt.Fprintf(out, "REET-VM: sign-ins %s\n", strings.Join(names, " "))
	return nil
}

// vmPackages is what every template has beside reet: what a session runs in
// and what an agent needs to fetch and push work.
var vmPackages = []string{"tmux", "git", "git-lfs", "gh", "curl", "ca-certificates"}

// vmSetupLimit is the largest --setup file: a script, not a payload.
const vmSetupLimit = 1 << 20

// vmFile refuses a flag's file that is not one, before anything is fetched.
func vmFile(flag, path string, limit int64) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("--%s %s is not a file.", flag, path)
	}
	if limit > 0 && info.Size() > limit {
		return fmt.Errorf("--%s %s is larger than 1 MiB.", flag, path)
	}
	return nil
}

type repeated []string

func (r *repeated) String() string     { return strings.Join(*r, ",") }
func (r *repeated) Set(v string) error { *r = append(*r, v); return nil }

func printVMCheck(out io.Writer, missing []string) {
	if len(missing) == 0 {
		fmt.Fprintln(out, "Can host VMs: yes")
		return
	}
	fmt.Fprintln(out, "Cannot host VMs yet:")
	for _, line := range missing {
		fmt.Fprintln(out, "  "+line)
	}
}

// vmNoTerminal is why a machine that can host VMs still starts none.
const vmNoTerminal = "Terminal access is off, and a VM is for a session. reet agent terminal setup turns it on."

// vmNext ends a command with what is left to do, so that none stops without
// saying. missing is the check's answer with a template needed.
func vmNext(out io.Writer, config string, c agentConfig, missing []string) {
	switch {
	case c.VMs == nil || !c.VMs.On:
		fmt.Fprintln(out, "Next: reet agent vm setup turns VMs on and walks through the rest, a step at a time.")
		return
	case len(missing) > 0:
		fmt.Fprintln(out, "Next: reet agent vm setup walks through what is missing, a step at a time.")
		return
	case !c.TerminalEnabled:
		// The check does not cover it, and without it the machine starts no session.
		fmt.Fprintln(out, vmNoTerminal)
		return
	}
	_, handed := c.VMs.signIns()
	has := func(name string) bool { _, ok := handed[name]; return ok }
	lacks := vmMissingAgents(c.VMs, vmMachineAgents())
	if len(lacks) > 0 {
		fmt.Fprintf(out, "The template lacks %s, which this machine has. %s\n", vmAgentNames(lacks), vmPrepareAgain)
	}
	agents := vmTemplateAgents(c.VMs)
	if c.VMs.TemplateAgent != "" && len(agents) == 0 && len(lacks) == 0 {
		fmt.Fprintln(out, "The template has no agent that reet installed. reet agent vm prepare --agent claude builds one with Claude Code.")
	}
	if slices.Contains(agents, "codex") && !has(codexKeyName) {
		fmt.Fprintf(out, "Codex chats in a VM are not signed in. reet agent vm signin set %s hands it a key.\n", codexKeyName)
	}
	if slices.Contains(agents, "opencode") {
		for _, p := range agentaccounts.OpenCodeProviders {
			if !has(p.Key) && vmOpenCodeKey(p) != "" {
				fmt.Fprintf(out, "OpenCode in a VM is not signed in to %s, which this machine's is. reet agent vm signin set %s hands it the key.\n", p.Name, p.Key)
			}
		}
	}
	if slices.Contains(agents, "claude") {
		if !has("ANTHROPIC_API_KEY") && !has("CLAUDE_CODE_OAUTH_TOKEN") && !(c.VMs.Fence && vmClaudeSignedIn(config)) {
			fmt.Fprintln(out, "Claude Code in a VM is not signed in. reet agent vm signin set ANTHROPIC_API_KEY hands it a key.")
			if c.VMs.Fence {
				fmt.Fprintln(out, "Or reet agent vm signin claude signs in to a Claude plan here, for every VM.")
			}
		}
		if c.VMs.Fence && vmClaudeRefused(config) {
			fmt.Fprintln(out, "Claude refused to renew the sign-in made on this machine, so Claude Code in its VMs is signed out, or soon will be. reet agent vm signin claude signs in again.")
		}
		for _, name := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"} {
			if what, want := misnamedAnthropic(name, handed[name]); want != "" {
				fmt.Fprintf(out, "%s holds %s, which Claude Code reads only from %s, so Anthropic refuses it. Run reet agent vm signin remove %s, then reet agent vm signin set %s.\n", name, what, want, name, want)
			}
		}
	}
	if !has("GH_TOKEN") {
		fmt.Fprintln(out, "VMs are handed no GitHub token, so they clone public repositories only and cannot push. reet agent vm signin set GH_TOKEN hands one.")
	}
	fmt.Fprintln(out, "Ready. In reet, choose Start an agent, then Runs: In a reet microVM.")
}

// vmSetOn keeps the owner's answer to hosting VMs on this machine.
func vmSetOn(config string, on bool) error {
	return editAgentConfig(config, func(s *agentConfig) error {
		if s.VMs == nil {
			s.VMs = &vmSettings{}
		}
		s.VMs.On = on
		return nil
	})
}

// hostAgents re-reads whether this machine starts agents on itself: an error while it is set to VM only, and
// while its settings cannot be read, when the switch may be on.
func hostAgents(config string) func() error {
	return func() error {
		c, err := loadAgentConfig(config)
		if err != nil {
			return err
		}
		if c.VMs != nil && c.VMs.Only {
			return errors.New("VM only is on locally")
		}
		return nil
	}
}

// vmSetLimits saves the limits given; one left at 0 stays as it is.
func vmSetLimits(path string, given vmhost.Limits) error {
	return editAgentConfig(path, func(s *agentConfig) error {
		next := s.VMs.limits()
		for _, f := range []struct {
			limit *int
			value int
		}{{&next.MaxVMs, given.MaxVMs}, {&next.CPUs, given.CPUs}, {&next.MemoryMiB, given.MemoryMiB}, {&next.DiskGiB, given.DiskGiB}} {
			if f.value != 0 {
				*f.limit = f.value
			}
		}
		if err := next.Valid(); err != nil {
			return err
		}
		cpus, memory := vmHostSize()
		if given.CPUs > cpus {
			return fmt.Errorf("this machine has %d CPUs, so a VM cannot have %d", cpus, given.CPUs)
		}
		if memory > 0 && given.MemoryMiB > memory {
			return fmt.Errorf("this machine has %d MiB of memory, so a VM cannot have %d", memory, given.MemoryMiB)
		}
		if s.VMs == nil {
			s.VMs = &vmSettings{}
		}
		s.VMs.MaxVMs, s.VMs.CPUs, s.VMs.MemoryMiB, s.VMs.DiskGiB = next.MaxVMs, next.CPUs, next.MemoryMiB, next.DiskGiB
		return nil
	})
}

// vmChangeLimits is reet agent vm limits asked for from reet, while VMs are on.
func vmChangeLimits(config string) func(terminalproto.VMLimits) terminalproto.VMLimitsResult {
	return func(l terminalproto.VMLimits) terminalproto.VMLimitsResult {
		c, err := loadAgentConfig(config)
		if err == nil && (c.VMs == nil || !c.VMs.On) {
			return terminalproto.VMLimitsResult{Reason: terminalproto.VMMakeDenied}
		}
		if err == nil {
			err = vmSetLimits(config, vmhost.Limits{MaxVMs: l.MaxVMs, CPUs: l.CPUs, MemoryMiB: l.MemoryMiB, DiskGiB: l.DiskGiB})
		}
		if err != nil {
			return terminalproto.VMLimitsResult{Reason: terminalproto.VMMakeFailed, Detail: vmPlain("%v", err)}
		}
		return terminalproto.VMLimitsResult{}
	}
}

func vmLimitsLine(l vmhost.Limits) string {
	return fmt.Sprintf("Limits: %d VMs at once, %d CPUs, %d MiB, %d GiB disk each", l.MaxVMs, l.CPUs, l.MemoryMiB, l.DiskGiB)
}

// runAgentVM is reet agent vm: whether this machine hosts VMs, within which
// limits, and its VMs. No controller message reaches any of it yet.
func runAgentVM(args []string, out io.Writer, version string) error {
	return agentVM(args, out, version, true)
}

// runVMWork is the guest's side of a folder its host copied in, run as root by reet-work.service: take-work, at the
// VM's first start, unpacks it into the guest's repos folder, owned by the VM's user (a later start finds it done);
// give-work, as the VM stops, writes the work done on it to the disk its host reads once the VM has gone.
func runVMWork(command string, args []string, out io.Writer) error {
	f := flag.NewFlagSet("agent vm "+command, flag.ContinueOnError)
	f.SetOutput(out)
	owner := f.String("for", "ubuntu", "the user the folder is for, and the VM's agent runs as")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("usage: reet agent vm %s [--for USER]", command)
	}
	u, err := user.Lookup(*owner)
	if err != nil {
		return fmt.Errorf("there is no user %s in this guest", *owner)
	}
	uid, gid, err := vmGuestIDs(u)
	if err != nil {
		return err
	}
	if command == "give-work" {
		disk, ok := vmhost.GuestDisk("reet-out")
		if !ok {
			return nil // a VM given no folder
		}
		return vmhost.GiveWork(vmWorkState, disk, uid, gid)
	}
	disk, ok := vmhost.GuestDisk("reet-in")
	if !ok {
		return nil // a VM given no folder
	}
	return vmhost.TakeWork(disk, terminalproto.VMGuestRepos, vmWorkState, uid, gid)
}

var vmHostSize = vmhost.HostSize // tests give a machine of their own

// vmWorkState is where a guest keeps that it has the folder it was given. Tests move it.
var vmWorkState = "/var/lib/reet/work.json"

// vmGuestIDs is a guest user's uid and gid; ids that are not numbers from 0 to 2^31-1 are refused, never read as
// root's 0 or wrapped round. Signed 32-bit parsing keeps every id an int on any platform.
func vmGuestIDs(u *user.User) (uid, gid int, err error) {
	var id, group int64
	id, err = strconv.ParseInt(u.Uid, 10, 32)
	if err == nil {
		group, err = strconv.ParseInt(u.Gid, 10, 32)
	}
	if err != nil || id < 0 || group < 0 {
		return 0, 0, fmt.Errorf("the user %s in this guest has no numeric uid and gid", u.Username)
	}
	return int(id), int(group), nil
}

// agentVM is runAgentVM; the set-up, which says what is next itself, runs
// its steps with next false.
func agentVM(args []string, out io.Writer, version string, next bool) error {
	usage := errors.New("usage: " + agentVMUsage)
	if len(args) == 0 {
		return usage
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, agentVMUsage)
		fmt.Fprintln(out, "Virtual machines on this machine, each a copy of its template that reet starts and stops. Off until reet agent vm on.\nsetup asks about each step in turn: turning VMs on, making the template with this machine's agents, and the sign-ins each VM is handed. The other commands are those steps one at a time.\nstart also enrols a new VM under this machine, with terminal access on, so it is listed under this machine in reet; a VM started again is enrolled already.\nstop keeps the VM's disk, so start boots it again as it was; destroy deletes the disk.\nprepare makes the template every VM starts as: a stock image with reet, tmux, git and gh, each agent this machine has that reet can install (or those --agent names: "+vmAgentIDs()+"), and whatever a --setup script installs.\nsignin set NAME asks for a value (an API key, a token; it is not shown, and may be piped in) that each VM is handed as NAME when it starts; signin remove NAME stops that.\nsignin claude signs in to Claude here for every fenced VM: this machine keeps the sign-in and renews it, and each VM's proxy hands its Claude Code the current token.")
		return nil
	}
	switch args[0] {
	case "take-signins":
		return runVMTakeSignIns(args[1:], out)
	case "take-work", "give-work":
		return runVMWork(args[0], args[1:], out)
	case "egress", "bridge":
		// Run by vmhost beside QEMU, and by a fenced guest's unit: neither is in the usage.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if args[0] == "egress" {
			return runVMEgress(ctx, args[1:])
		}
		return runVMBridge(ctx, args[1:])
	}
	cmd, err := parseVMCommand(args, out)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if cmd == nil {
		return nil
	}
	path := cmd.path
	handled, live, replaced, err := applyVMLocalCommand(cmd, path, out)
	if err != nil || handled {
		return err
	}
	c, err := loadAgentConfig(path)
	if err != nil {
		return err
	}
	h, err := vmHostFor(c)
	if err != nil {
		return err
	}
	on := c.VMs != nil && c.VMs.On
	refuseLocked := vmRefuseLocked(path)
	switch cmd.mode {
	case "status":
		return printVMStatus(c, h, path, out, next)
	case "on", "off", "only", "limits", "allow", "fence", "signin":
		return printVMChange(cmd, c, h, path, out, version, next, live, replaced)
	case "prepare":
		return runVMCommandPrepare(cmd, c, h, path, out, next)
	case "start":
		return runVMCommandStart(cmd, c, h, path, out, version, on, refuseLocked)
	case "stop":
		if err := h.Stop(cmd.name, vmStopGrace); err != nil {
			return err
		}
		fmt.Fprintf(out, "Stopped %s. Its disk is kept.\n", cmd.name)
	case "destroy":
		if !cmd.confirm {
			return errors.New("destroy deletes the VM's disk and whatever on it exists nowhere else; add --confirm")
		}
		if err := h.Destroy(cmd.name); err != nil {
			return err
		}
		fmt.Fprintf(out, "Destroyed %s.\n", cmd.name)
	}
	return nil
}

type vmCommand struct {
	mode, verb, name             string
	config, setup, image         string
	confirm, unfencedOnce, plain bool
	given                        vmhost.Limits
	to                           repeated
	projectCap                   int
	agents                       repeated
	set                          map[string]bool
	limitGiven, prepareGiven     bool
	capGiven                     bool
	path                         string
}

func parseVMCommand(args []string, out io.Writer) (*vmCommand, error) {
	usage := errors.New("usage: " + agentVMUsage)
	cmd := &vmCommand{mode: args[0], set: map[string]bool{}}
	mode, verb, name, rest := args[0], "", "", args[1:]
	switch mode {
	case "status", "on", "off", "limits", "prepare":
	case "only":
		if len(rest) == 0 || (rest[0] != "on" && rest[0] != "off") {
			return nil, usage
		}
		verb, rest = rest[0], rest[1:]
	case "signin":
		if len(rest) > 0 && rest[0] == "claude" {
			verb, rest = rest[0], rest[1:]
			break
		}
		if len(rest) < 2 || (rest[0] != "set" && rest[0] != "remove") || strings.HasPrefix(rest[1], "-") {
			return nil, usage
		}
		verb, name, rest = rest[0], rest[1], rest[2:]
	case "fence":
		if len(rest) == 0 || (rest[0] != "on" && rest[0] != "off") {
			return nil, usage
		}
		verb, rest = rest[0], rest[1:]
	case "allow":
		switch {
		case len(rest) > 0 && rest[0] == "list":
			verb, rest = "list", rest[1:]
		case len(rest) > 1 && (rest[0] == "add" || rest[0] == "remove") && !strings.HasPrefix(rest[1], "-"):
			verb, name, rest = rest[0], rest[1], rest[2:]
		}
	case "start", "stop", "destroy":
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return nil, usage
		}
		name, rest = rest[0], rest[1:]
	default:
		// A near miss gets its correction, not the whole usage.
		for _, known := range []string{"status", "on", "off", "only", "limits", "prepare", "setup", "signin", "fence", "allow", "start", "stop", "destroy"} {
			if mode != "" && (strings.HasPrefix(known, mode) || strings.HasPrefix(mode, known)) {
				return nil, fmt.Errorf("reet agent vm has no %q. Did you mean %s? reet agent vm help lists every command.", mode, known)
			}
		}
		return nil, fmt.Errorf("reet agent vm has no %q. reet agent vm help lists every command.", mode)
	}
	cmd.mode, cmd.verb, cmd.name = mode, verb, name
	f := flag.NewFlagSet("agent vm "+mode, flag.ContinueOnError)
	f.SetOutput(out)
	config := f.String("config", agentConfigPath(), "private machine enrolment file")
	confirm := f.Bool("confirm", false, "with destroy: delete the VM's disk")
	unfencedOnce := f.Bool("unfenced-once", false, "with start: start a VM unfenced this once, with the real sign-ins")
	f.IntVar(&cmd.given.MaxVMs, "vms", 0, "with limits: VMs running at once (1–16)")
	f.IntVar(&cmd.given.CPUs, "cpus", 0, "with limits: CPUs for each VM (1–32)")
	f.IntVar(&cmd.given.MemoryMiB, "memory-mib", 0, "with limits: memory for each VM, in MiB (512–65536)")
	f.IntVar(&cmd.given.DiskGiB, "disk-gib", 0, "with limits: the most a new VM's disk can grow to, in GiB (5–500)")
	f.Var(&cmd.to, "to", "with signin set: a host a key may be swapped for its real value at, as host[:port][/path][?header=NAME&query=NAME]; may repeat")
	plain := f.Bool("plain", false, "with signin set: hand the value as it is, with no stand-in")
	projectCap := f.Int("project-cap", 0, "with allow: the most hosts a project may add (0 is the default, 20)")
	f.Var(&cmd.agents, "agent", "with prepare: an agent to install, in place of this machine's")
	setup := f.String("setup", "", "with prepare: a script run in the template as its user, to install anything else")
	image := f.String("image", "", "with prepare: a stock cloud image on this machine, used as it is instead of the one reet fetches")
	if err := f.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil
		}
		return nil, err
	}
	cmd.confirm, cmd.unfencedOnce, cmd.plain = *confirm, *unfencedOnce, *plain
	cmd.projectCap, cmd.setup, cmd.image = *projectCap, *setup, *image
	f.Visit(func(v *flag.Flag) { cmd.set[v.Name] = true })
	cmd.limitGiven = cmd.set["vms"] || cmd.set["cpus"] || cmd.set["memory-mib"] || cmd.set["disk-gib"]
	cmd.prepareGiven = cmd.set["agent"] || cmd.set["setup"] || cmd.set["image"]
	cmd.capGiven = cmd.set["project-cap"]
	set := cmd.set
	if (set["to"] || set["plain"]) && !(mode == "signin" && verb == "set") || (set["to"] && set["plain"]) ||
		cmd.capGiven && (mode != "allow" || verb != "") || mode == "allow" && verb == "" && !cmd.capGiven {
		return nil, usage
	}
	if f.NArg() != 0 || (set["confirm"] && mode != "destroy") || (set["unfenced-once"] && mode != "start") || (cmd.limitGiven && mode != "limits") || (cmd.prepareGiven && mode != "prepare") {
		return nil, usage
	}
	for _, agent := range cmd.agents {
		if !vmInstallable(agent) {
			return nil, fmt.Errorf("reet cannot install %s in a VM; it installs %s. Install anything else with --setup FILE.", agent, vmAgentIDs())
		}
	}
	if set["setup"] {
		if err := vmFile("setup", cmd.setup, vmSetupLimit); err != nil {
			return nil, err
		}
	}
	if set["image"] {
		if err := vmFile("image", cmd.image, 0); err != nil {
			return nil, err
		}
	}
	path, err := filepath.Abs(*config)
	if err != nil {
		return nil, err
	}
	cmd.path = path
	return cmd, nil
}

func applyVMLocalCommand(cmd *vmCommand, path string, out io.Writer) (handled, live, replaced bool, err error) {
	mode, verb, name := cmd.mode, cmd.verb, cmd.name
	switch mode {
	case "signin":
		if verb == "claude" {
			return true, false, false, vmClaudeSignIn(path, out)
		}
		// The name first: a value is not asked for under a name that cannot be kept,
		// and what is no name (NAME=value, typed by mistake) is never repeated.
		if err := vmhost.ValidSignIn(name, "x"); err != nil {
			return false, false, false, err
		}
		if verb == "set" && strings.HasPrefix(name, "REET_") {
			return false, false, false, fmt.Errorf("Names starting REET_ are reserved for reet's own values. Choose another name for %s.", name)
		}
		for _, r := range cmd.to {
			if _, err := vmegress.ParseRoute(r); err != nil {
				return false, false, false, err
			}
		}
		if verb == "set" && !cmd.plain && len(cmd.to) == 0 {
			// A fenced machine never has a key with no route.
			if c, err := loadAgentConfig(path); err == nil && c.VMs != nil && c.VMs.Fence &&
				!c.VMs.isPlain(name) && len(c.VMs.routesOf(name)) == 0 {
				return false, false, false, fmt.Errorf("%s has no route. Give it one with reet agent vm signin set %s --to HOST, or --plain.", name, name)
			}
		}
		// Its proxy reads this one on each request, so unlike the others it goes from running VMs too.
		live = verb == "remove" && otherClaudeSignIn[name] != "" && vmClaudeSignedIn(path)
		value, fromGH := "", false
		var setupErr error
		if verb == "set" {
			if value, fromGH, err = vmSecret(name, out); err != nil {
				return false, false, false, err
			}
			if err := vmhost.ValidSignIn(name, value); err != nil {
				return false, false, false, err
			}
			if what, want := misnamedAnthropic(name, value); want != "" {
				return false, false, false, fmt.Errorf("That value is %s, which Claude Code reads from %s. Hand it with reet agent vm signin set %s. Nothing was kept.", what, want, want)
			}
			// Kept, it would stop every VM on a fenced machine from starting.
			if c, err := loadAgentConfig(path); err == nil && c.VMs != nil && c.VMs.Fence && !cmd.plain && (len(cmd.to) > 0 || !c.VMs.isPlain(name)) {
				if err := vmegress.CanFake(value); err != nil {
					return false, false, false, fmt.Errorf("%s cannot be swapped for a stand-in, which a fenced VM needs: %v. Nothing was kept. reet agent vm signin set %s --plain hands it as it is.", name, err, name)
				}
			}
		}
		if setupErr = editAgentConfig(path, func(s *agentConfig) error {
			if s.VMs == nil {
				s.VMs = &vmSettings{}
			}
			_, had := s.VMs.SignIns[name]
			switch {
			case verb == "remove" && !had && otherClaudeSignIn[name] != "" && vmClaudeSignedIn(path):
				// Only the sign-in made here, signed out below.
			case verb == "remove" && !had:
				return fmt.Errorf("No sign-in named %s is handed to VMs.", name)
			case verb == "remove":
				delete(s.VMs.SignIns, name)
				s.VMs.GHLogin = s.VMs.GHLogin && name != "GH_TOKEN"
				delete(s.VMs.Routes, name)
				delete(s.VMs.Plain, name)
			case !had && len(s.VMs.SignIns) >= vmhost.MaxSignIns:
				return fmt.Errorf("This machine already hands its VMs %d sign-ins, the most it may. Remove one first.", vmhost.MaxSignIns)
			default:
				if s.VMs.SignIns == nil {
					s.VMs.SignIns = map[string]string{}
				}
				was := s.VMs.routesOf(name)
				replaced = s.VMs.SignIns[name] != "" && (len(cmd.to) == 0 || slices.Equal(cmd.to, was))
				s.VMs.SignIns[name] = value
				if name == "GH_TOKEN" {
					s.VMs.GHLogin = fromGH
				}
				// Claude Code is signed in one way at a time: the other way goes.
				if other := otherClaudeSignIn[name]; other != "" {
					if _, ok := s.VMs.SignIns[other]; ok {
						delete(s.VMs.SignIns, other)
						delete(s.VMs.Routes, other)
						delete(s.VMs.Plain, other)
						fmt.Fprintf(out, "%s is no longer handed to VMs: Claude Code in a VM is signed in one way at a time.\n", other)
					}
				}
				if len(cmd.to) > 0 {
					if s.VMs.Routes == nil {
						s.VMs.Routes = map[string][]string{}
					}
					s.VMs.Routes[name] = slices.Clone(cmd.to)
					delete(s.VMs.Plain, name)
				}
				if cmd.plain {
					if s.VMs.Plain == nil {
						s.VMs.Plain = map[string]bool{}
					}
					s.VMs.Plain[name] = true
					delete(s.VMs.Routes, name)
				}
			}
			return nil
		}); setupErr != nil {
			return false, false, false, setupErr
		}
		if otherClaudeSignIn[name] != "" {
			if err := vmClaudeSignOut(path, out); err != nil {
				return false, false, false, err
			}
		}
	case "fence":
		if verb == "on" {
			if err := vmFenceOn(path, out); err != nil {
				return false, false, false, err
			}
		} else if err := vmFenceOff(path); err != nil {
			return false, false, false, err
		}
	case "allow":
		if verb == "list" {
			c, err := loadAgentConfig(path)
			if err != nil {
				return false, false, false, err
			}
			if c.VMs != nil {
				for _, a := range c.VMs.Allow {
					fmt.Fprintln(out, a)
				}
			}
			return true, false, false, nil
		}
		if err := vmAllow(path, verb, name, cmd.projectCap, cmd.capGiven); err != nil {
			return false, false, false, err
		}
	case "on", "off":
		if err := vmSetOn(path, mode == "on"); err != nil {
			return false, false, false, err
		}
	case "only":
		if err := editAgentConfig(path, func(s *agentConfig) error {
			if verb == "on" && (s.VMs == nil || !s.VMs.On) {
				return errors.New("VMs are off on this machine, so VM only would leave it nowhere to run an agent. Turn them on first: reet agent vm on, or reet agent vm setup.")
			}
			if s.VMs == nil {
				s.VMs = &vmSettings{}
			}
			s.VMs.Only = verb == "on"
			return nil
		}); err != nil {
			return false, false, false, err
		}
	case "limits":
		for flag, value := range map[string]int{"vms": cmd.given.MaxVMs, "cpus": cmd.given.CPUs, "memory-mib": cmd.given.MemoryMiB, "disk-gib": cmd.given.DiskGiB} {
			if cmd.set[flag] && value == 0 { // stored, a zero would quietly mean the default
				return false, false, false, fmt.Errorf("--%s 0 is not a limit; leave the flag out to keep the limit as it is", flag)
			}
		}
		if err := vmSetLimits(path, cmd.given); err != nil {
			return false, false, false, err
		}
	}
	return false, live, replaced, nil
}

func printVMStatus(c agentConfig, h *vmhost.Host, path string, out io.Writer, next bool) error {
	on := c.VMs != nil && c.VMs.On
	fmt.Fprintf(out, "VMs on this machine: %s\n", onOff(on))
	if c.VMs != nil && c.VMs.Only {
		fmt.Fprintln(out, "VM only: on")
	}
	missing := vmCheck(h, c, true)
	printVMCheck(out, missing)
	fmt.Fprintln(out, vmLimitsLine(c.VMs.limits()))
	if on {
		vmFenceStatus(out, c.VMs)
	}
	if info, err := os.Stat(h.Template()); err == nil {
		fmt.Fprintf(out, "Template: made %s%s\n", info.ModTime().Local().Format("2006-01-02 15:04"), vmTemplateHas(c.VMs, vmReetVersion()))
	}
	handed := "none"
	names := vmHandedNames(path, c.VMs)
	for i, name := range names {
		_, given := c.VMs.SignIns[name]
		switch {
		case !given:
			names[i] += " (signed in here)"
		case name == "GH_TOKEN" && c.VMs.GHLogin:
			names[i] += " (this machine's gh sign-in)"
		}
	}
	if len(names) > 0 {
		handed = strings.Join(names, ", ")
	}
	fmt.Fprintf(out, "Sign-ins handed to each VM: %s\n", handed)
	if c.VMs != nil && !c.VMs.Fence && vmClaudeSignedIn(path) {
		fmt.Fprintln(out, vmClaudeUnfenced)
	}
	if c.VMs != nil && c.VMs.GHLogin && vmGHToken() == "" {
		fmt.Fprintln(out, "gh gives no sign-in on this machine now, so each VM is handed the token it gave before. gh auth login signs in again.")
	}
	vms, err := h.List()
	if err != nil {
		return err
	}
	for _, vm := range vms {
		state := "stopped"
		if vm.Running {
			state = "running since " + vm.StartedAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(out, "%s  %s  %d MiB\n", vm.Name, state, vm.DiskBytes>>20)
		if vm.Running {
			if h.Stuck(vm.Name) {
				fmt.Fprintln(out, "  ! paused: this machine's disk could not take what it wrote. Free some room, then stop it and start it again.")
			}
			for _, k := range vmRefusedKeys(filepath.Join(h.Dir, vm.Name)) {
				fmt.Fprintf(out, "  ! %s refused %s (%d, %s)\n", k.Host, k.Key, k.Status, k.At.Local().Format("2006-01-02 15:04"))
			}
		}
	}
	if next {
		vmNext(out, path, c, missing)
	}
	return nil
}

func printVMChange(cmd *vmCommand, c agentConfig, h *vmhost.Host, path string, out io.Writer, version string, next, live, replaced bool) error {
	mode, verb, name := cmd.mode, cmd.verb, cmd.name
	switch mode {
	case "on":
		fmt.Fprintf(out, "VMs are on for %s.\n", c.Host)
		missing := vmCheck(h, c, true)
		if len(missing) > 0 {
			printVMCheck(out, missing)
		}
		if next {
			vmNext(out, path, c, missing)
		}
	case "off":
		fmt.Fprintf(out, "VMs are off for %s. Running VMs keep running; stop them with reet agent vm stop.\n", c.Host)
		if c.VMs != nil && c.VMs.Only {
			fmt.Fprintf(out, "VM only is still on, so %s starts no agent at all until VMs are on again. reet agent vm only off lets agents start on it.\n", c.Host)
		}
	case "only":
		if verb == "on" {
			fmt.Fprintf(out, "%s now starts agents in VMs only. Agents already running on it keep running; shells and desks still open there.\n", c.Host)
		} else {
			fmt.Fprintf(out, "%s starts agents on itself again.\n", c.Host)
		}
	case "limits":
		fmt.Fprintln(out, vmLimitsLine(c.VMs.limits()))
		if cmd.limitGiven {
			fmt.Fprintln(out, "A VM takes its CPUs and memory from them each time it starts, and its disk size when it is made. Running VMs keep what they have.")
		}
	case "allow":
		switch {
		case cmd.capGiven:
			fmt.Fprintln(out, "Kept. Projects cannot add hosts of their own yet, so it changes nothing for now.")
		case verb == "add":
			fmt.Fprintf(out, "VMs started from now on may reach %s. Running VMs keep the list they started with.\n", name)
		default:
			fmt.Fprintf(out, "VMs started from now on may not reach %s. Running VMs keep the list they started with.\n", name)
		}
		if !c.VMs.Fence {
			fmt.Fprintln(out, "VMs are unfenced on this machine, so they reach any host. reet agent vm fence on fences them.")
		}
	case "fence":
		fmt.Fprintf(out, "%s\n", map[string]string{"on": "VMs will start fenced. Running VMs stay unfenced until they stop.", "off": "VMs will start unfenced. Running VMs keep the fence until they stop."}[verb])
		if verb == "off" && vmClaudeSignedIn(path) {
			fmt.Fprintln(out, vmClaudeUnfenced)
		}
		// A template that cannot run fenced would refuse every new VM, so a new one is made, as prepare makes it.
		if _, err := os.Stat(h.Template()); verb == "on" && err == nil && !c.VMs.TemplateFenceable {
			fmt.Fprintln(out, "This machine's template was made before VMs could be fenced, so reet is making a new one. A --setup script is not run again: run reet agent vm prepare --setup FILE afterwards if it had one.")
			if err := agentVM([]string{"prepare", "--config", path}, out, version, false); err != nil {
				return fmt.Errorf("%w\nThe fence is on, but no new VM can start until a template is made: reet agent vm prepare. reet agent vm fence off starts them unfenced.", err)
			}
		}
	case "signin":
		if verb == "set" {
			fmt.Fprintf(out, "Each VM started from now on is handed %s.\n", name)
			if routes := c.VMs.routesOf(name); len(routes) > 0 && !c.VMs.isPlain(name) {
				fmt.Fprintf(out, "%s goes to %s.\n", name, strings.Join(routes, ", "))
			}
			if replaced && c.VMs.Fence && !c.VMs.isPlain(name) {
				fmt.Fprintln(out, "Fenced VMs that run with it take the new value from their next request. One started before reet was last upgraded takes it at its next start.")
			}
		} else if live {
			fmt.Fprintf(out, "%s is no longer handed to VMs.\n", name)
		} else {
			fmt.Fprintf(out, "%s is no longer handed to VMs. VMs that are running keep it until they stop.\n", name)
		}
	}
	return nil
}

func runVMCommandPrepare(cmd *vmCommand, c agentConfig, h *vmhost.Host, path string, out io.Writer, next bool) error {
	refuseLocked := vmRefuseLocked(path)
	// Now, before anything is fetched, and again when the build VM is
	// about to boot: the fetch and the copy take minutes.
	if err := refuseLocked(); err != nil {
		return err
	}
	h.Refuse = refuseLocked
	if missing := vmCheck(h, c, false); len(missing) > 0 {
		return errors.New("This machine cannot make a template yet. " + strings.Join(missing, " "))
	}
	o := vmhost.PrepareOptions{Image: cmd.image, Packages: vmPackages, Progress: out}
	var err error
	if o.Reet, err = os.Executable(); err != nil {
		return err
	}
	agents := cmd.agents
	// With no --agent, the agents this machine has, and those the template has already: none is taken away.
	if !cmd.set["agent"] {
		agents = repeated(vmMachineAgents())
		for _, a := range vmTemplateAgents(c.VMs) {
			if !slices.Contains(agents, a) {
				agents = append(agents, a)
			}
		}
	}
	o.Setup = append(o.Setup, vmAgentScripts(agents)...)
	if len(agents) > 0 {
		fmt.Fprintf(out, "Installing %s in it.\n", vmAgentNames(vmInOrder(agents)))
	}
	if cmd.set["setup"] {
		script, err := os.ReadFile(cmd.setup)
		if err != nil {
			return err
		}
		o.Setup = append(o.Setup, script)
	}
	// Ctrl-C, a closed terminal and a stop all end the build VM with the command.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	defer stop()
	if !cmd.set["image"] {
		fmt.Fprintln(out, "Fetching the stock image.")
		arriving := &vmDownload{out: out, total: vmhost.StockImage.Size, inPlace: cliui.Terminal(out) && os.Getenv("TERM") != "dumb"}
		o.Image, err = vmFetchImage(ctx, h.Dir, vmhost.StockImage, arriving)
		arriving.end()
		if err != nil {
			return err
		}
	}
	fmt.Fprintln(out, "Starting the build VM. This takes several minutes.")
	// Read before the build copies the binary: one an update puts in place meanwhile is not what the template holds.
	reet := vmReetVersion()
	if err := vmPrepare(ctx, h, o); err != nil {
		return err
	}
	fmt.Fprintln(out, "The template is ready. VMs started from now on are made from it.")
	// What reet put in it is kept, so that status and the set-up can say.
	if err := editAgentConfig(path, func(s *agentConfig) error {
		if s.VMs == nil {
			s.VMs = &vmSettings{}
		}
		// It has the bridge and reet-work.service, and this reet.
		s.VMs.TemplateAgent, s.VMs.TemplateFenceable, s.VMs.TemplateCopies, s.VMs.TemplateVars = "none", true, true, h.TemplateID()
		s.VMs.TemplateSetup, s.VMs.TemplateImage, s.VMs.TemplateReet = cmd.set["setup"], new(cmd.set["image"]), reet
		s.VMs.TemplateAgents = vmInOrder(agents)
		if slices.Contains(agents, "claude") {
			s.VMs.TemplateAgent = "claude"
		}
		return nil
	}); err != nil {
		return err
	}
	c, err = loadAgentConfig(path)
	if err != nil {
		return err
	}
	if next {
		vmNext(out, path, c, vmCheck(h, c, true))
	}
	return nil
}

func runVMCommandStart(cmd *vmCommand, c agentConfig, h *vmhost.Host, path string, out io.Writer, version string, on bool, refuseLocked func() error) error {
	name := cmd.name
	if !on {
		return errors.New("VMs are off on this machine. Turn them on with reet agent vm on.")
	}
	if missing := vmCheck(h, c, true); len(missing) > 0 {
		return errors.New("This machine cannot host VMs yet. " + strings.Join(missing, " "))
	}
	// Asked when the start has its turn, not now: a lock taken while it
	// waited behind another start or a destroy, or a bring, still refuses it.
	h.Refuse = func() error {
		if _, err := os.Lstat(vmBringing(h, name)); err == nil {
			return fmt.Errorf("%s is bringing its work back to its folder. Start it once that has finished.", name)
		}
		return refuseLocked()
	}
	made := true // a VM started again is enrolled already, or was told why not
	if vms, err := h.List(); err == nil {
		for _, vm := range vms {
			made = made && vm.Name != name
		}
	}
	// One that reet made for a project is that project's still, whoever starts it.
	var o vmhost.StartOptions
	var err error
	if o.Project, o.VarNames, _, err = h.VarsOf(name); err != nil {
		return err
	}
	values, err := vmStart(context.Background(), path, version, c, h, name, cmd.unfencedOnce, o)
	if gone := (terminalhost.NoVarValue{}); errors.Is(err, errVMVars) && errors.As(err, &gone) {
		return fmt.Errorf("%w If one was removed on purpose, start the VM again on Machines in reet.", err)
	}
	if errors.Is(err, vmhost.ErrNotFenceable) && !made {
		return errors.New(vmNotFenceable(name))
	}
	if err != nil {
		return err
	}
	if cmd.unfencedOnce {
		fmt.Fprintf(out, "Started %s unfenced, this once.\n", name)
		if vmClaudeSignedIn(path) {
			fmt.Fprintln(out, vmClaudeUnfenced)
		}
	} else {
		fmt.Fprintf(out, "Started %s.\n", name)
	}
	names, _ := c.VMs.signIns()
	if values[vmhost.ProjectVarsName] != "" {
		names = append(names, strings.Split(values[vmhost.ProjectVarsName], ",")...)
		sort.Strings(names)
		names = slices.Compact(names)
	}
	if _, ok := values[claudeLoginName]; ok && !slices.Contains(names, claudeLoginName) {
		names = append(names, claudeLoginName)
	}
	// The VM runs either way: a guest that does not answer, and an owner
	// who stops waiting, leave it as it is.
	stopped, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	limited, cancel := context.WithTimeout(stopped, vmSignInWait)
	// The controller is asked for a code only when the guest asks to enrol:
	// a VM started again is enrolled already, and spends none.
	var enrolledAs atomic.Pointer[string] // the asking can outlive the wait by a moment
	served, err := vmServe(limited, h, name, values, vmEnrolment(limited, c, name, version, &enrolledAs))
	interrupted := stopped.Err() != nil // read before stop, which ends it too
	cancel()
	stop()
	if err != nil && values[vmhost.ProjectVarsName] != "" {
		// Unlike a sign-in, which an agent says it lacks, a variable would be missing and nothing would say so.
		if err := h.Stop(name, vmStopGrace); err != nil {
			return fmt.Errorf("%s started and did not take its project's variables. It could not be shut down again: %v", name, err)
		}
		return fmt.Errorf("%s started and did not take its project's variables, so it was shut down again.", name)
	}
	switch as := enrolledAs.Load(); {
	case served.Refused != nil:
		fmt.Fprintf(out, "%s was not enrolled: %v\n", name, served.Refused)
	case served.Enrolled && served.Unfinished && as != nil:
		fmt.Fprintf(out, "%s is enrolled as %s, and did not finish setting itself up: its agent may not be running. Its console says why: %s\n", name, *as, filepath.Join(h.Dir, name, "console.log"))
	case served.Enrolled && as != nil:
		fmt.Fprintf(out, "%s is enrolled as %s.\n", name, *as)
	case as != nil:
		fmt.Fprintf(out, "%s was handed an enrolment and did not enrol. Its console says why: %s\n", name, filepath.Join(h.Dir, name, "console.log"))
	case made && err == nil && !served.Asked:
		// It answered and asked for nothing: the sign-in unit of a template that cannot enrol.
		fmt.Fprintf(out, "%s did not ask to enrol, so reet will not list it. Its template was made before this reet could enrol VMs; reet agent vm prepare makes a new one.\n", name)
	}
	without := ""
	if len(names) > 0 {
		without = " without its sign-ins"
	}
	switch {
	case err == nil && len(names) > 0:
		fmt.Fprintf(out, "Handed over: %s.\n", strings.Join(names, ", "))
	case err == nil:
	case interrupted:
		fmt.Fprintf(out, "Stopped waiting. %s is running%s.\n", name, without)
	case errors.Is(err, context.DeadlineExceeded) && len(names) > 0:
		fmt.Fprintf(out, "%s did not take its sign-ins in %s. It is running without them; was its template made before this reet?\n", name, vmSignInWait)
	case errors.Is(err, context.DeadlineExceeded) && !served.Asked:
		fmt.Fprintf(out, "%s did not answer in %s. It is running, not enrolled; was its template made before this reet?\n", name, vmSignInWait)
	case errors.Is(err, context.DeadlineExceeded):
	case len(names) > 0:
		fmt.Fprintf(out, "%s was not handed its sign-ins: %v. It is running without them.\n", name, err)
	default:
		fmt.Fprintf(out, "%s stopped answering: %v. It is running.\n", name, err)
	}
	return nil
}

// vmReetVersion is this reet's version as reet version says it, without "reet ": "dev" alone names no build. Tests
// replace it.
var vmReetVersion = vmVersionOf(os.Executable)

// vmVersionOf asks the program at a path for its version, and again only once that file is another: the machine's
// report asks every few seconds. The file is asked, not this process, since it is what a template is given.
func vmVersionOf(program func() (string, error)) func() string {
	var (
		mu    sync.Mutex
		asked os.FileInfo
		said  string
	)
	return func() string {
		exe, err := program()
		if err != nil {
			return ""
		}
		info, err := os.Stat(exe)
		if err != nil {
			return ""
		}
		mu.Lock()
		defer mu.Unlock()
		if said != "" && os.SameFile(asked, info) && asked.ModTime().Equal(info.ModTime()) && asked.Size() == info.Size() {
			return said
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "version")
		cmd.Env = append(os.Environ(), "REET_AGENT_UPDATE_PROTOCOL=") // the update probe answers in place of the version
		b, err := cmd.Output()
		if err != nil {
			return ""
		}
		line, _, _ := strings.Cut(string(b), "\n")
		asked, said = info, strings.TrimPrefix(strings.TrimSpace(line), "reet ")
		return said
	}
}

// vmTemplateHas is what status says reet put in the template, as prepare recorded it: its reet, its agent, whether a
// --setup script ran, and whether a folder can be copied into a VM made from it. now is this machine's reet.
func vmTemplateHas(v *vmSettings, now string) string {
	if v == nil || v.TemplateAgent == "" {
		return ", before reet kept what it holds. reet agent vm prepare makes a new one."
	}
	has := "no agent reet installed"
	if agents := vmTemplateAgents(v); len(agents) > 0 {
		has = vmAgentNames(agents)
	}
	if v.TemplateReet != "" {
		has = "reet " + v.TemplateReet + ", " + has
	}
	if v.TemplateSetup {
		has += " and a --setup script"
	} else {
		has += " and no --setup script"
	}
	said := ", with " + has + "."
	if v.TemplateReet != "" && now != "" && now != v.TemplateReet {
		with := ""
		if v.TemplateSetup {
			with += " --setup FILE"
		}
		if v.TemplateImage != nil && *v.TemplateImage {
			with += " --image FILE"
		}
		said += " This machine runs reet " + now + ": reet agent vm prepare" + with + " makes a template with it."
	}
	if !v.TemplateCopies {
		said += " A folder cannot be copied into its VMs: reet agent vm prepare makes a template that can."
	}
	return said
}
