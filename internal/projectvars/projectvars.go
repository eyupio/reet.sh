// Package projectvars keeps a project's secrets on its own machine: one private file per project. They are not
// encrypted, as a key beside them would be readable by the same user. No error, String or log here holds a value.
package projectvars

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmegress"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

const (
	maxVariables = terminalproto.MaxProjectVars
	lockName     = ".lock"
	tempPrefix   = ".tmp-"
)

// ErrNone is a project with no variables on this machine.
var ErrNone = errors.New("This project has no variables on this machine.")

var (
	errID      = errors.New("That is not a project's id.")
	errUnsafe  = errors.New("reet will not use this machine's project variables: the folder and each file must be your own, private to you and not a link.")
	errStorage = errors.New("reet could not use this machine's project variables folder.")
	errDamaged = errors.New("This project's variables file is damaged. Remove all of the project's variables and add them again.")
)

// Variable is one named secret of a project.
type Variable struct {
	Name   string   `json:"name"`
	Value  string   `json:"value"`
	Routes []string `json:"routes,omitempty"` // empty only with Real
	Real   bool     `json:"real,omitempty"`
	SetAt  int64    `json:"setAt"`
	// ID stays when the value or the sites are replaced, and is another once the variable has been removed and its name is
	// added again. It is made here, and is none for one saved by an older reet.
	ID string `json:"id,omitempty"`
}

// String, GoString and LogValue give the name only, so that printing a Variable never shows its value. LogValue does
// not cover a logged slice of them, which slog's JSON handler writes out whole: log names only.
func (v Variable) String() string       { return v.Name }
func (v Variable) GoString() string     { return v.Name }
func (v Variable) LogValue() slog.Value { return slog.StringValue(v.Name) }

// Store is the folder of variable files.
type Store struct{ Dir string } // <config dir>/project-variables

// Beside is the store beside the enrolment file agent.json.
func Beside(agentConfig string) Store {
	return Store{filepath.Join(filepath.Dir(agentConfig), "project-variables")}
}

// Put adds a variable to a project, or replaces the one of its name, value and all.
func (s Store) Put(project string, v Variable) error {
	if !terminalproto.ValidID(project) {
		return errID
	}
	if err := Check(v); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return errStorage
	}
	unlock, err := s.lock(true)
	if err != nil {
		return err
	}
	defer unlock()
	all, err := s.Read(project)
	if err != nil && !errors.Is(err, ErrNone) {
		return err
	}
	v.ID = rand.Text()
	all = slices.DeleteFunc(all, func(old Variable) bool {
		if old.Name == v.Name {
			v.ID = cmp.Or(old.ID, v.ID)
		}
		return old.Name == v.Name
	})
	if len(all) >= maxVariables {
		return fmt.Errorf("A project holds at most %d variables. Remove one before adding %s.", maxVariables, v.Name)
	}
	return s.write(project, append(all, v))
}

// Check refuses a variable that Put would, whatever is saved already. No error holds the value.
func Check(v Variable) error {
	if err := CheckUse(v); err != nil || v.Real {
		return err
	}
	_, err := StandIn(v, "")
	return err
}

// StandIn is vmegress.KeepVariable for v, which is not a real value. No error holds the value.
func StandIn(v Variable, kept string) (string, error) {
	fake, err := vmegress.KeepVariable(v.Value, kept)
	if err != nil {
		return "", fmt.Errorf("The value for %s is too short or plain to stand in for, so choose Real value.", v.Name)
	}
	return fake, nil
}

// CheckUse is Check without making a stand-in, which takes a while for a long value.
func CheckUse(v Variable) error {
	if err := CheckName(v.Name); err != nil {
		return err
	}
	if vmhost.ValidSignIn(v.Name, v.Value) != nil {
		return fmt.Errorf("The value for %s must be one line of text, from 1 to 8192 bytes.", v.Name)
	}
	if v.Real == (len(v.Routes) > 0) {
		return fmt.Errorf("For %s, name the sites it may be sent to or choose Real value, not both.", v.Name)
	}
	if v.Real {
		return nil
	}
	if err := CheckRoutes(v.Routes); err != nil {
		return fmt.Errorf("The sites for %s cannot be used. %w", v.Name, err)
	}
	return nil
}

// Remove deletes one variable of a project, or all of them when name is "". Removing what is not there is no error.
func (s Store) Remove(project, name string) error {
	if !terminalproto.ValidID(project) {
		return errID
	}
	unlock, err := s.lock(false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer unlock()
	if name != "" {
		all, err := s.load(project, false)
		if errors.Is(err, ErrNone) {
			return nil
		} else if errors.Is(err, errDamaged) {
			return errors.New("This project's variables file is damaged, so one cannot be removed by name. Remove all of the project's variables.")
		} else if err != nil {
			return err
		}
		if all = slices.DeleteFunc(all, func(v Variable) bool { return v.Name == name }); len(all) > 0 {
			return s.write(project, all)
		}
	}
	if err := os.Remove(s.file(project)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errStorage
	}
	return nil
}

// Read is a project's variables, sorted by name, or ErrNone.
func (s Store) Read(project string) ([]Variable, error) {
	if !terminalproto.ValidID(project) {
		return nil, errID
	}
	return s.load(project, true)
}

// Current is one variable as it is now, for a microVM's proxy, or an error where that is not certain: a file with anything in
// it that this reet does not know, or a variable that no VM is started with, is one it cannot tell the meaning of.
func (s Store) Current(project, name string) (Variable, error) {
	if !terminalproto.ValidID(project) {
		return Variable{}, errID
	}
	b, err := s.bytes(project, true)
	if err != nil {
		return Variable{}, err
	}
	var all []Variable
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&all) != nil || d.Decode(new(json.RawMessage)) != io.EOF {
		return Variable{}, errDamaged
	}
	all = slices.DeleteFunc(all, func(v Variable) bool { return v.Name != name })
	if len(all) == 0 {
		return Variable{}, ErrNone
	}
	if len(all) > 1 {
		return Variable{}, errDamaged
	}
	if err := CheckUse(all[0]); err != nil {
		return Variable{}, err
	}
	return all[0], nil
}

