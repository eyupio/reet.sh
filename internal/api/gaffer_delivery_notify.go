package api

import (
	"fmt"
	"net/url"
	"time"

	"github.com/eyupio/reet.sh/internal/mail"
	"github.com/eyupio/reet.sh/internal/notify"
)

// tellDeliveryAccepted tells the person that Gaffer accepted a delivery on its
// verify stage's evidence: which pipeline, how many criteria passed, and how
// many times it was sent back first. The detail is Gaffer's audit of it.
func (s *server) tellDeliveryAccepted(uid int64, detail map[string]any) {
	u, ok, err := s.st.UserByID(uid)
	if err != nil || !ok {
		return
	}
	str := func(k string) string { v, _ := detail[k].(string); return v }
	num := func(k string) int { v, _ := detail[k].(int); return v }
	outcome, key, title := str("outcome"), str("pipeline"), str("title")
	if title == "" {
		title = "A pipeline"
	}
	what := deliveryAcceptedDetail(num("criteria"), num("rounds"))
	link := "/factory?pipeline=" + url.QueryEscape(outcome+"."+key) + "&review=1"
	s.emit(notify.Event{
		Type: "factory_delivery_accepted", Key: fmt.Sprintf("delivery-accepted:%s:%s:%s", outcome, key, str("commit")),
		Title: "Gaffer accepted " + title, Body: what, Link: link,
		Data: mail.Data{Pipeline: title, Detail: what, When: time.Now()},
		To:   []notify.Recipient{{UserID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role}},
	})
}

// deliveryAcceptedDetail is what Gaffer found, in a sentence: "3 of 3 criteria
// passed, after it was sent back once."
func deliveryAcceptedDetail(criteria, rounds int) string {
	out := fmt.Sprintf("%d of %d criteria passed", criteria, criteria)
	if criteria == 1 {
		out = "The one criterion passed"
	}
	switch rounds {
	case 0:
		return out + " in the verify stage."
	case 1:
		return out + ", after the verify stage sent the work back once."
	}
	return out + fmt.Sprintf(", after the verify stage sent the work back %d times.", rounds)
}
