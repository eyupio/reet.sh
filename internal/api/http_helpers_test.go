package api

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestWriteJSONSaysSoWhenAnAnswerCannotBeEncoded(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, http.StatusOK, map[string]any{"n": math.NaN()})
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), `"error"`) {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}

func TestDecodeReadsExactlyOneValue(t *testing.T) {
	for body, want := range map[string]bool{`{"id":1}`: true, `{"id":1,"later":2}` + "\n": true, `{"id":1}{"id":2}`: false, `{"id":1} x`: false, ``: false} {
		var in struct {
			ID int `json:"id"`
		}
		w := httptest.NewRecorder()
		if got := decodeLenientJSON(w, httptest.NewRequest("POST", "/", strings.NewReader(body)), &in); got != want || !want && w.Code != http.StatusBadRequest {
			t.Errorf("%q: %v, status %d", body, got, w.Code)
		}
	}
}

// A database error names tables and columns, so a handler answers one with writeFault. The backup actions are the
// exception: what they say is what the person has to put right.
func TestOnlyBackupActionsAnswerWithTheirOwnError(t *testing.T) {
	raw := regexp.MustCompile(`writeErr\(w, (500|http\.StatusInternalServerError), err\.Error\(\)\)`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		allowed := 0
		if f == "backups.go" {
			allowed = 4
		}
		if n := len(raw.FindAll(b, -1)); n > allowed {
			t.Errorf("%s answers %d faults with their own text, want at most %d: use writeFault", f, n, allowed)
		}
	}
}
