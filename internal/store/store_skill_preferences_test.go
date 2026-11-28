package store

import (
	"errors"
	"fmt"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbuddy"
)

func TestSkillPreferencesRoundTripAndReplace(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	base, err := s.SkillPreferencesFor(uid)
	if err != nil || base.Version != 0 || len(base.Pins) != 0 {
		t.Fatal(base, err)
	}
	in := skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{
		{SkillID: "library:one", Stage: "code"},
		{SkillID: "library:two", Scenario: "bugfix", TestType: "regression"},
	}}
	saved, err := s.SaveSkillPreferencesFor(uid, in)
	if err != nil || saved.Version != 1 || len(saved.Pins) != 2 {
		t.Fatal(saved, err)
	}
	if saved.Pins[0].SkillID != "library:one" || saved.Pins[1].Scenario != "bugfix" {
		t.Fatal(saved.Pins)
	}
	again, err := s.SaveSkillPreferencesFor(uid, saved)
	if err != nil || again.Version != 1 {
		t.Fatal("an unchanged set moved the version", again, err)
	}
	saved.Pins = saved.Pins[:1]
	next, err := s.SaveSkillPreferencesFor(uid, saved)
	if err != nil || next.Version != 2 || len(next.Pins) != 1 {
		t.Fatal(next, err)
	}
	if _, err := s.SaveSkillPreferencesFor(uid, skillbuddy.SkillPreferences{Version: 1}); !errors.Is(err, ErrSkillPreferencesStale) {
		t.Fatal("stale version accepted", err)
	}
}

func TestSkillPreferencesRejectUnknownValuesAndTooManyPins(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	for _, pin := range []skillbuddy.SkillPin{
		{SkillID: "library:one", Stage: "deploy"},
		{SkillID: "library:one", Scenario: "party"},
		{SkillID: "library:one", DesignType: "graphics"},
		{SkillID: "library:one", TestType: "vibes"},
		{SkillID: ""},
	} {
		if _, err := s.SaveSkillPreferencesFor(uid, skillbuddy.SkillPreferences{Pins: []skillbuddy.SkillPin{pin}}); err == nil {
			t.Fatalf("accepted bad pin %+v", pin)
		}
	}
	many := make([]skillbuddy.SkillPin, MaxSkillPins+1)
	for i := range many {
		many[i] = skillbuddy.SkillPin{SkillID: fmt.Sprintf("library:%d", i)}
	}
	if _, err := s.SaveSkillPreferencesFor(uid, skillbuddy.SkillPreferences{Pins: many}); err == nil {
		t.Fatal("accepted more than the pin limit")
	}
	dup := []skillbuddy.SkillPin{{SkillID: "library:one"}, {SkillID: "library:one"}}
	if _, err := s.SaveSkillPreferencesFor(uid, skillbuddy.SkillPreferences{Pins: dup}); err == nil {
		t.Fatal("accepted a duplicate pin")
	}
}
