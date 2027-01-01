package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// SharedVMVar stores only ciphertext and the metadata displayed to the owner.
type SharedVMVar struct {
	Name   string
	Sealed string `json:"-"`
	Routes []string
	Real   bool
	SetAt  int64
}

func (s *Store) SharedVMVarsFor(uid int64) ([]SharedVMVar, error) {
	rows, err := s.db.Query("SELECT name,sealed,routes,real_value,set_at FROM shared_vm_variables WHERE user_id=? ORDER BY name", uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SharedVMVar
	for rows.Next() {
		var v SharedVMVar
		var routes string
		if err := rows.Scan(&v.Name, &v.Sealed, &routes, &v.Real, &v.SetAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(routes), &v.Routes); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) SaveSharedVMVar(uid int64, v SharedVMVar) error {
	routes, err := json.Marshal(v.Routes)
	if err != nil {
		return err
	}
	if v.Sealed == "" {
		return errors.New("missing encrypted value")
	}
	_, err = s.db.Exec(`INSERT INTO shared_vm_variables(user_id,name,sealed,routes,real_value,set_at) VALUES(?,?,?,?,?,?)
 ON CONFLICT(user_id,name) DO UPDATE SET sealed=excluded.sealed,routes=excluded.routes,real_value=excluded.real_value,set_at=excluded.set_at`, uid, v.Name, v.Sealed, string(routes), v.Real, v.SetAt)
	return err
}

// RemoveSharedVMVar queues deletion even on machines that are currently offline.
func (s *Store) RemoveSharedVMVar(uid int64, name string) error {
	return s.withTx(func(tx *sql.Tx) error {
		return removeSharedVMVarTx(context.Background(), tx, uid, name)
	})
}

func removeSharedVMVarTx(ctx context.Context, tx *sql.Tx, uid int64, name string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM shared_vm_variables WHERE user_id=? AND name=?", uid, name); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE project_variables SET removing=1 WHERE user_id=? AND name=? AND project_id=(? || host)", uid, name, terminalproto.SharedVMVarsPrefix)
	return err
}