// load is Read; with mustBePrivate unset it takes a file whose permissions were loosened, which only removal may.
func (s Store) load(project string, mustBePrivate bool) ([]Variable, error) {
	b, err := s.bytes(project, mustBePrivate)
	if err != nil {
		return nil, err
	}
	var all []Variable
	// The decoder's error is dropped: it can quote what it was reading.
	if json.Unmarshal(b, &all) != nil {
		return nil, errDamaged
	}
	return all, nil
}

// bytes is what a project's file holds, or ErrNone.
func (s Store) bytes(project string, mustBePrivate bool) ([]byte, error) {
	err := private(s.Dir, mustBePrivate)
	if err == nil {
		err = private(s.file(project), mustBePrivate)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNone
	} else if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(s.file(project))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNone
	} else if err != nil {
		return nil, errStorage
	}
	return b, nil
}

// Ever says whether this machine may have kept a variable: the folder outlives the last of them.
func (s Store) Ever() bool {
	_, err := os.Stat(s.Dir)
	return !errors.Is(err, fs.ErrNotExist)
}

// Remember makes Ever true from now on, for a machine that is given values which it does not keep here: a microVM.
// It lasts through a power cut.
func (s Store) Remember() error {
	if _, err := os.Stat(s.Dir); err == nil { // Ever is also true of a folder that cannot be looked at
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return errStorage
	}
	parent, err := os.Open(filepath.Dir(s.Dir))
	if err != nil {
		return errStorage
	}
	defer parent.Close()
	if parent.Sync() != nil {
		return errStorage
	}
	return nil
}

// Projects is the ids of the projects with variables here.
func (s Store) Projects() ([]string, error) {
	if err := private(s.Dir, true); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, errStorage
	}
	var ids []string
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok && terminalproto.ValidID(id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// Clear deletes every project's variables, even from a folder whose permissions have been loosened.
func (s Store) Clear() error {
	unlock, err := s.lock(false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer unlock()
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return errStorage
	}
	var failed error
	for _, e := range entries {
		// The lock file stays: unlinking it would let two writers each hold one.
		if e.Name() != lockName && os.Remove(filepath.Join(s.Dir, e.Name())) != nil {
			failed = errStorage
		}
	}
	return failed
}

func (s Store) file(project string) string { return filepath.Join(s.Dir, project+".json") }

// lock waits for the folder's one lock, so that two saves at once both survive, and then deletes what a write cut
// short left behind, which holds values. A folder that is not there is fs.ErrNotExist.
func (s Store) lock(mustBePrivate bool) (unlock func(), err error) {
	if err := private(s.Dir, mustBePrivate); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(s.Dir, lockName)
	// filelock refuses a loose lock file, which must not stop a removal.
	if !mustBePrivate {
		if err := private(lockPath, false); err == nil {
			if os.Chmod(lockPath, 0600) != nil {
				return nil, errStorage
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		f, err := filelock.Acquire(lockPath)
		if errors.Is(err, filelock.ErrLocked) && time.Now().Before(deadline) {
			continue
		}
		if err != nil {
			return nil, errStorage
		}
		// Not Glob, which would read a [ in the folder's own path as a pattern.
		entries, _ := os.ReadDir(s.Dir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), tempPrefix) {
				os.Remove(filepath.Join(s.Dir, e.Name()))
			}
		}
		return func() { f.Close() }, nil
	}
}

// private refuses a link, another user's file or folder and, when closed is set, one that group or others can use.
func private(path string, closed bool) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fs.ErrNotExist
	} else if err != nil {
		return errStorage
	}
	// Lstat: a link is neither a folder nor a regular file.
	kind := info.Mode().IsRegular() || info.IsDir()
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !kind || !ok || int(owner.Uid) != os.Geteuid() || closed && info.Mode().Perm()&0077 != 0 {
		return errUnsafe
	}
	return nil
}

// write replaces a project's file in one step. The caller holds the lock.
func (s Store) write(project string, all []Variable) error {
	slices.SortFunc(all, func(a, b Variable) int { return cmp.Compare(a.Name, b.Name) })
	b, err := json.Marshal(all)
	if err != nil {
		return errStorage
	}
	f, err := os.CreateTemp(s.Dir, tempPrefix+"*") // made 0600
	if err != nil {
		return errStorage
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err = cmp.Or(err, f.Sync(), f.Close()); err != nil {
		return errStorage
	}
	if os.Rename(f.Name(), s.file(project)) != nil {
		return errStorage
	}
	return nil
}
