package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

// The signed-in person nominates a connection, never the work order.
// The revision detects changed plans. It is not an authorisation credential.
type managerReview struct {
	Connection int64  `json:"connection"`
	Nonce      string `json:"nonce"`
	Revision   string `json:"revision,omitempty"`
}

func (s *server) checkManagerReview(uid int64, in *outcomeRequest, starting bool) error {
	r := in.Manager
	if r == nil {
		return nil
	}
	if in.Yolo || in.Automation || in.AutoReport || in.AutoMerge || in.Trust || len(in.Images) > 0 {
		return errors.New("Review this contract without YOLO, Gaffer decisions, automatic reports, automatic merging, folder trust or attachments.")
	}
	for _, p := range in.Sessions {
		if p.AutoMerge != nil && *p.AutoMerge {
			return errors.New("Turn off automatic merging before handing over control.")
		}
	}
	if err := s.fenceRefusal(); err != nil {
		return err
	}
	enabled, err := s.st.MCPEnabled(uid)
	if err != nil || !enabled {
		return errors.New("Enable MCP access before handing over control.")
	}
	c, err := s.st.MCPConnectionFor(uid, r.Connection)
	if err != nil || c.ID <= 0 || c.RevokedAt != 0 || !c.Enabled || c.Scope != "write" || !c.ControlFactory || (c.ExpiresAt != 0 && c.ExpiresAt <= time.Now().UnixMilli()) {
		return errors.New("That connection cannot control Factory outcomes now. Choose another connection.")
	}
	project, err := s.st.FolderProjectFor(uid, in.ProjectID)
	if err != nil {
		return errors.New("Choose a project on this account.")
	}
	if b, err := hex.DecodeString(r.Nonce); err != nil || len(b) != 16 {
		return errors.New("Review the contract again.")
	}
	body := in.OutcomeInput
	body.RequestID = ""
	// Stage instructions are resolved on the server and omitted from request JSON.
	var resolved []any
	for _, session := range body.Sessions {
		for _, stage := range session.Stages {
			resolved = append(resolved, stage.Name, stage.Prompt, stage.Skills)
		}
	}
	data, err := json.Marshal([]any{uid, project.Host, project.Dir, project.Version, c.ID, c.Name, r.Nonce, in.Pathway, body, resolved})
	if err != nil {
		return err
	}
	hash := sha256.Sum256(data)
	revision := hex.EncodeToString(hash[:])
	if starting && (r.Revision != revision || in.RequestID != revision[:32]) {
		return errors.New("The plan or its controller changed. Review the pipeline again.")
	}
	r.Revision = revision
	in.ControllerID = c.ID
	return nil
}
