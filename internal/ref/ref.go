// Package ref parses skills.sh references into stable skill ids.
package ref

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Ref identifies one skill listed on skills.sh.
type Ref struct {
	ID, Source, Slug, SourceType, URL string
}

const base = "https://www.skills.sh/"

// Parse accepts a skills.sh URL, a bare slug, or an npx skills add command.
func Parse(input string) (Ref, error) { return ParseAt(input, "") }

// ParseAt also accepts skill URLs hosted on the current instance.
func ParseAt(input, host string) (Ref, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return Ref{}, errors.New("empty input")
	}
	if fields := strings.Fields(s); fields[0] == "npx" {
		return parseInstallCommand(fields, host)
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return Ref{}, errors.New("expected a skills.sh URL, slug, or npx skills add command")
	}
	var path string
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return Ref{}, errors.New("invalid URL")
		}
		if hosted, ok := hostedURL(u, host); ok {
			return hosted, nil
		}
		if h := strings.ToLower(u.Hostname()); h != "skills.sh" && h != "www.skills.sh" {
			return Ref{}, errors.New("not a skills.sh URL")
		}
		path = u.Path
	} else {
		path = s
		for _, p := range []string{"www.skills.sh/", "skills.sh/"} {
			if strings.HasPrefix(strings.ToLower(path), p) {
				path = path[len(p):]
				break
			}
		}
		if i := strings.IndexAny(path, "?#"); i >= 0 {
			path = path[:i]
		}
	}
	var parts []string
	for _, p := range strings.Split(path, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	// The id of a skill hosted on another reet, so that an id kept in the library or a backup parses back to its skill.
	if len(parts) == 4 && parts[2] == parts[3] {
		if r, ok := reetSkill(parts[0], parts[1], parts[2]); ok {
			return r, nil
		}
	}
	switch {
	case len(parts) >= 3 && parts[0] == "site":
		return wellKnown(parts[1], parts[2]), nil
	case len(parts) >= 3:
		src := parts[0] + "/" + parts[1]
		id := src + "/" + parts[2]
		return Ref{ID: id, Source: src, Slug: parts[2], SourceType: "github", URL: base + id}, nil
	case len(parts) == 2 && strings.Contains(parts[0], "."):
		return wellKnown(parts[0], parts[1]), nil
	}
	return Ref{}, errors.New("expected owner/repo/skill or domain/skill")
}

// ParseListEntry reads the address of one skill in a list from another reet. Whatever Parse accepts is
// read as Parse does; otherwise an https address of a skill hosted on another reet, https://host/user/slug,
// becomes a well-known source with a path. Nothing else is accepted, so a list cannot make a ref of any other shape.
func ParseListEntry(raw string) (Ref, error) {
	if r, err := Parse(raw); err == nil {
		return r, nil
	}
	invalid := errors.New("expected a skills.sh URL or the https address of a skill hosted on another reet")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return Ref{}, invalid
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 2 {
		if r, ok := reetSkill(u.Host, parts[0], parts[1]); ok {
			return r, nil
		}
	}
	return Ref{}, invalid
}

