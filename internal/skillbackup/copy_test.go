package skillbackup

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbundle"
)

func goodCopy(t *testing.T) Copy {
	t.Helper()
	files := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("# Review\n")}, {Path: "run.sh", Data: []byte("echo ok\n"), Executable: true}}
	m, err := skillbundle.FromContents(files)
	if err != nil {
		t.Fatal(err)
	}
	return Copy{Version: 1, Name: "review", Revision: "r1", SavedAt: 1, Digest: m.Digest, Excluded: []string{}, Files: files}
}

func TestReadTakesOneWholeCopyAndNothingElse(t *testing.T) {
	raw, err := json.Marshal(goodCopy(t))
	if err != nil {
		t.Fatal(err)
	}
	c, err := Read(strings.NewReader(string(raw) + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m, err := c.Check(); err != nil || m.Digest != c.Digest {
		t.Fatalf("a good copy: %+v %v", m, err)
	}
	// White space after it is no part of it, and still counts towards its size.
	fits := string(raw) + strings.Repeat(" ", MaxCopyBytes-len(raw))
	if _, err := Read(strings.NewReader(fits)); err != nil {
		t.Errorf("a copy of the largest size: %v", err)
	}
	for what, in := range map[string]string{
		"nothing":            "",
		"half a copy":        string(raw[:len(raw)/2]),
		"a second copy":      string(raw) + string(raw),
		"an unknown field":   `{"version":1,"run":"rm -rf /"}`,
		"a wrong type":       `{"version":"1"}`,
		"more than it holds": fits + " ",
	} {
		if _, err := Read(strings.NewReader(in)); err == nil {
			t.Errorf("%s was read", what)
		}
	}
}

func TestCheckRefusesACopyThatIsNotWhatItSays(t *testing.T) {
	add := func(path, data string) func(*Copy) {
		return func(c *Copy) {
			c.Files = append(c.Files, skillbundle.ContentFile{Path: path, Data: []byte(data)})
			if m, err := skillbundle.FromContents(c.Files); err == nil {
				c.Digest = m.Digest // so that the file is what refuses it
			}
		}
	}
	for what, change := range map[string]func(*Copy){
		"no version":           func(c *Copy) { c.Version = 0 },
		"a later version":      func(c *Copy) { c.Version = 2 },
		"no name":              func(c *Copy) { c.Name = "" },
		"no revision":          func(c *Copy) { c.Revision = "" },
		"no date":              func(c *Copy) { c.SavedAt = 0 },
		"no files":             func(c *Copy) { c.Files = nil },
		"no SKILL.md":          func(c *Copy) { c.Files = c.Files[1:] },
		"no digest":            func(c *Copy) { c.Digest = "" },
		"changed text":         func(c *Copy) { c.Files[0].Data = []byte("# Other\n") },
		"a changed mode":       func(c *Copy) { c.Files[1].Executable = false },
		"a path out of it":     add("../escape", "x"),
		"an absolute path":     add("/etc/passwd", "x"),
		"the same file twice":  add("SKILL.md", "x"),
		"a file of settings":   add(".env", "TOKEN=private"),
		"a private key inside": add("notes.txt", "-----BEGIN OPENSSH PRIVATE KEY-----\n"),
	} {
		c := goodCopy(t)
		change(&c)
		if m, err := c.Check(); err == nil {
			t.Errorf("%s passed: %+v", what, m)
		}
	}
}
