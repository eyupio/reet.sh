package vmhost

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// served runs the host's end, and gives what it returned.
func served(t *testing.T, host net.Conn, values map[string]string, enrol func() (Enrolment, error)) func() Served {
	t.Helper()
	type result struct {
		s   Served
		err error
	}
	done := make(chan result, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	go func() {
		s, err := Serve(ctx, host, values, enrol)
		done <- result{s, err}
	}()
	return func() Served {
		t.Helper()
		r := <-done
		if r.err != nil {
			t.Fatalf("the host's end: %v", r.err)
		}
		return r.s
	}
}

func TestAVMIsHandedItsEnrolmentOnce(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	var asked atomic.Int32
	release := make(chan struct{})
	result := served(t, host, map[string]string{"A_KEY": "hidden"}, func() (Enrolment, error) {
		asked.Add(1)
		<-release // the controller takes its time, and the guest keeps asking
		return Enrolment{Server: "https://reet.example", Code: "the-code", AllowApply: true, YoloOff: true}, nil
	})
	go func() { // a pipe's write waits for its reader, and the host is busy asking
		for range 3 {
			fmt.Fprintln(guest, enrolAsk)
		}
	}()
	within(t, 2*time.Second, "the host asking for an enrolment", func() bool { return asked.Load() == 1 })
	close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := TakeEnrolment(ctx, guest)
	if err != nil || got == nil || *got != (Enrolment{Server: "https://reet.example", Code: "the-code", AllowApply: true, YoloOff: true}) {
		t.Fatalf("the guest took %+v, %v", got, err)
	}
	if err := SayEnrolled(guest, true); err != nil {
		t.Fatal(err)
	}
	if values, err := TakeSignIns(ctx, guest); err != nil || values["A_KEY"] != "hidden" {
		t.Fatalf("sign-ins after the enrolment: %d, %v", len(values), err)
	}
	if s := result(); !s.Asked || !s.Enrolled || s.Refused != nil {
		t.Fatalf("served: %+v", s)
	}
	if n := asked.Load(); n != 1 {
		t.Fatalf("the controller was asked %d times", n)
	}
}

func TestAHostWithNoEnrolmentSaysNo(t *testing.T) {
	refused := errors.New("refused")
	for name, enrol := range map[string]func() (Enrolment, error){
		"none":    nil,
		"refused": func() (Enrolment, error) { return Enrolment{Code: "never-sent"}, refused },
	} {
		t.Run(name, func(t *testing.T) {
			host, guest := net.Pipe()
			defer host.Close()
			defer guest.Close()
			result := served(t, host, nil, enrol)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if got, err := TakeEnrolment(ctx, guest); got != nil || err != nil {
				t.Fatalf("the guest took %+v, %v", got, err)
			}
			if values, err := TakeSignIns(ctx, guest); err != nil || values == nil || len(values) != 0 {
				t.Fatalf("sign-ins from a host with none: %v, %v", values, err)
			}
			s := result()
			if !s.Asked || s.Enrolled || (enrol != nil) != errors.Is(s.Refused, refused) {
				t.Fatalf("served: %+v", s)
			}
		})
	}
}

func TestAGuestThatNeverAsksToEnrolIsServedItsSignIns(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	var asked atomic.Int32
	result := served(t, host, map[string]string{"A_KEY": "hidden"}, func() (Enrolment, error) {
		asked.Add(1)
		return Enrolment{Server: "https://reet.example", Code: "the-code"}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if values, err := TakeSignIns(ctx, guest); err != nil || values["A_KEY"] != "hidden" {
		t.Fatalf("sign-ins: %d, %v", len(values), err)
	}
	if s := result(); s != (Served{}) || asked.Load() != 0 {
		t.Fatalf("served %+v, the controller asked %d times", s, asked.Load())
	}
}

// What a guest says of itself is not taken as true, and nothing but the
// exact question is answered.
func TestAGuestsOwnWordsAreNotActedOn(t *testing.T) {
	host, guest := net.Pipe()
	defer host.Close()
	defer guest.Close()
	var asked atomic.Int32
	result := served(t, host, nil, func() (Enrolment, error) {
		asked.Add(1)
		return Enrolment{Server: "https://reet.example", Code: "the-code"}, nil
	})
	said := make(chan string, 8)
	go func() {
		r := bufio.NewReader(guest)
		for {
			text, err := r.ReadString('\n')
			if err != nil {
				close(said)
				return
			}
			said <- strings.TrimSpace(text)
		}
	}()
	for _, text := range []string{enrolOK, enrolAnswer + "anything", enrolAsk + " now", strings.Repeat("x", 300), enrolAsk + strings.Repeat("?", 300), signInAsk} {
		if _, err := fmt.Fprintln(guest, text); err != nil {
			t.Fatal(err)
		}
	}
	if answer := <-said; !strings.HasPrefix(answer, signInAnswer) {
		t.Fatalf("the first thing the host said was not the sign-ins: %.20q", answer)
	}
	if _, err := fmt.Fprintln(guest, signInHave); err != nil {
		t.Fatal(err)
	}
	if s := result(); s != (Served{}) || asked.Load() != 0 {
		t.Fatalf("served %+v, the controller asked %d times", s, asked.Load())
	}
}

func TestAnEnrolmentWithoutAServerOrCodeIsRefused(t *testing.T) {
	for _, e := range []Enrolment{{Code: "the-code"}, {Server: "https://reet.example"}} {
		// The host does not hand it over,
		host, guest := net.Pipe()
		result := served(t, host, nil, func() (Enrolment, error) { return e, nil })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if got, err := TakeEnrolment(ctx, guest); got != nil || err != nil {
			t.Fatalf("%+v: the guest took %+v, %v", e, got, err)
		}
		fmt.Fprintln(guest, signInHave)
		if s := result(); !s.Asked || s.Refused == nil || s.Enrolled {
			t.Fatalf("%+v: served %+v", e, s)
		}
		host.Close()
		guest.Close()
		// and a guest sent one does not take it, nor repeat it.
		host, guest = net.Pipe()
		text, err := wrapped(e)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			bufio.NewReader(host).ReadString('\n')
			fmt.Fprint(host, enrolAnswer+text)
		}()
		got, err := TakeEnrolment(ctx, guest)
		cancel()
		host.Close()
		guest.Close()
		if got != nil || err == nil || strings.Contains(err.Error(), "the-code") || strings.Contains(err.Error(), "reet.example") {
			t.Fatalf("%+v: took %+v, %v", e, got, err)
		}
	}
}
