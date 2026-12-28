package mail

import (
	"strings"
	"testing"
	"time"
)

// Every message has a subject and both bodies, carries its link, and escapes what a person wrote.
func TestEveryTemplateRenders(t *testing.T) {
	const bad = `<script>alert("x")</script>`
	const link = "https://reet.example/go?token=abc"
	d := Data{Name: bad, Email: "sam@example.com", Team: bad, List: bad, Ticket: bad, Actor: bad, Role: "member", Link: link,
		Base: "https://reet.example", Inviter: bad, Instance: "reet.example", Machine: bad, Pipeline: bad, Detail: bad, Why: bad,
		Audience: "members", When: time.Now(), Expires: time.Now().Add(time.Hour), Minutes: 30}
	if len(Templates()) != len(messages) {
		t.Errorf("Templates lists %d messages, and there are %d", len(Templates()), len(messages))
	}
	for _, name := range Templates() {
		t.Run(name, func(t *testing.T) {
			out, err := Compose(name, d)
			if err != nil {
				t.Fatal(err)
			}
			if out.Subject == "" || strings.ContainsAny(out.Subject, "\r\n") {
				t.Errorf("subject %q", out.Subject)
			}
			if name == TplTest {
				return // it only shows that mail arrives, so it has no link
			}
			if !strings.Contains(out.Text, link) || !strings.Contains(out.HTML, link) {
				t.Error("a body has no link")
			}
			if strings.Contains(out.HTML, "<script") {
				t.Error("the HTML holds what a person wrote as markup")
			}
		})
	}
}
