package store

import (
	"database/sql"
	"errors"
	"strings"
)

// OperatorToken is a named credential the owner makes for whoever looks after
// the controller. Only its hash is stored. ExpiresAt is 0 for a token that does
// not expire. UserID is the owner who made it and is never sent to a client.
type OperatorToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"createdAt"`
	ExpiresAt  int64  `json:"expiresAt,omitempty"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
	UserID     int64  `json:"-"`
}

func (s *Store) CreateOperatorToken(userID int64, name, hash string, expiresAt int64) (OperatorToken, error) {
	name = strings.TrimSpace(name)
	t := now()
	res, err := s.db.Exec(`INSERT INTO operator_tokens(user_id,name,hash,created_at,expires_at) VALUES(?,?,?,?,?)`,
		userID, name, hash, t, expiresAt)
	if err != nil {
		return OperatorToken{}, err
	}
	id, _ := res.LastInsertId()
	return OperatorToken{ID: id, Name: name, CreatedAt: t, ExpiresAt: expiresAt, UserID: userID}, nil
}

// ListOperatorTokens is the owner's tokens that have not been revoked, expired
// ones included so the list can say they ended.
func (s *Store) ListOperatorTokens(userID int64) ([]OperatorToken, error) {
	rows, err := s.db.Query(`SELECT id,name,created_at,expires_at,last_used_at FROM operator_tokens
		WHERE user_id=? AND revoked_at=0 ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OperatorToken{}
	for rows.Next() {
		var t OperatorToken
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		t.UserID = userID
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeOperatorToken(userID, id int64) error {
	res, err := s.db.Exec(`UPDATE operator_tokens SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at=0`, now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// OperatorTokenFor resolves a live operator token on the read handle. It
// holds only while the owner who made it is still an enabled owner, so a
// hand-over or a disabled account ends it whatever its own dates say.
// last_used_at is written at most once a minute per token.
func (s *Store) OperatorTokenFor(hash string, at int64) (OperatorToken, bool, error) {
	var t OperatorToken
	err := s.read.QueryRow(`SELECT t.id,t.name,t.created_at,t.expires_at,t.last_used_at,t.user_id
		FROM operator_tokens t JOIN users u ON u.id=t.user_id
		WHERE t.hash=? AND t.revoked_at=0 AND (t.expires_at=0 OR t.expires_at>?)
		AND u.role='owner' AND u.disabled_at=0`, hash, at).
		Scan(&t.ID, &t.Name, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return OperatorToken{}, false, nil
	}
	if err != nil {
		return OperatorToken{}, false, err
	}
	if s.stamps.due("operator-token:"+hash, stampEvery) {
		_, _ = s.db.Exec(`UPDATE operator_tokens SET last_used_at=? WHERE hash=?`, at, hash)
	}
	return t, true, nil
}
