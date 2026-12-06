package api

import (
	"errors"
	"net/http"
	"os"

	"github.com/eyupio/reet.sh/internal/opencodeusage"
)

// registerOpencodeUsageRoutes reads the opencode store on the controller's own
// machine. The Usage page shows it beside the agents' reported counts. Like the
// Ollama Cloud figure, it is an instance-wide read: any account session that is
// not a viewer may see it, because the store belongs to the controller user.
func (s *server) registerOpencodeUsageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v2/usage/opencode", s.terminalAccess(s.sameOriginRead(s.opencodeUsage), true))
}

// errOpencodeStoreUnreadable says the store is there but its layout is not one this version reads.
const errOpencodeStoreUnreadable = "opencode_store_unreadable"

func (s *server) opencodeUsage(w http.ResponseWriter, r *http.Request) {
	from, to, zone, ok := readUsageRange(w, r, true)
	if !ok {
		return
	}
	summary, err := opencodeusage.CollectRange(os.Getenv, from, to, zone)
	if errors.Is(err, opencodeusage.ErrUnknownLayout) {
		// A fixed sentence about the store's shape, so it is safe to show.
		writeErrCode(w, http.StatusInternalServerError, errOpencodeStoreUnreadable, "", "opencode usage could not be read: "+err.Error(), "")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "opencode usage could not be read")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
