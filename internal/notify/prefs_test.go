package notify

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// A list with one choice that is refused saves none of the others.
func TestARefusedChoiceSavesNothing(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, err := st.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: st}
	good := Preference{Key: "ticket_replied", Mode: store.NotifyNone}
	if err := s.SetPreferences(uid, "member", []Preference{good, {Key: "no_such_kind", Mode: store.NotifyNone}}); err == nil {
		t.Error("an unknown kind was accepted")
	}
	if got, err := st.NotificationPrefs(uid); err != nil || len(got) != 0 {
		t.Errorf("a refused save left %v, %v", got, err)
	}
	if err := s.SetPreferences(uid, "member", []Preference{good}); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.NotificationPrefs(uid); got["ticket_replied"].Mode != store.NotifyNone {
		t.Errorf("saved %v", got)
	}

	def := Default{Kind: "ticket_replied", Mode: store.NotifyNone}
	if err := s.SetDefaults("owner", []Default{def, {Kind: "ticket_opened", Mode: "weekly"}}); err == nil {
		t.Error("an unknown mode was accepted")
	}
	if got, err := st.PlatformNotifyDefaults(); err != nil || len(got) != 0 {
		t.Errorf("a refused save left %v, %v", got, err)
	}
	if err := s.SetDefaults("owner", []Default{def}); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.PlatformNotifyDefaults(); got["ticket_replied"].Mode != store.NotifyNone {
		t.Errorf("saved %v", got)
	}
}
