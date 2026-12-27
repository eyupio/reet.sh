package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (f *browseAPI) limits(t *testing.T, id, limits string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest("PATCH", "/api/v2/sync/agents", strings.NewReader(`{"id":"`+id+`","action":"limits","limits":`+limits+`}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestAMachineIsAskedToChangeItsVMLimits(t *testing.T) {
	caps := vmTemplateCaps(false)
	caps.VMLimits = true
	f := vmDestroyFixture(t, caps)
	f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMLimitsResult{} })
	if code, out := f.limits(t, f.agent, `{"maxVMs":4}`); code != 200 {
		t.Fatal(code, out)
	}
	if sent := f.sentRequests(); len(sent) != 1 || sent[0] != (terminalproto.VMLimits{MaxVMs: 4}) {
		t.Fatalf("the host was asked %+v", sent)
	}
	if rows := projectEvents(t, f.st, f.uid, "vm-limits"); len(rows) != 1 || rows[0]["host"] != "studio" || rows[0]["vms"] != "4" || rows[0]["cpus"] != nil {
		t.Fatalf("the record of it: %v", rows)
	}
	for _, bad := range []string{`{}`, `{"maxVMs":-1}`} {
		if code, out := f.limits(t, f.agent, bad); code != 400 || out["error"] != "Give at least one limit, each a whole number above 0." {
			t.Fatal(bad, code, out)
		}
	}
	for result, want := range map[terminalproto.VMLimitsResult]string{
		{Reason: terminalproto.VMMakeFailed, Detail: "this machine has 8 CPUs, so a VM cannot have 9"}: "studio kept its VM limits: this machine has 8 CPUs, so a VM cannot have 9.",
		{Reason: terminalproto.VMMakeDenied}: "studio cannot change its VM limits from here: its reet is from before this, VMs are off on it, or terminal access is off. Run reet agent vm limits on it.",
	} {
		f.answering(func(terminalproto.Body) terminalproto.Body { return result })
		if code, out := f.limits(t, f.agent, `{"cpus":9}`); code != 409 || out["error"] != want {
			t.Fatal(result, code, out)
		}
	}
	if code, out := f.limits(t, "no-such-machine", `{"maxVMs":4}`); code != 400 || out["error"] != "Only a machine that hosts VMs has VM limits to change." {
		t.Fatal(code, out)
	}
}

func TestAMachineFromBeforeIsNotAskedToChangeItsVMLimits(t *testing.T) {
	f := vmDestroyFixture(t, vmTemplateCaps(false))
	if code, out := f.limits(t, f.agent, `{"maxVMs":4}`); code != 409 || !strings.HasPrefix(out["error"].(string), "studio cannot change its VM limits from here") || len(f.sentRequests()) != 0 {
		t.Fatal(code, out, f.sentRequests())
	}
}
