package vmhost

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// readSeed follows a disc as a guest's kernel would: the descriptor at sector
// 16, the root directory it names, then each file's extent.
func readSeed(t *testing.T, path string) (label string, names []string, files map[string][]byte) {
	t.Helper()
	disc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(disc)%2048 != 0 || len(disc) < 21*2048 {
		t.Fatalf("a disc of %d bytes is not whole sectors", len(disc))
	}
	descriptor, terminator := disc[16*2048:17*2048], disc[17*2048:18*2048]
	if descriptor[0] != 1 || string(descriptor[1:6]) != "CD001" || terminator[0] != 255 || string(terminator[1:6]) != "CD001" {
		t.Fatal("no volume descriptor and terminator where a disc has them")
	}
	if sectors := binary.LittleEndian.Uint32(descriptor[80:]); int(sectors)*2048 != len(disc) ||
		binary.BigEndian.Uint32(descriptor[84:]) != sectors {
		t.Fatalf("the disc says it is %d sectors and is %d bytes", sectors, len(disc))
	}
	label = strings.TrimRight(string(descriptor[40:72]), " ")
	root := descriptor[156:190]
	at, size := binary.LittleEndian.Uint32(root[2:]), binary.LittleEndian.Uint32(root[10:])
	files = map[string][]byte{}
	for dir := disc[at*2048 : at*2048+size]; len(dir) > 0 && dir[0] != 0; dir = dir[dir[0]:] {
		name := string(dir[33 : 33+dir[32]])
		if name == "\x00" || name == "\x01" {
			continue
		}
		lba, length := binary.LittleEndian.Uint32(dir[2:]), binary.LittleEndian.Uint32(dir[10:])
		if binary.BigEndian.Uint32(dir[6:]) != lba || binary.BigEndian.Uint32(dir[14:]) != length {
			t.Fatalf("%s: its two byte orders disagree", name)
		}
		names = append(names, name)
		files[name] = disc[lba*2048 : lba*2048+length]
	}
	return label, names, files
}

func TestSeedIsADiscAGuestCanRead(t *testing.T) {
	dir := t.TempDir()
	payload := bytes.Repeat([]byte("reet"), 1250) // more than two sectors
	if err := os.WriteFile(filepath.Join(dir, "payload"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "seed.iso")
	want := map[string][]byte{"USER-DATA.;1": []byte("#cloud-config\n"), "META-DATA.;1": []byte("instance-id: a\n"), "PAYLOAD.;1": payload}
	err := writeSeed(path, []seedFile{
		{Name: "user-data", Data: want["USER-DATA.;1"]},
		{Name: "payload", Path: filepath.Join(dir, "payload")},
		{Name: "meta-data", Data: want["META-DATA.;1"]},
	})
	if err != nil {
		t.Fatal(err)
	}
	label, names, files := readSeed(t, path)
	// The label is how a first boot finds the disc, and a directory is in name order.
	if label != "CIDATA" || !reflect.DeepEqual(names, []string{"META-DATA.;1", "PAYLOAD.;1", "USER-DATA.;1"}) {
		t.Fatalf("label %q, names %q", label, names)
	}
	for name, content := range want {
		if !bytes.Equal(files[name], content) {
			t.Errorf("%s came back as %d bytes, not the %d written", name, len(files[name]), len(content))
		}
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("the disc's mode is %v", info.Mode().Perm())
	}
	if _, err := exec.LookPath("isoinfo"); err == nil { // a second opinion where there is one
		out, err := exec.Command("isoinfo", "-l", "-i", path).CombinedOutput()
		for name := range want {
			if err != nil || !strings.Contains(string(out), name) {
				t.Errorf("isoinfo does not list %s: %v\n%s", name, err, out)
			}
		}
	}
}

func TestSeedRefusesWhatItCannotHold(t *testing.T) {
	many := make([]seedFile, 80)
	for i := range many {
		many[i] = seedFile{Name: "file-number-" + strconv.Itoa(i), Data: []byte("x")}
	}
	for name, files := range map[string][]seedFile{
		"a path":            {{Name: "a/b", Data: []byte("x")}},
		"no name":           {{Name: "", Data: []byte("x")}},
		"a long name":       {{Name: strings.Repeat("n", 31), Data: []byte("x")}},
		"one name twice":    {{Name: "user-data", Data: []byte("x")}, {Name: "USER-DATA", Data: []byte("y")}},
		"too many files":    many,
		"a file not there":  {{Name: "reet", Path: filepath.Join(t.TempDir(), "none")}},
		"a name with a dot": {{Name: "a.b", Data: []byte("x")}},
	} {
		path := filepath.Join(t.TempDir(), "seed.iso")
		if err := writeSeed(path, files); err == nil {
			t.Errorf("%s: written", name)
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("%s: a disc was left behind", name)
		}
	}
}
