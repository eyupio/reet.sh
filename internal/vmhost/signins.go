package vmhost

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// A sign-in is one named value the owner lets a machine's VMs have: an API
// key, a token. A VM is handed them over its own channel when it starts: the
// guest asks, the host answers, the guest says it has them.
const (
	signInAsk    = "reet-signins?"
	signInAnswer = "reet-signins "
	signInHave   = "reet-signins ok"
	// MaxSignIns is how many a machine may name.
	MaxSignIns = 16
	// SignInsFile is where a guest keeps what it was handed: under /run,
	// which is memory. GuestPort is the guest's end of its channel.
	SignInsFile = "/run/reet/signins.json"
	GuestPort   = "/dev/virtio-ports/reet.0"
	// ProjectVarsName holds, joined by commas, the names among those handed that are the variables of the VM's project.
	// It is reet's own, and no session sees it.
	ProjectVarsName = "REET_PROJECT_VARS"
	// What a guest sends is no more than a short line, and what a host
	// sends no more than every value at its largest, wrapped.
	guestLine = 256
	hostLine  = 512 << 10
)

// FencePort is a fenced guest's end of its channel to the VM's proxy: only a
// fenced guest has it. VarsPort carries nothing: a guest has it where this start
// is to hand it its project's variables, so that it can tell late from none.
// PortNames is where the kernel names a guest's ports,
// before udev links them under /dev. Tests point both elsewhere.
var (
	FencePort = "/dev/virtio-ports/reet.1"
	VarsPort  = "/dev/virtio-ports/reet.2"
	PortNames = "/sys/class/virtio-ports"
)

// InFencedGuest reports whether this machine is a fenced VM's guest. The
// kernel is asked too (hasPort): udev may not have made the port's link yet.
func InFencedGuest() bool { return hasPort(FencePort) }

// VarsComing reports whether this machine is a VM's guest that its host said it would hand variables at this start.
// The port is the hypervisor's: only root in the guest could hide it or make one up.
func VarsComing() bool { return hasPort(VarsPort) }

func hasPort(port string) bool {
	if _, err := os.Lstat(port); err == nil {
		return true
	}
	names, _ := filepath.Glob(filepath.Join(PortNames, "*", "name"))
	for _, name := range names {
		if b, err := os.ReadFile(name); err == nil && strings.TrimSpace(string(b)) == filepath.Base(port) {
			return true
		}
	}
	return false
}

// UseFenceEnv gives this process, in a fenced guest, each FenceEnv name it
// lacks. reet's services start with a clean environment, so a long-running
// reet calls it first, before anything reads the proxy environment.
func UseFenceEnv() {
	if !InFencedGuest() {
		return
	}
	for _, entry := range FenceEnv {
		if name, value, _ := strings.Cut(entry, "="); os.Getenv(name) == "" {
			os.Setenv(name, value)
		}
	}
}

// execSelf replaces this process. A test swaps it to see the restart without one.
var execSelf = syscall.Exec

// RestartWithFenceEnv is UseFenceEnv for a long-running reet in a fenced guest that started without FenceEnv. Setting
// it is not enough there: net/http reads the proxy environment once, and a dependency reads it as it loads (the MCP
// SDK's oauthex asks whether a proxy is set), so every transport would go direct, which a guest with no network device
// cannot. So it sets the names and runs this program again in place, where they are there from the start. It returns
// only when nothing was missing, or when the restart could not be made; the names are set either way.
func RestartWithFenceEnv() error {
	if !InFencedGuest() {
		return nil
	}
	missing := false
	for _, entry := range FenceEnv {
		if name, _, _ := strings.Cut(entry, "="); os.Getenv(name) == "" {
			missing = true
		}
	}
	if !missing {
		return nil
	}
	UseFenceEnv()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return execSelf(exe, os.Args, os.Environ())
}

