package store

import "testing"

func TestASessionStartIsReservedForItsAccountForGood(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "starts"), projectUser(t, s, "other-starts")
	rid := "0123456789abcdef0123456789abcdef"
	if got, err := s.SessionStartReservedFor(uid, rid); err != nil || got {
		t.Fatalf("reserved before it was: %v %v", got, err)
	}
	for range 2 { // reserving again is harmless
		if err := s.ReserveSessionStartFor(uid, rid); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.SessionStartReservedFor(uid, rid); err != nil || !got {
		t.Fatalf("not reserved: %v %v", got, err)
	}
	if got, err := s.SessionStartReservedFor(other, rid); err != nil || got {
		t.Fatalf("another account's: %v %v", got, err)
	}
	if err := s.ForgetSessionStartFor(uid, rid); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SessionStartReservedFor(uid, rid); err != nil || got {
		t.Fatalf("still reserved once forgotten: %v %v", got, err)
	}
}