// reetHost is a DNS name of at least two labels, with an optional port.
var reetHost = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(:[0-9]{1,5})?$`)

// reetSkill is a skill hosted on another reet: a well-known source with a path, whose files are listed at
// https://host/user/slug/.well-known/agent-skills/. Its id has four parts and a dotted first one. A GitHub id
// has three parts and a hosted one starts "hosted", so ids of the three kinds never meet.
func reetSkill(host, user, slug string) (Ref, bool) {
	host = strings.TrimSuffix(strings.ToLower(host), ":443") // https://host and https://host:443 are one address
	switch host {
	case "github.com", "skills.sh", "www.skills.sh":
		return Ref{}, false // addresses Parse already owns
	}
	if !reetHost.MatchString(host) || !commandPart.MatchString(user) || !commandPart.MatchString(slug) {
		return Ref{}, false
	}
	source := host + "/" + user + "/" + slug
	return Ref{ID: source + "/" + slug, Source: source, Slug: slug, SourceType: "well-known", URL: "https://" + source}, true
}

// skillsPackage is the skills CLI named with a version or tag, as in the pinned
// commands reet copies out and in "skills@latest".
var skillsPackage = regexp.MustCompile(`^skills@[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

var commandPart = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9._-]*$`)

// parseInstallCommand reads arguments only; pasted commands are never executed.
func parseInstallCommand(args []string, host string) (Ref, error) {
	invalid := errors.New("expected npx skills add <hosted skill URL> or npx skills add <GitHub URL or owner/repo> --skill <skill-name>")
	// Sources and skill names cannot contain spaces, so quoted arguments can be
	// handled without interpreting shell substitutions or escape sequences.
	wasQuoted := make([]bool, len(args))
	for i, arg := range args {
		quoted := len(arg) >= 2 && (arg[0] == '\'' || arg[0] == '"')
		if quoted && arg[len(arg)-1] == arg[0] {
			args[i] = arg[1 : len(arg)-1]
			wasQuoted[i] = true
		}
	}
	args, wasQuoted = args[1:], wasQuoted[1:]
	yes := len(args) > 0 && (args[0] == "-y" || args[0] == "--yes")
	if yes {
		args, wasQuoted = args[1:], wasQuoted[1:]
	}
	valid := len(args) >= 3 && (args[0] == "skills" || skillsPackage.MatchString(args[0])) &&
		args[1] == "add"
	if !valid {
		return Ref{}, invalid
	}
	source := args[2]
	var slug string
	for i := 3; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-g" || arg == "--global" || arg == "-y" || arg == "--yes":
		case arg == "--skill" && slug == "" && i+1 < len(args):
			i++
			slug = args[i]
			// The command reet copies out gives the slug and then the skill's
			// own name in quotes, because the skills CLI matches on the name.
			// Only the slug identifies the skill here, so one quoted value
			// after it is read past. Anything unquoted is still refused.
			if i+1 < len(args) && wasQuoted[i+1] {
				i++
			} else if i+1 < len(args) && (args[i+1][0] == '\'' || args[i+1][0] == '"') {
				quote, end := args[i+1][:1], i+2
				for end < len(args) && !strings.HasSuffix(args[end], quote) {
					end++
				}
				if end == len(args) {
					return Ref{}, invalid
				}
				i = end
			}
		case strings.HasPrefix(arg, "--skill=") && slug == "":
			slug = strings.TrimPrefix(arg, "--skill=")
		default:
			return Ref{}, invalid
		}
	}
	if u, err := url.Parse(source); err == nil {
		if hosted, ok := hostedURL(u, host); ok {
			if slug != "" && slug != hosted.Slug {
				return Ref{}, invalid
			}
			return hosted, nil
		}
	}
	if !commandPart.MatchString(slug) {
		return Ref{}, invalid
	}
	if strings.Contains(source, "://") {
		u, err := url.Parse(source)
		invalidURL := err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") ||
			u.User != nil || u.RawQuery != "" || u.Fragment != ""
		if invalidURL {
			return Ref{}, invalid
		}
		source = strings.TrimPrefix(u.Path, "/")
	}
	source = strings.TrimSuffix(strings.TrimSuffix(source, "/"), ".git")
	parts := strings.Split(source, "/")
	validParts := len(parts) == 2 && commandPart.MatchString(parts[0]) && commandPart.MatchString(parts[1])
	if !validParts {
		return Ref{}, invalid
	}
	id := source + "/" + slug
	return Ref{ID: id, Source: source, Slug: slug, SourceType: "github", URL: base + id}, nil
}

func wellKnown(domain, slug string) Ref {
	id := domain + "/" + slug
	return Ref{ID: id, Source: domain, Slug: slug, SourceType: "well-known", URL: base + "site/" + id}
}

func hostedURL(u *url.URL, host string) (Ref, bool) {
	valid := host != "" && strings.EqualFold(u.Host, host) &&
		(u.Scheme == "https" || u.Scheme == "http") && u.User == nil &&
		u.RawQuery == "" && u.Fragment == ""
	if !valid {
		return Ref{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	validParts := len(parts) == 2 && commandPart.MatchString(parts[0]) && commandPart.MatchString(parts[1])
	if !validParts {
		return Ref{}, false
	}
	source := strings.ToLower(u.Host) + "/" + parts[0]
	id := "hosted/" + source + "/" + parts[1]
	return Ref{ID: id, Source: source, Slug: parts[1], SourceType: "hosted", URL: u.Scheme + "://" + source + "/" + parts[1]}, true
}