// FenceEnv is what everything in a fenced guest is given: it has no network
// device, and goes out by its bridge, trusting the proxy's authority, which
// is in the system's store. No value holds a space: systemd's list is split on them.
var FenceEnv = []string{
	"HTTPS_PROXY=http://127.0.0.1:3128", "HTTP_PROXY=http://127.0.0.1:3128", "ALL_PROXY=http://127.0.0.1:3128",
	"https_proxy=http://127.0.0.1:3128", "http_proxy=http://127.0.0.1:3128", "all_proxy=http://127.0.0.1:3128",
	"NO_PROXY=localhost,127.0.0.1,::1", "no_proxy=localhost,127.0.0.1,::1",
	"NODE_USE_ENV_PROXY=1",
	"NODE_EXTRA_CA_CERTS=/etc/ssl/certs/ca-certificates.crt", "SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt",
	"REQUESTS_CA_BUNDLE=/etc/ssl/certs/ca-certificates.crt", "PIP_CERT=/etc/ssl/certs/ca-certificates.crt",
	"CURL_CA_BUNDLE=/etc/ssl/certs/ca-certificates.crt", "GIT_SSL_CAINFO=/etc/ssl/certs/ca-certificates.crt",
}

var signInNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// ValidSignIn refuses a name that is no environment variable's and a value
// that is not one line of text. Its error never repeats the value.
func ValidSignIn(name, value string) error {
	if !signInNameRE.MatchString(name) {
		// The name is not repeated: NAME=value, typed by mistake, would put a value in an error.
		return errors.New("a sign-in's name is 1 to 64 capital letters, digits and _, starting with a letter; its value is asked for, never given with it")
	}
	switch {
	case value == "":
		return fmt.Errorf("the value for %s is empty", name)
	case len(value) > 8192:
		return fmt.Errorf("the value for %s is longer than 8192 bytes", name)
	case !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl):
		return fmt.Errorf("the value for %s must be one line of text", name)
	}
	return nil
}

func validSignIns(values map[string]string) error {
	n := 0
	for name := range values {
		if !strings.HasPrefix(name, "REET_") { // reet's own values are not sign-ins
			n++
		}
	}
	if n > MaxSignIns {
		return fmt.Errorf("a machine hands its VMs at most %d sign-ins, not %d", MaxSignIns, n)
	}
	for name, value := range values {
		if err := ValidSignIn(name, value); err != nil {
			return err
		}
	}
	return nil
}

// line reads one line of at most limit bytes without its ending. A longer
// one is read to its end and dropped, and ok is false.
func line(r *bufio.Reader) (text string, ok bool, err error) {
	b, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		for errors.Is(err, bufio.ErrBufferFull) {
			_, err = r.ReadSlice('\n')
		}
		return "", false, err
	}
	return strings.TrimRight(string(b), "\r\n"), err == nil, err
}

// until runs work, and gives up on it when ctx ends: the channel is closed
// where it can be, which ends a read that would otherwise never return.
func until[T any](ctx context.Context, channel any, work func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := work()
		done <- result{value, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		if c, ok := channel.(io.Closer); ok {
			c.Close()
		}
		var none T
		return none, ctx.Err()
	}
}

// An Enrolment is what a host hands a VM that asks to enrol under it: where,
// the single-use code, and the two settings of the host's a VM follows.
type Enrolment struct {
	Server     string `json:"server"`
	Code       string `json:"code"`
	AllowApply bool   `json:"allowApply,omitempty"`
	YoloOff    bool   `json:"yoloOff,omitempty"`
}

// Served is how a VM's conversation with its host went.
type Served struct {
	// Asked is whether the guest asked to enrol. One that is enrolled, or made
	// from a template older than enrolment, does not.
	Asked bool
	// Enrolled is whether a guest that was handed an enrolment said it used it.
	Enrolled bool
	// Unfinished is whether that guest then failed to set itself up: it is
	// enrolled, and its agent may not be running.
	Unfinished bool
	// Refused is why the host had no enrolment to hand a guest that asked.
	Refused error
}

// A VM enrols over the same channel, before its sign-ins: the guest asks,
// the host answers with an enrolment or with no, and the guest says how
// enrolling went.
const (
	enrolAsk    = "reet-enrol?"
	enrolAnswer = "reet-enrol "
	enrolNo     = "reet-enrol no"
	enrolOK     = "reet-enrol ok"
	enrolFailed = "reet-enrol failed"
	// Enrolled, and a later step of setting itself up failed.
	enrolUnfinished = "reet-enrol unfinished"
	// The guest could not unpack the folder it was given, and asks for nothing. A host from before it hears nothing.
	workFailed = "reet-work failed"
)

