package skillfetch

// Reading a list published by another reet. The other server is untrusted, so
// only a list's name, description and each skill's name and url are read, every
// ref is rebuilt from the url alone, and what is returned is bounded plain text.

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/eyupio/reet.sh/internal/ref"
)

// MaxListSkills is the most skills one list read returns. A list over it is refused, not cut short.
const MaxListSkills = 200

var ErrListTooLarge = errors.New("list has more than 200 skills")

var errListAddress = errors.New("expected the https address of a list, such as https://host/l/design-ui-picks, with no password, query or fragment")

const (
	maxListBytes      = 1 << 20
	maxListNameRunes  = 80
	maxListDescRunes  = 240
	maxListSlugLen    = 64
	listAPIPath       = "/api/v2/public/lists/"
	listPagePath      = "/l/"
	unnamedRejectedAs = "(no name)"
)

var (
	// A DNS name of at least two labels, or an IPv4 address, with an optional port: the host of a reet as ref reads it.
	listHost = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(:[0-9]{1,5})?$`)
	listSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// ListAddress is a list on another reet: its host (with a port, if it has one) and the slug in its address.
type ListAddress struct{ Host, Slug string }

// valid reports whether a can be put in a request URL as it stands.
func (a ListAddress) valid() bool {
	return listHost.MatchString(a.Host) && len(a.Slug) <= maxListSlugLen && listSlug.MatchString(a.Slug)
}

// ParseListAddress reads the https address of a list, https://host/l/<slug> or the
// https://host/api/v2/public/lists/<slug> it is read from, with or without a closing slash. The host is lower-cased and
// has no :443, which an https address has anyway.
// It refuses anything with a user, query or fragment, any other path, and a slug reet could not have made. Whether the
// host may be connected to is for the fetcher's guard.
func ParseListAddress(raw string) (ListAddress, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return ListAddress{}, errListAddress
	}
	p := strings.TrimSuffix(u.Path, "/")
	slug, ok := strings.CutPrefix(p, listPagePath)
	if !ok {
		slug, ok = strings.CutPrefix(p, listAPIPath)
	}
	a := ListAddress{Host: strings.TrimSuffix(strings.ToLower(u.Host), ":443"), Slug: slug}
	if !ok || !a.valid() {
		return ListAddress{}, errListAddress
	}
	return a, nil
}

// List is what another reet's public list says, bounded and rebuilt: Skills are refs made from each skill's url alone and
// Rejected names the skills whose url was not one reet can add.
type List struct {
	Name, Description, Origin string
	Skills                    []ref.Ref
	Rejected                  []string
}

// ReadList reads the public list at a from the host it names, through the same guarded client and caps as a skill fetch.
// More than MaxListSkills entries, parsed or not, is ErrListTooLarge with no list.
func (f Fetcher) ReadList(ctx context.Context, a ListAddress) (List, error) {
	if !a.valid() {
		return List{}, errListAddress
	}
	ctx, done := f.start(ctx)
	defer done()
	body, err := f.readAll(ctx, "https://"+a.Host+listAPIPath+a.Slug, maxListBytes)
	if err != nil {
		return List{}, err
	}
	// Decoded by name: the other server's id, source type and the rest are not read.
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Skills      []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return List{}, errors.New("the list is not valid JSON")
	}
	if len(in.Skills) > MaxListSkills {
		return List{}, ErrListTooLarge
	}
	l := List{Name: plain(in.Name, maxListNameRunes), Description: plain(in.Description, maxListDescRunes), Origin: a.Host}
	for _, s := range in.Skills {
		if r, ok := listRef(s.URL); ok {
			l.Skills = append(l.Skills, r)
			continue
		}
		name := plain(s.Name, maxListNameRunes)
		if name == "" {
			name = unnamedRejectedAs
		}
		l.Rejected = append(l.Rejected, name)
	}
	return l, nil
}

// listRef makes the ref of one skill from its url alone, which must be an https address.
func listRef(address string) (ref.Ref, bool) {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(address)), "https://") {
		return ref.Ref{}, false
	}
	r, err := ref.ParseListEntry(address)
	return r, err == nil
}

// plain turns text from another server into one line of at most limit characters: any run of white space is one space,
// other control and invisible format characters (such as a right-to-left override) are dropped, and the cut is
// between whole characters.
func plain(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}

// IsRefusedAddress reports whether err is the guard refusing to connect to an address this server may not use.
func IsRefusedAddress(err error) bool { return errors.Is(err, errAddress) }
