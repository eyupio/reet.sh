package store

import (
	"testing"
	"time"
)

// The Skills page asks whether each published skill's public page still follows
// it, and the answer loads and hashes the whole bundle. That is a read, so it
// must not queue for the single writer connection, or every other request waits
// behind it.
func TestThePublicPageCheckReadsWithoutTheWriterConnection(t *testing.T) {
	st := newStore(t)
	user, err := st.CreateUser("sam@example.com", "Sam", "member", "x")
	if err != nil {
		t.Fatal(err)
	}
	writer, err := st.db.Begin() // holds the one writer connection
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	done := make(chan error, 1)
	go func() {
		_, err := st.SkillPublicProblemFor(user.ID, "no-such-item")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the check waited for the writer connection")
	}
}
