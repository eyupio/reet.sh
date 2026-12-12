// Package skillbackup describes a portable, single-skill recovery copy.
// It carries no enrolment secrets, sync settings or instructions to run.
package skillbackup

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
)

const MaxCopyBytes = 16 << 20 // Includes base64 expansion and JSON fields.

type Copy struct {
	Version  int                       `json:"version"`
	Name     string                    `json:"name"`
	Revision string                    `json:"revision"`
	SavedAt  int64                     `json:"savedAt"`
	Machine  string                    `json:"machine,omitempty"`
	Agent    string                    `json:"agent,omitempty"`
	Digest   string                    `json:"digest"`
	Excluded []string                  `json:"excluded"`
	Files    []skillbundle.ContentFile `json:"files"`
}

func Read(r io.Reader) (Copy, error) {
	var c Copy
	limit := &io.LimitedReader{R: r, N: MaxCopyBytes + 1}
	d := json.NewDecoder(limit)
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || limit.N <= 0 {
		return Copy{}, errors.New("invalid or oversized skill recovery copy")
	}
	return c, nil
}

// Check trusts neither the file list nor its digest. Only portable regular
// files with an approved content identity may proceed to the local writer.
func (c Copy) Check() (skillbundle.Manifest, error) {
	if c.Version != 1 || c.Name == "" || c.Revision == "" || c.SavedAt <= 0 {
		return skillbundle.Manifest{}, errors.New("unknown or incomplete skill recovery copy")
	}
	m, _, err := skillimport.Select(c.Files, nil)
	if err != nil {
		return skillbundle.Manifest{}, err
	}
	if c.Digest != m.Digest {
		return skillbundle.Manifest{}, errors.New("skill recovery checksum mismatch")
	}
	return m, nil
}
