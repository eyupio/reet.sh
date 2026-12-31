package terminalagent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/eyupio/reet.sh/internal/terminalhost"
)

// withoutVars records on disk the chats and their conversations that reet has only ever started with no variables, so that
// their history can still be shown after a restart. One that is not in it may have been given some. chatSupervisor.mu
// guards it.
type withoutVars struct {
	path    string           // "" keeps it in memory
	stale   bool             // the file may still name what is not in Started
	Version int              `json:"version"`
	Started []startedWithout `json:"started"` // oldest first
}

type startedWithout struct {
	Session string `json:"session"`
	// Conversation is conversationKey's.
	Conversation string `json:"conversation"`
	Dir          string `json:"dir"`
}

// maxWithoutVars bounds the record. What falls out of it is only unknown again.
const maxWithoutVars = 500

// errWithoutVarsNotSaved is shown as it is worded (ownSentence).
var errWithoutVarsNotSaved = errors.New("reet could not save a note on the machine that this session gets variables, so it was not started. Check that the machine's disk has room and that reet can write to its own folder there, then try again.")

// writeWithoutVars is replaced by tests.
var writeWithoutVars = terminalhost.WriteLasting

// conversationKey is a conversation in withoutVars, chatSupervisor.given and followed. The space keeps it from a session id.
func conversationKey(tool, id string) string {
	if id == "" {
		return ""
	}
	return tool + " " + id
}

func openWithoutVars(layoutDir string) *withoutVars {
	w := &withoutVars{Version: 1}
	if layoutDir == "" {
		return w
	}
	w.path = filepath.Join(layoutDir, "sessions-without-variables.json")
	read := *w
	data, err := os.ReadFile(w.path)
	if err == nil && json.Unmarshal(data, &read) == nil && read.Version == 1 {
		w.Started = read.Started
		return w
	}
	// Whatever it says, a later reet may read it, and by then it may be wrong.
	w.stale = w.remove() != nil
	return w
}

func (w *withoutVars) has(session, conversation string) bool {
	return slices.ContainsFunc(w.Started, func(s startedWithout) bool {
		return session != "" && s.Session == session || conversation != "" && s.Conversation == conversation
	})
}

func (w *withoutVars) add(s startedWithout) {
	if n := len(w.Started); n > 0 && w.Started[n-1] == s {
		return
	}
	w.Started = append(slices.DeleteFunc(w.Started, func(old startedWithout) bool { return old == s }), s)
	w.Started = w.Started[max(0, len(w.Started)-maxWithoutVars):]
	_ = w.save() // or it is unknown after a restart
}

// drop takes out what is about to be given variables. An error means that the next reet may still read it.
func (w *withoutVars) drop(session, conversation, dir string) error {
	before := len(w.Started)
	w.Started = slices.DeleteFunc(w.Started, func(s startedWithout) bool {
		return s.Session == session || conversation != "" && s.Conversation == conversation || dir != "" && s.Dir == dir
	})
	if len(w.Started) == before && !w.stale {
		return nil
	}
	if w.save() == nil {
		return nil
	}
	if w.stale = w.remove() != nil; w.stale {
		return errWithoutVarsNotSaved
	}
	return nil
}

// remove deletes the file so that a power cut cannot bring it back.
func (w *withoutVars) remove() error {
	if err := os.Remove(w.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := terminalhost.SyncDir(filepath.Dir(w.path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (w *withoutVars) save() error {
	if w.path == "" {
		return nil
	}
	w.stale = true
	data, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(w.path), 0700); err != nil {
		return err
	}
	if err := writeWithoutVars(w.path, data); err != nil {
		return err
	}
	w.stale = false
	return nil
}