// ErrNoFolder is a guest that could not unpack the folder it was given.
var ErrNoFolder = errors.New("the guest could not unpack the folder it was given")

// SayNoFolder tells the host of it for a while: what is sent before the host listens is lost.
func SayNoFolder(channel io.Writer, d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(time.Second) {
		if _, err := io.WriteString(channel, workFailed+"\n"); err != nil {
			return
		}
	}
}

// GiveSignIns is Serve for a VM that is handed no enrolment.
func GiveSignIns(ctx context.Context, channel io.ReadWriter, values map[string]string) error {
	_, err := Serve(ctx, channel, values, nil)
	return err
}

func wrapped(v any) (string, error) {
	var plain bytes.Buffer
	encode := json.NewEncoder(&plain)
	encode.SetEscapeHTML(false) // or a value of < and & would be six times its size
	if err := encode.Encode(v); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(bytes.TrimSpace(plain.Bytes())) + "\n", nil
}

// Serve is the host's end. It answers the guest's two questions, as often as
// they are asked, and returns once the guest says it has its sign-ins, which
// a guest asks for last. enrol is asked for an enrolment the first time the
// guest asks for one, and never otherwise; nil means there is none. Nothing
// else a guest sends is acted on, nothing it sends is kept, and nothing is
// sent to a guest that has not asked.
func Serve(ctx context.Context, channel io.ReadWriter, values map[string]string, enrol func() (Enrolment, error)) (Served, error) {
	if err := validSignIns(values); err != nil {
		return Served{}, err
	}
	if values == nil {
		values = map[string]string{} // a guest is told there are none, not left to wait
	}
	signIns, err := wrapped(values)
	if err != nil {
		return Served{}, err
	}
	signIns = signInAnswer + signIns
	// Answers are written apart from the reading: a guest that asked twice reads
	// one answer and says so, and that must be heard while a second is unread.
	// owed is never closed: the reading can outlive this call by a moment.
	owed, over := make(chan string, 2), make(chan struct{})
	defer close(over)
	go func() {
		for {
			select {
			case <-over:
				return
			case answer := <-owed:
				if _, err := io.WriteString(channel, answer); err != nil {
					return
				}
			}
		}
	}()
	owe := func(answer string) {
		select {
		case owed <- answer:
		default: // answers are already owed, and a guest asks again
		}
	}
	var (
		mu       sync.Mutex // the reading can outlive this call by a moment
		served   Served
		enrolled string // the answer to a guest that asks to enrol, once there is one
		handed   bool
	)
	_, err = until(ctx, channel, func() (struct{}, error) {
		r := bufio.NewReaderSize(channel, guestLine)
		for {
			text, ok, err := line(r)
			if err != nil {
				return struct{}{}, io.ErrUnexpectedEOF
			}
			switch {
			case !ok:
			case text == signInAsk:
				owe(signIns)
			case text == signInHave:
				return struct{}{}, nil
			case text == workFailed:
				return struct{}{}, ErrNoFolder
			case text == enrolAsk:
				if enrolled == "" {
					var refused error
					enrolled, handed, refused = enrolmentAnswer(enrol)
					mu.Lock()
					served.Asked, served.Refused = true, refused
					mu.Unlock()
				}
				owe(enrolled)
			case (text == enrolOK || text == enrolUnfinished || text == enrolFailed) && handed:
				mu.Lock()
				served.Enrolled, served.Unfinished = text != enrolFailed, text == enrolUnfinished
				mu.Unlock()
			}
		}
	})
	mu.Lock()
	defer mu.Unlock()
	return served, err
}

// enrolmentAnswer is the line a guest that asks to enrol is sent, and whether
// it holds an enrolment.
func enrolmentAnswer(enrol func() (Enrolment, error)) (answer string, handed bool, refused error) {
	if enrol == nil {
		return enrolNo + "\n", false, nil
	}
	e, err := enrol()
	if err == nil && (e.Server == "" || e.Code == "") {
		err = errors.New("the host has no enrolment to hand over")
	}
	var text string
	if err == nil {
		text, err = wrapped(e)
	}
	if err != nil {
		return enrolNo + "\n", false, err
	}
	return enrolAnswer + text, true, nil
}

