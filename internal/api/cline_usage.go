package api

import (
	"net/http"

	"github.com/eyupio/reet.sh/internal/clineusage"
)

// clineUsage reads this controller machine's own Cline task history. It is a
// read of local files, not of any account, and the same account-browser check
// as the Usage page guards it.
func (s *server) clineUsage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, clineusage.Read())
}
