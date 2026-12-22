package vmhost

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// heard collects what one end of a pipe is sent.
type heard struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (h *heard) listen(r io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		h.mu.Lock()
		h.b.Write(buf[:n])
		h.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func (h *heard) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.b.String()
}

func within(t *testing.T, limit time.Duration, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("%s did not happen in %s", what, limit)
}

func TestSignInsCrossTheChannel(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	values := map[string]string{
		"GH_TOKEN":                 "ghp_x",
		"ANTHROPIC_CUSTOM_HEADERS": `X-Org: "größe" $HOME a=b <&> \n 'q' ` + "`id`",
	}
	gave := make(chan error, 1)
	go func() { gave <- GiveSignIns(context.Background(), host, values) }()
	got, err := takeSignIns(context.Background(), guest)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["GH_TOKEN"] != values["GH_TOKEN"] || got["ANTHROPIC_CUSTOM_HEADERS"] != values["ANTHROPIC_CUSTOM_HEADERS"] {
		t.Fatalf("the guest got %d values, changed on the way", len(got))
	}
	select {
	case err := <-gave:
		if err != nil {
			t.Fatalf("the host's end: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the host never learnt that the guest has them")
	}
}

func TestTheHostSendsNothingBeforeItIsAsked(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	var sent heard
	go sent.listen(guest)
	gave := make(chan error, 1)
	go func() { gave <- GiveSignIns(context.Background(), host, map[string]string{"A": "secret-value"}) }()
	// A guest is not trusted: a megabyte that is no line, then lines that are not the question.
	if _, err := guest.Write(bytes.Repeat([]byte("x"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"\n", "reet-signins? x\n", "REET-SIGNINS?\n", " reet-signins?\n", "reet-signins ok \n", strings.Repeat("y", 300) + "reet-signins?\n"} {
		if _, err := guest.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := sent.String(); got != "" {
		t.Fatalf("the host sent %d bytes to a guest that had not asked", len(got))
	}
	if _, err := guest.Write([]byte("reet-signins?\r\n")); err != nil {
		t.Fatal(err)
	}
	within(t, 2*time.Second, "the answer", func() bool { return strings.HasSuffix(sent.String(), "\n") })
	line := strings.TrimSuffix(sent.String(), "\n")
	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "reet-signins "))
	if err != nil || string(payload) != `{"A":"secret-value"}` || strings.Contains(line, "secret-value") {
		t.Fatalf("the answer is not one line of the values, wrapped: %q %v", payload, err)
	}
	select {
	case err := <-gave:
		t.Fatalf("the host stopped before the guest said it has them: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if _, err := guest.Write([]byte("reet-signins ok\n")); err != nil {
		t.Fatal(err)
	}
	if err := <-gave; err != nil {
		t.Fatal(err)
	}
}

func TestTheHostStopsWaitingWhenToldTo(t *testing.T) {
	host, guest := net.Pipe()
	defer guest.Close()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	began := time.Now()
	if err := GiveSignIns(ctx, host, map[string]string{"A": "b"}); !errors.Is(err, context.Canceled) || time.Since(began) > time.Second {
		t.Fatalf("cancelled: %v after %s", err, time.Since(began))
	}
	host, guest = net.Pipe()
	time.AfterFunc(50*time.Millisecond, func() { guest.Close() })
	if err := GiveSignIns(context.Background(), host, map[string]string{"A": "b"}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("a channel that closed: %v", err)
	}
	// A stored value that is no sign-in is not sent at all.
	host, guest = net.Pipe()
	defer guest.Close()
	if err := GiveSignIns(context.Background(), host, map[string]string{"A": "two\nlines"}); err == nil || strings.Contains(err.Error(), "two") {
		t.Fatalf("a value of two lines: %v", err)
	}
}

func TestTheGuestRefusesWhatIsNotSignIns(t *testing.T) {
	many := "{"
	for i := range 17 {
		many += fmt.Sprintf(`"N%d":"v",`, i)
	}
	many = strings.TrimSuffix(many, ",") + "}"
	wrap := func(json string) string {
		return "reet-signins " + base64.StdEncoding.EncodeToString([]byte(json)) + "\n"
	}
	for name, answer := range map[string]string{
		"not base64":        "reet-signins !!!\n",
		"not an object":     wrap(`["hidden-value"]`),
		"a lower-case name": wrap(`{"path":"hidden-value"}`),
		"two lines":         wrap(`{"A":"hidden-value\nmore"}`),
		"seventeen":         many,
		"a number":          wrap(`{"A":7}`),
	} {
		if name == "seventeen" {
			answer = wrap(many)
		}
		host, guest := net.Pipe()
		var said heard
		go func() {
			r := bufio.NewReader(host)
			if _, err := r.ReadString('\n'); err != nil { // the question
				return
			}
			host.Write([]byte(answer))
			said.listen(r)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		got, err := takeSignIns(ctx, guest)
		cancel()
		if err == nil || got != nil || strings.Contains(err.Error(), "hidden-value") || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("%s: %v, %d values", name, err, len(got))
		}
		time.Sleep(20 * time.Millisecond)
		if strings.Contains(said.String(), "ok") {
			t.Fatalf("%s: the guest said it has what it refused", name)
		}
		host.Close()
		guest.Close()
	}
}

func TestTheGuestGivesUpWhenNothingComes(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	var asked heard
	go asked.listen(host)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	got, err := takeSignIns(ctx, guest)
	if !errors.Is(err, context.DeadlineExceeded) || got != nil || time.Since(began) > time.Second {
		t.Fatalf("TakeSignIns: %v, %v, after %s", got, err, time.Since(began))
	}
	if !strings.HasPrefix(asked.String(), "reet-signins?\n") {
		t.Fatalf("the guest never asked: %q", asked.String())
	}
}

func TestValidSignIn(t *testing.T) {
	long := strings.Repeat("v", 8192)
	for _, ok := range [][2]string{{"A", "v"}, {"GH_TOKEN", "ghp_x"}, {"A1_B", "with spaces, $ and = and ü"}, {"N" + strings.Repeat("A", 63), long}} {
		if err := ValidSignIn(ok[0], ok[1]); err != nil {
			t.Errorf("%s refused: %v", ok[0], err)
		}
	}
	for _, bad := range [][2]string{
		{"", "v"}, {"a", "v"}, {"1A", "v"}, {"A-B", "v"}, {"A B", "v"}, {"_A", "v"}, {"N" + strings.Repeat("A", 64), "v"},
		{"A", ""}, {"A", "hidden\nvalue"}, {"A", "hidden\x00value"}, {"A", "hidden\tvalue"}, {"A", "hidden\x7fvalue"},
		{"A", long + "v"}, {"A", "hidden\xffvalue"},
	} {
		err := ValidSignIn(bad[0], bad[1])
		if err == nil {
			t.Errorf("%q with a value of %d bytes was accepted", bad[0], len(bad[1]))
		} else if strings.Contains(err.Error(), "hidden") {
			t.Errorf("the refusal repeats the value: %v", err)
		}
	}
}

// port stands in for a guest's end of its channel, which is no socket: while
// no host is connected it reads as empty at once, and a write waits for one.
type port struct {
	net.Conn
	connected, gone chan struct{}
}

func (p *port) Read(b []byte) (int, error) {
	select {
	case <-p.connected:
		return p.Conn.Read(b)
	default:
		return 0, io.EOF
	}
}

func (p *port) Write(b []byte) (int, error) {
	select {
	case <-p.connected:
		return p.Conn.Write(b)
	case <-p.gone:
		return 0, io.ErrClosedPipe
	}
}

func (p *port) Close() error {
	select {
	case <-p.gone:
	default:
		close(p.gone)
	}
	return p.Conn.Close()
}

func TestTheGuestWaitsForAHostThatHasNotConnectedYet(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	p := &port{Conn: guest, connected: make(chan struct{}), gone: make(chan struct{})}
	want := map[string]string{"A_KEY": "a value"}
	gave := make(chan error, 1)
	go func() {
		time.Sleep(700 * time.Millisecond) // a start connects a moment after the guest first reads
		close(p.connected)
		gave <- GiveSignIns(context.Background(), host, want)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := takeSignIns(ctx, p)
	if err != nil || len(got) != 1 || got["A_KEY"] != "a value" {
		t.Fatalf("TakeSignIns before its host connected: %d values, %v", len(got), err)
	}
	if err := <-gave; err != nil {
		t.Fatal(err)
	}
}

func TestTheGuestGivesUpOnAHostThatNeverConnects(t *testing.T) {
	_, guest := net.Pipe()
	p := &port{Conn: guest, connected: make(chan struct{}), gone: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	got, err := takeSignIns(ctx, p)
	if !errors.Is(err, context.DeadlineExceeded) || got != nil || time.Since(began) < 250*time.Millisecond || time.Since(began) > 2*time.Second {
		t.Fatalf("TakeSignIns with no host: %v, %v, after %s", got, err, time.Since(began))
	}
}

// A guest that asked twice before the first answer reached it reads one
// answer and says it has it. The host must hear that, not sit writing a
// second answer that nobody reads.
func TestTheHostHearsTheGuestWhileItAnswersASecondQuestion(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	gave := make(chan error, 1)
	go func() { gave <- GiveSignIns(ctx, host, map[string]string{"A_KEY": "a value"}) }()
	if _, err := io.WriteString(guest, signInAsk+"\n"+signInAsk+"\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReaderSize(guest, hostLine).ReadSlice('\n'); err != nil {
		t.Fatal(err)
	}
	guest.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(guest, signInHave+"\n"); err != nil {
		t.Fatalf("the guest could not say it has its sign-ins: %v", err)
	}
	if err := <-gave; err != nil {
		t.Fatalf("GiveSignIns: %v", err)
	}
}

// The authority a fenced VM is handed, and the scopes of a Claude sign-in made on the machine, are reet's own values,
// so a machine with every sign-in it may have still starts fenced.
func TestTheAuthorityDoesNotCountAsASignIn(t *testing.T) {
	values := map[string]string{"REET_EGRESS_CA": "cert", "REET_CLAUDE_SCOPES": "user:inference user:profile"}
	for i := range MaxSignIns {
		values[fmt.Sprintf("KEY_%d", i)] = "value"
	}
	if err := validSignIns(values); err != nil {
		t.Fatalf("%d sign-ins and the authority: %v", MaxSignIns, err)
	}
	values["ONE_MORE"] = "value"
	if err := validSignIns(values); err == nil {
		t.Fatal("one sign-in too many was taken")
	}
}

// takeSignIns is a whole guest's end: it takes its sign-ins and says it has them.
func takeSignIns(ctx context.Context, channel io.ReadWriter) (map[string]string, error) {
	values, err := TakeSignIns(ctx, channel)
	if err == nil {
		err = SaySignInsKept(ctx, channel)
	}
	return values, err
}
