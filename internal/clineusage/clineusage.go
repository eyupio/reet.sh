// Package clineusage reads Cline's on-disk task history: the VS Code, Cursor
// and VSCodium extension task folders and the CLI's session manifests. It
// reports token totals per UTC day and per model. Cline's stored cost is not
// read: reet has no reliable price to check it against.
package clineusage

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// UnknownModel groups requests whose model Cline did not record, or recorded
// more than one of for a single task.
const UnknownModel = "Unknown model"

// Totals are disjoint token buckets. Total is input plus output, as the Usage
// page counts tokens; cache reads and writes are shown beside it, not added in.
type Totals struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheWrite int64 `json:"cacheWrite"`
	CacheRead  int64 `json:"cacheRead"`
	Total      int64 `json:"total"`
}

func (t *Totals) add(input, output, cacheWrite, cacheRead int64) {
	t.Input += input
	t.Output += output
	t.CacheWrite += cacheWrite
	t.CacheRead += cacheRead
	t.Total += input + output
}

// Day is one UTC calendar day with usage.
type Day struct {
	Date string `json:"date"`
	Totals
}

// Model is one model label with usage.
type Model struct {
	Model string `json:"model"`
	Totals
}

// Report is everything the page draws. Skipped counts records that could not be
// counted: with a period, the ones dated in it plus those with no date, which
// belong to every period.
type Report struct {
	Directories []string `json:"directories"`
	Tasks       int      `json:"tasks"`
	Skipped     int      `json:"skipped"`
	From        string   `json:"from,omitempty"`
	To          string   `json:"to,omitempty"`
	Totals      Totals   `json:"totals"`
	Days        []Day    `json:"days"`
	Models      []Model  `json:"models"`
}

// Read discovers Cline's storage on this machine and reads it.
func Read() Report { return Collect(Discover()) }

// Discover lists the storage roots to read, in a stable order. CLINE_DATA_DIR
// replaces every default. Otherwise the editor extension folders are read
// beside the CLI's data folder (CLINE_DIR/data, or ~/.cline/data).
func Discover() []string { return discover(os.Getenv("HOME"), os.Getenv) }

func discover(home string, getenv func(string) string) []string {
	if dir := strings.TrimSpace(getenv("CLINE_DATA_DIR")); dir != "" {
		return dedupe([]string{dir})
	}
	var roots []string
	configHome := strings.TrimSpace(getenv("XDG_CONFIG_HOME"))
	if configHome == "" && home != "" {
		configHome = filepath.Join(home, ".config")
	}
	for _, name := range []string{"Code", "Cursor", "VSCodium"} {
		if configHome != "" {
			roots = append(roots, filepath.Join(configHome, name, "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"))
		}
		if runtime.GOOS == "darwin" && home != "" {
			roots = append(roots, filepath.Join(home, "Library", "Application Support", name, "User", "globalStorage", "saoudrizwan.claude-dev", "tasks"))
		}
	}
	clineDir := strings.TrimSpace(getenv("CLINE_DIR"))
	if clineDir == "" && home != "" {
		clineDir = filepath.Join(home, ".cline")
	}
	if clineDir != "" {
		roots = append(roots, filepath.Join(clineDir, "data"))
	}
	return dedupe(roots)
}

// dedupe keeps the first spelling of each real folder.
func dedupe(paths []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		cleaned := filepath.Clean(p)
		key := cleaned
		if abs, err := filepath.Abs(cleaned); err == nil {
			cleaned = abs
			key = abs
		}
		if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
			key = resolved
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, cleaned)
	}
	return out
}

// Collect reads the given roots. A missing or unreadable root is skipped
// quietly; a malformed file beside a healthy task still leaves the task
// counted and adds one to Skipped.
func Collect(roots []string) Report {
	return CollectRange(roots, 0, 0, time.UTC)
}

// CollectRange applies the selected calendar interval before adding events.
func CollectRange(roots []string, from, to int64, zone *time.Location) Report {
	c := &collector{from: from, to: to, zone: zone, days: map[string]*Totals{}, models: map[string]*Totals{}}
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		c.report.Directories = append(c.report.Directories, root)
		c.collectExtension(root)
		c.collectCLI(filepath.Join(root, "sessions"))
	}
	c.finish()
	return c.report
}

type collector struct {
	from, to int64
	zone     *time.Location
	report   Report
	days     map[string]*Totals
	models   map[string]*Totals
}

func (c *collector) add(at int64, model string, input, output, cacheWrite, cacheRead int64) bool {
	if at <= 0 || (c.to > 0 && (at < c.from || at >= c.to)) {
		return false
	}
	day := time.UnixMilli(at).In(c.zone).Format("2006-01-02")
	if model == "" {
		model = UnknownModel
	}
	d := c.days[day]
	if d == nil {
		d = &Totals{}
		c.days[day] = d
	}
	d.add(input, output, cacheWrite, cacheRead)
	m := c.models[model]
	if m == nil {
		m = &Totals{}
		c.models[model] = m
	}
	m.add(input, output, cacheWrite, cacheRead)
	c.report.Totals.add(input, output, cacheWrite, cacheRead)
	return true
}

// skip counts a record that could not be read and has no date, so it belongs to every period.
func (c *collector) skip() { c.report.Skipped++ }

// skipAt counts a skipped record that has a date only when the date is in the selected period.
func (c *collector) skipAt(at int64) {
	if at > 0 && c.to > 0 && (at < c.from || at >= c.to) {
		return
	}
	c.skip()
}

func (c *collector) finish() {
	dates := make([]string, 0, len(c.days))
	for date := range c.days {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	c.report.Days = make([]Day, 0, len(dates))
	for _, date := range dates {
		c.report.Days = append(c.report.Days, Day{Date: date, Totals: *c.days[date]})
	}
	if len(dates) > 0 {
		c.report.From = dates[0]
		c.report.To = dates[len(dates)-1]
	}
	c.report.Models = make([]Model, 0, len(c.models))
	for model, totals := range c.models {
		c.report.Models = append(c.report.Models, Model{Model: model, Totals: *totals})
	}
	sort.Slice(c.report.Models, func(i, j int) bool {
		if c.report.Models[i].Total != c.report.Models[j].Total {
			return c.report.Models[i].Total > c.report.Models[j].Total
		}
		return c.report.Models[i].Model < c.report.Models[j].Model
	})
}

func millisFromISO(value string) int64 {
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return 0
	}
	return at.UnixMilli()
}

func intCounter(p *float64) int64 {
	if p == nil {
		return 0
	}
	if *p < 0 {
		return 0
	}
	return int64(*p + 0.5)
}
