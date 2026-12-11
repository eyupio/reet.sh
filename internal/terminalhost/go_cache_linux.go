package terminalhost

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Resolve the connector account's Go environment without executing Go or
// reading project files. A different login shell may use another cache.
func goCachePaths(home string, env func(string) string) (build, modules string) {
	cfg := map[string]string{}
	cfgFile := env("GOENV")
	userDir := func(key, suffix string) string {
		if value := env(key); filepath.IsAbs(value) {
			return value
		}
		return filepath.Join(home, suffix)
	}
	if cfgFile == "" {
		cfgFile = filepath.Join(userDir("XDG_CONFIG_HOME", ".config"), "go", "env")
	}
	if filepath.IsAbs(cfgFile) {
		if info, err := os.Lstat(cfgFile); err == nil && info.Mode().IsRegular() && info.Size() <= 64<<10 {
			if file, err := os.Open(cfgFile); err == nil {
				defer file.Close()
				actual, statErr := file.Stat()
				if statErr != nil || !os.SameFile(info, actual) {
					return "external", "external"
				}
				scanner := bufio.NewScanner(io.LimitReader(file, 64<<10))
				for scanner.Scan() {
					key, value, ok := strings.Cut(scanner.Text(), "=")
					if ok && (key == "GOCACHE" || key == "GOMODCACHE" || key == "GOPATH" || key == "GOCACHEPROG") {
						cfg[key] = value
					}
				}
			}
		}
	}
	value := func(key string) string {
		if v := env(key); v != "" {
			return v
		}
		return cfg[key]
	}
	build = value("GOCACHE")
	if build == "" {
		build = filepath.Join(userDir("XDG_CACHE_HOME", ".cache"), "go-build")
	}
	if value("GOCACHEPROG") != "" {
		build = "external"
	}
	modules = value("GOMODCACHE")
	if modules == "" {
		goPath := filepath.SplitList(value("GOPATH"))
		root := filepath.Join(home, "go")
		if len(goPath) > 0 && filepath.IsAbs(goPath[0]) {
			root = goPath[0]
		}
		modules = filepath.Join(root, "pkg", "mod")
	}
	return build, modules
}

const maxGoCacheEntries = 40000

func ObserveGoCaches(ctx context.Context, home string) []terminalproto.GoCacheReading {
	build, modules := goCachePaths(home, os.Getenv)
	return []terminalproto.GoCacheReading{
		measureGoCache(ctx, home, "build", build, maxGoCacheEntries),
		measureGoCache(ctx, home, "modules", modules, maxGoCacheEntries),
	}
}

func measureGoCache(ctx context.Context, home, kind, path string, limit int) terminalproto.GoCacheReading {
	row := terminalproto.GoCacheReading{Kind: kind, State: "unavailable"}
	if path == "off" {
		row.State = "disabled"
		return row
	}
	if !filepath.IsAbs(path) || len(path) > 1024 || !utf8.ValidString(path) || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return row
	}
	path = filepath.Clean(path)
	// Don't walk a whole home or volume even if a misconfigured environment
	// points there. Only a recognisable Go cache is measured.
	if path == "/" || path == filepath.Clean(home) {
		return row
	}
	row.Path = path
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		row.State = "missing"
		return row
	}
	if err != nil || !info.IsDir() {
		return row
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return row
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return row
	}
	if !recogniseGoCache(root, kind) {
		return row
	}
	scanCtx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	size, complete := measureCacheTree(scanCtx, root, limit)
	row.State = "measured"
	if !complete {
		row.State = "partial"
	}
	row.Bytes = &size
	return row
}

func recogniseGoCache(root *os.Root, kind string) bool {
	if kind == "modules" {
		for _, path := range []string{"cache", "cache/download"} {
			info, err := root.Lstat(path)
			if err != nil || !info.IsDir() {
				return false
			}
		}
		return true
	}
	info, err := root.Lstat("README")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return false
	}
	file, err := root.Open("README")
	if err != nil {
		return false
	}
	defer file.Close()
	got, err := file.Stat()
	if err != nil || !os.SameFile(info, got) {
		return false
	}
	first, _ := bufio.NewReader(io.LimitReader(file, 4096)).ReadString('\n')
	return strings.Contains(first, "cached build artifacts from the Go build system")
}

// Names and directory contents never leave the machine. Skip symlinks and use
// a bounded walk; partial totals are explicitly lower bounds.
func measureCacheTree(ctx context.Context, root *os.Root, limit int) (int64, bool) {
	var size int64
	complete := true
	dirs := []string{"."}
	for len(dirs) > 0 {
		if ctx.Err() != nil || limit <= 0 {
			return size, false
		}
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() {
			complete = false
			continue
		}
		file, err := root.Open(dir)
		if err != nil {
			complete = false
			continue
		}
		actual, err := file.Stat()
		if err != nil || !os.SameFile(info, actual) {
			file.Close()
			complete = false
			continue
		}
		for {
			entries, err := file.ReadDir(128)
			for _, entry := range entries {
				if ctx.Err() != nil || limit <= 0 {
					file.Close()
					return size, false
				}
				limit--
				path := filepath.Join(dir, entry.Name())
				entryInfo, err := root.Lstat(path)
				if err != nil {
					complete = false
					continue
				}
				switch {
				case entryInfo.IsDir():
					if len(dirs) >= 2048 {
						file.Close()
						return size, false
					}
					dirs = append(dirs, path)
				case entryInfo.Mode().IsRegular():
					if entryInfo.Size() > terminalproto.MaxCounter-size {
						file.Close()
						return size, false
					}
					size += entryInfo.Size()
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					complete = false
				}
				break
			}
		}
		file.Close()
	}
	return size, complete
}
