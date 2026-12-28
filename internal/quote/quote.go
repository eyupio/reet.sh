// Package quote writes a value into a shell command or a service file, so that each boundary has one copy to get right.
package quote

import (
	"strconv"
	"strings"
)

// Shell is s as one word for a POSIX shell: single quotes protect everything but a single quote, which is closed,
// escaped and reopened.
func Shell(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Systemd is s as one argument of a unit file's ExecStart, where % and $ mean something of their own.
func Systemd(s string) string {
	return strconv.Quote(strings.NewReplacer("%", "%%", "$", "$$").Replace(s))
}

// XML is s as text or an attribute of an XML file, such as a launchd plist.
func XML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}
