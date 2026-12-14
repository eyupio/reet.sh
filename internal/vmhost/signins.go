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
	"regexp"
	"strings"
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
	// What a guest sends is no more than a short line, and what a host
	// sends no more than every value at its largest, wrapped.
	guestLine = 256
	hostLine  = 512 << 10
)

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
	if len(values) > MaxSignIns {
		return fmt.Errorf("a machine hands its VMs at most %d sign-ins, not %d", MaxSignIns, len(values))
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

// GiveSignIns is the host's end. It answers the guest's question with the
// values, as often as it is asked, and returns once the guest says it has
// them. Nothing else a guest sends is acted on, and nothing is sent to a
// guest that has not asked.
func GiveSignIns(ctx context.Context, channel io.ReadWriter, values map[string]string) error {
	if err := validSignIns(values); err != nil {
		return err
	}
	var plain bytes.Buffer
	encode := json.NewEncoder(&plain)
	encode.SetEscapeHTML(false) // or a value of < and & would be six times its size
	if err := encode.Encode(values); err != nil {
		return err
	}
	answer := signInAnswer + base64.StdEncoding.EncodeToString(bytes.TrimSpace(plain.Bytes())) + "\n"
	// Answers are written apart from the reading: a guest that asked twice reads
	// one answer and says so, and that must be heard while a second is unread.
	// asked is never closed: the reading can outlive this call by a moment.
	asked, over := make(chan struct{}, 1), make(chan struct{})
	defer close(over)
	go func() {
		for {
			select {
			case <-over:
				return
			case <-asked:
				if _, err := io.WriteString(channel, answer); err != nil {
					return
				}
			}
		}
	}()
	_, err := until(ctx, channel, func() (struct{}, error) {
		r := bufio.NewReaderSize(channel, guestLine)
		for {
			text, ok, err := line(r)
			if err != nil {
				return struct{}{}, io.ErrUnexpectedEOF
			}
			switch {
			case !ok:
			case text == signInAsk:
				select {
				case asked <- struct{}{}:
				default: // one answer is already owed
				}
			case text == signInHave:
				return struct{}{}, nil
			}
		}
	})
	return err
}

// TakeSignIns is the guest's end. It asks once a second until the host
// answers, checks what came as the host checks what it stores, and says it
// has them.
func TakeSignIns(ctx context.Context, channel io.ReadWriter) (map[string]string, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		for {
			if _, err := io.WriteString(channel, signInAsk+"\n"); err != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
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
			if _, err := io.WriteString(channel, signInHave+"\n"); err != nil {
				return nil, err
			}
			return values, nil
		}
	})
}