// asking sends the guest's question once a second until ctx ends.
func asking(ctx context.Context, channel io.Writer, question string) {
	for {
		if _, err := io.WriteString(channel, question+"\n"); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// TakeEnrolment is the guest's end of enrolling. It asks once a second until
// the host answers, and returns nil when the host has none to hand over.
func TakeEnrolment(ctx context.Context, channel io.ReadWriter) (*Enrolment, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go asking(ctx, channel, enrolAsk)
	return until(ctx, channel, func() (*Enrolment, error) {
		r := bufio.NewReaderSize(channel, 16<<10)
		for {
			text, ok, err := line(r)
			if errors.Is(err, io.EOF) {
				// As in TakeSignIns: the port reads as empty until its host connects.
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(200 * time.Millisecond):
					continue
				}
			}
			if err != nil {
				return nil, io.ErrUnexpectedEOF
			}
			if text == enrolNo {
				return nil, nil
			}
			if !ok || !strings.HasPrefix(text, enrolAnswer) {
				continue
			}
			// Neither error repeats what came: it would hold the code.
			plain, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(text, enrolAnswer))
			if err != nil {
				return nil, errors.New("the host's answer is not an enrolment")
			}
			var e Enrolment
			if err := json.Unmarshal(plain, &e); err != nil || e.Server == "" || e.Code == "" {
				return nil, errors.New("the host's answer is not an enrolment")
			}
			return &e, nil
		}
	})
}

// SayEnrolled tells the host how enrolling went: whether the guest is
// enrolled, and whether it then finished setting itself up. A host that has
// stopped listening is not waited for past ctx.
func SayEnrolled(ctx context.Context, channel io.Writer, enrolled, finished bool) error {
	text := enrolFailed
	switch {
	case enrolled && finished:
		text = enrolOK
	case enrolled:
		text = enrolUnfinished
	}
	_, err := until(ctx, channel, func() (struct{}, error) {
		_, err := io.WriteString(channel, text+"\n")
		return struct{}{}, err
	})
	return err
}

// TakeSignIns is the guest's end. It asks once a second until the host
// answers, and checks what came as the host checks what it stores. The host
// waits to hear that they are kept: SaySignInsKept.
func TakeSignIns(ctx context.Context, channel io.ReadWriter) (map[string]string, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go asking(ctx, channel, signInAsk)
	return until(ctx, channel, func() (map[string]string, error) {
		r := bufio.NewReaderSize(channel, hostLine)
		for {
			text, ok, err := line(r)
			if errors.Is(err, io.EOF) {
				// A guest's port reads as empty at once while its host has not
				// connected, which a start does a moment after the VM is up.
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(200 * time.Millisecond):
					continue
				}
			}
			if err != nil {
				return nil, io.ErrUnexpectedEOF
			}
			if !ok {
				return nil, errors.New("the host's answer is longer than any sign-ins could be")
			}
			if !strings.HasPrefix(text, signInAnswer) {
				continue
			}
			plain, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(text, signInAnswer))
			if err != nil {
				return nil, errors.New("the host's answer is not sign-ins")
			}
			var values map[string]string
			if err := json.Unmarshal(plain, &values); err != nil || values == nil {
				return nil, errors.New("the host's answer is not sign-ins") // json's own error can quote a value
			}
			if err := validSignIns(values); err != nil {
				return nil, err
			}
			return values, nil
		}
	})
}

// SaySignInsKept tells the host that the guest has its sign-ins, once they are
// where its sessions read them: its host answers for the VM on this word, and
// a clone or a session may start in it at once. It is not waited for past ctx.
func SaySignInsKept(ctx context.Context, channel io.Writer) error {
	_, err := until(ctx, channel, func() (struct{}, error) {
		_, err := io.WriteString(channel, signInHave+"\n")
		return struct{}{}, err
	})
	return err
}
