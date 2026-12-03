package api

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/notify"
)

// Gaffer's acceptance of a delivery reaches the person in the notification
// centre, once per accepted commit, saying what was found and opening the review.
func TestGafferAcceptingADeliveryTellsThePersonOnce(t *testing.T) {
	t.Parallel()
	s, user, _ := factoryMCPFixture(t)
	s.notify = &notify.Service{Store: s.st}
	detail := map[string]any{"outcome": "o1", "pipeline": "a", "commit": "abc", "title": "Export button", "criteria": 3, "rounds": 1}
	s.tellDeliveryAccepted(user.ID, detail)
	s.tellDeliveryAccepted(user.ID, detail)
	rows, err := s.st.NotificationsFor(user.ID, false, 50)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range rows {
		if row.Kind == "factory_delivery_accepted" {
			got = append(got, row.Title+" | "+row.Body+" | "+row.Link)
		}
	}
	want := "Gaffer accepted Export button | 3 of 3 criteria passed, after the verify stage sent the work back once. | /factory?pipeline=o1.a&review=1"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("told: %q", got)
	}
	if d := deliveryAcceptedDetail(1, 0); d != "The one criterion passed in the verify stage." {
		t.Fatal(d)
	}
	if d := deliveryAcceptedDetail(2, 2); d != "2 of 2 criteria passed, after the verify stage sent the work back 2 times." {
		t.Fatal(d)
	}
}
