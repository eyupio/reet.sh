package terminalagent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// withoutVars records on disk the sessions and conversations that reet has only ever started with no variables, so that
// their history can still be shown after a restart. One that is not in it may have been given some. chatSupervisor.mu
// guards it.
type withoutVars struct {
	path    string           // "" keeps it in memory
	Version int              `json:"version"`
	Started []startedWithout `json:"started"` // oldest first
}

type startedWithout struct {
	Session string `json:"session"`
	// Conversation is conversationKey's, "" for a terminal, whose agent does not say.
	Conversation string `json:"conversation,omitempty"`
	Dir          string `json:"dir,omitempty"`
}

// maxWithoutVars bounds the record. What falls out of it is only unknown again.
const maxWithoutVars = 500

var errWithoutVarsNotSaved = errors.New("reet could not write its record of the sessions without variables")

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
	if data, err := os.ReadFile(w.path); err == nil && json.Unmarshal(data, &read) == nil && read.Version == 1 {
		w.Started = read.Started
	}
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

// drop takes out what is about to be given variables. An error means that the next reet would still read it.
func (w *withoutVars) drop(session, conversation, dir string) error {
	before := len(w.Started)
	w.Started = slices.DeleteFunc(w.Started, func(s startedWithout) bool {
		return s.Session == session || conversation != "" && s.Conversation == conversation || dir != "" && s.Dir == dir
	})
	if len(w.Started) == before {
		return nil
	}
	if w.save() != nil {
		if err := os.Remove(w.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errWithoutVarsNotSaved
		}
	}
	return nil
}

func (w *withoutVars) save() error {
	if w.path == "" {
		return nil
	}
	data, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(w.path), 0700); err != nil {
		return err
	}
	tmp := w.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, w.path)
}
