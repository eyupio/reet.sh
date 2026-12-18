package vmegress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
)

// Config is what the agent hands the egress process over a pipe. It holds real keys: never log it or quote it.
type Config struct {
	Rules  Rules
	CAs    []CA
	Listed []string
}

// RunHost reads the config, closes it, and serves each connection on the unix socket with a Proxy until ctx ends.
func RunHost(ctx context.Context, socket string, config io.Reader, log io.Writer) error {
	return runHost(ctx, socket, config, log, nil)
}

// runHost is RunHost with tune applied to the proxy, so tests can stand in for the network.
func runHost(ctx context.Context, socket string, config io.Reader, log io.Writer, tune func(*Proxy)) error {
	raw, err := io.ReadAll(config)
	if c, ok := config.(io.Closer); ok {
		c.Close()
	}
	var cfg Config
	// The input holds real keys, so neither error says anything of it.
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		return errors.New("the egress configuration could not be read")
	}
	listed := make([]netip.Addr, 0, len(cfg.Listed))
	for _, s := range cfg.Listed {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return errors.New("the listed address " + s + " is not an address")
		}
		listed = append(listed, a)
	}
	p := &Proxy{Rules: cfg.Rules, CAs: cfg.CAs, Dial: Dialer{Listed: listed}.Dial, Log: log}
	if tune != nil {
		tune(p)
	}
	os.Remove(socket)
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer os.Remove(socket)
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	if err := os.Chmod(socket, 0o600); err != nil {
		l.Close()
		return err
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := l.Accept()
		if err != nil {
			l.Close()
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func() { defer wg.Done(); p.ServeConn(ctx, c) }()
	}
}

const logCap = 1 << 20

type cappedLog struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

// OpenLog appends to the file at path. A write that would take it past 1 MiB first drops the oldest half.
func OpenLog(path string) (io.WriteCloser, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &cappedLog{path: path, f: f, size: fi.Size()}, nil
}

func (l *cappedLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size+int64(len(b)) > logCap {
		if err := l.halve(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(b)
	l.size += int64(n)
	return n, err
}

// halve keeps the newest half of the file, starting at a line.
func (l *cappedLog) halve() error {
	old, err := os.ReadFile(l.path)
	if err != nil {
		return err
	}
	keep := old[max(len(old)-logCap/2, 0):]
	if i := bytes.IndexByte(keep, '\n'); i >= 0 {
		keep = keep[i+1:]
	}
	if err := l.f.Truncate(0); err != nil {
		return err
	}
	n, err := l.f.Write(keep) // O_APPEND writes at the new end
	l.size = int64(n)
	return err
}

func (l *cappedLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.f.Close()
}
