package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
)

var ErrMachineImportChanged = errors.New("skill contents do not match the reviewed digest")

// ErrMachineBundleNotOwned is a machine adding to a bundle it did not start.
var ErrMachineBundleNotOwned = errors.New("this machine did not start that skill")

// MachineSkillImport has no caller-selected owner, origin or filesystem root.
type MachineSkillImport struct {
	SchemaVersion int                       `json:"schemaVersion"`
	RequestID     string                    `json:"requestId"`
	BundleID      string                    `json:"bundleId,omitempty"`
	ExpectedBase  *string                   `json:"expectedBase"`
	Agent         string                    `json:"agent"`
	Project       string                    `json:"project"`
	Name          string                    `json:"name"`
	Digest        string                    `json:"digest"`
	Files         []skillbundle.ContentFile `json:"files"`
}

// SaveMachineSkillImportFor is an import authorised by the machine's own secret alone, so it may add only to a bundle that
// enrolment started. An import a person reviewed and approved in the browser (CommitRemoteImportFor) is authorised by that
// approval and the remote import’s destination policy.
func (s *Store) SaveMachineSkillImportFor(uid int64, enrollment string, in MachineSkillImport) (PrivateSkillResult, error) {
	return s.saveMachineSkillImportFor(uid, enrollment, in, in.BundleID == "", machineStartedBundle(uid, enrollment, in.BundleID), nil)
}

// machineStartedBundle refuses an existing bundle with no revision from this enrolment: it was made by another machine or in
// the browser, and its next revision would be installed on the account's other machines. A bundle that does not exist is left
// to the missing-bundle error of the write.
func machineStartedBundle(uid int64, enrollment, bundle string) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		if bundle == "" {
			return nil
		}
		var exists, own int
		err := tx.QueryRow(`SELECT (SELECT COUNT(*) FROM private_skill_bundles WHERE user_id=? AND id=?),
			(SELECT COUNT(*) FROM private_skill_revisions WHERE user_id=? AND bundle_id=? AND json_extract(origin,'$.kind')='import' AND json_extract(json_extract(origin,'$.reference'),'$.Enrollment')=?)`,
			uid, bundle, uid, bundle, enrollment).Scan(&exists, &own)
		if err != nil {
			return err
		}
		if exists > 0 && own == 0 {
			return ErrMachineBundleNotOwned
		}
		return nil
	}
}
func (s *Store) saveMachineSkillImportFor(uid int64, enrollment string, in MachineSkillImport, reviewed bool, guard func(*sql.Tx) error, finish func(*sql.Tx, PrivateSkillResult) error) (PrivateSkillResult, error) {
	var empty PrivateSkillResult
	if in.SchemaVersion != 1 || !contentobs.ValidScope(in.Agent, in.Project) {
		return empty, ErrPrivateSkillInvalid
	}
	m, _, err := skillimport.Select(in.Files, nil)
	if err != nil {
		return empty, ErrPrivateSkillInvalid
	}
	if m.Digest != in.Digest {
		return empty, ErrMachineImportChanged
	}
	reference, _ := json.Marshal(struct{ Enrollment, Agent, Project, Name string }{enrollment, in.Agent, in.Project, in.Name})
	write := PrivateSkillWrite{RequestID: in.RequestID, ExpectedBase: in.ExpectedBase, Name: in.Name, Files: in.Files, Origin: PrivateSkillOrigin{Kind: "import", Reference: string(reference)}}
	return s.savePrivateSkillRevisionWithReceipt(uid, in.BundleID, write, func(tx *sql.Tx) error {
		if err := contentAgent(tx, uid, enrollment); err != nil {
			return err
		}
		var found int
		err := tx.QueryRow(`SELECT count(*) FROM environments e JOIN sync_agents a ON a.user_id=e.user_id AND a.host=e.host COLLATE NOCASE WHERE a.id=? AND a.user_id=? AND e.agent=? AND e.project=?`, enrollment, uid, in.Agent, in.Project).Scan(&found)
		if err != nil {
			return err
		}
		if found != 1 {
			return ErrRemoteNotFound
		}
		if guard != nil {
			return guard(tx)
		}
		return nil
	}, func(tx *sql.Tx, result PrivateSkillResult) error {
		if finish != nil {
			if err := finish(tx, result); err != nil {
				return err
			}
		}
		// A capture that would make a second item of a name is refused.
		if err := refuseSecondSkillName(tx, uid, result); err != nil {
			return err
		}
		// Files asked for or read by name never become a skill the person wrote, however late they land. An import into a
		// revision the person named (BundleID) is theirs to make.
		if in.BundleID == "" {
			var written int
			if err := tx.QueryRow(`SELECT count(*) FROM library_aliases a JOIN library_items i ON i.user_id=a.user_id AND i.id=a.item_id WHERE a.user_id=? AND a.kind='bundle' AND a.reference=? AND i.origin='written'`, uid, result.Bundle.ID).Scan(&written); err != nil {
				return err
			}
			if written > 0 {
				return ErrSkillNameTaken
			}
		}
		policy, err := machineSkillPolicy(tx, uid, enrollment)
		if err != nil {
			return err
		}
		if err := machineCopyLandedTx(tx, uid, enrollment, in.Agent, result, policy == SkillPolicyLegacy); err != nil {
			return err
		}
		if !reviewed {
			return nil
		}
		// A new skill a person reviewed lands Archived, as its dialog says: reet holds a copy, installs nothing, and writes no
		// removal, so the only installed copy on the machine stays. The copy had to land Active above, or it would be removed.
		id, err := libraryAliasID(tx, uid, "bundle", result.Bundle.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE library_items SET status='archived',prev_status='',origin='machine' WHERE user_id=? AND id=? AND origin=''`, uid, id)
		return err
	}, func(tx *sql.Tx, result PrivateSkillResult) error {
		return recordLibraryMachineCapture(tx, uid, enrollment, in.Agent, in.Project, in.Name, result)
	})
}
