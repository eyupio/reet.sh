package store

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func operatorFixture(t *testing.T) (*Store, User) {
	t.Helper()
	s := newStore(t)
	return s, auditUser(t, s, "owner@example.com", "owner")
}

func TestAnOperatorTokenWorksUntilItExpiresOrIsRevoked(t *testing.T) {
	s, owner := operatorFixture(t)
	at := time.Now().UnixMilli()
	soon := at + 1000
	tok, err := s.CreateOperatorToken(owner.ID, "  nightly copy ", "op-hash", soon)
	if err != nil {
		t.Fatal(err)
	}
	if tok.Name != "nightly copy" || tok.ExpiresAt != soon {
		t.Fatalf("made %+v", tok)
	}
	got, ok, err := s.OperatorTokenFor("op-hash", at)
	if err != nil || !ok || got.ID != tok.ID || got.UserID != owner.ID {
		t.Fatalf("a fresh token: %+v %v %v", got, ok, err)
	}
	if _, ok, _ := s.OperatorTokenFor("op-hash", soon+1); ok {
		t.Fatal("an expired token was accepted")
	}
	if _, ok, _ := s.OperatorTokenFor("other-hash", at); ok {
		t.Fatal("an unknown token was accepted")
	}
	if err := s.RevokeOperatorToken(owner.ID, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("op-hash", at); ok {
		t.Fatal("a revoked token was accepted")
	}
	if err := s.RevokeOperatorToken(owner.ID, tok.ID); err != ErrNotFound {
		t.Fatalf("revoking twice: %v", err)
	}
}

func TestAnOperatorTokenWithNoExpiryNeverExpires(t *testing.T) {
	s, owner := operatorFixture(t)
	if _, err := s.CreateOperatorToken(owner.ID, "forever", "op-hash", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("op-hash", time.Now().Add(100*365*24*time.Hour).UnixMilli()); !ok {
		t.Fatal("a token with no expiry stopped working")
	}
}

func TestTheOperatorTokenListHoldsLiveTokensWithTheirLastUse(t *testing.T) {
	s, owner := operatorFixture(t)
	a, _ := s.CreateOperatorToken(owner.ID, "a", "hash-a", 0)
	b, _ := s.CreateOperatorToken(owner.ID, "b", "hash-b", 0)
	if err := s.RevokeOperatorToken(owner.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-b", 5000); !ok {
		t.Fatal("fixture: the token does not work")
	}
	list, err := s.ListOperatorTokens(owner.ID)
	if err != nil || len(list) != 1 || list[0].ID != b.ID || list[0].LastUsedAt != 5000 {
		t.Fatalf("list: %+v %v", list, err)
	}
}

// Only the owner who made a token can see or end it.
func TestOneOwnersOperatorTokensAreNotAnotherOwnersToRevoke(t *testing.T) {
	s, owner := operatorFixture(t)
	other := auditUser(t, s, "other@example.com", "admin")
	tok, _ := s.CreateOperatorToken(owner.ID, "a", "hash-a", 0)
	if err := s.RevokeOperatorToken(other.ID, tok.ID); err != ErrNotFound {
		t.Fatalf("another account revoking: %v", err)
	}
	if list, _ := s.ListOperatorTokens(other.ID); len(list) != 0 {
		t.Fatalf("another account lists %+v", list)
	}
}

// A token is the owner's grant, so it ends with the owner's standing.
func TestOperatorTokensEndWhenOwnershipMovesOn(t *testing.T) {
	s, owner := operatorFixture(t)
	next := auditUser(t, s, "next@example.com", "admin")
	if _, err := s.CreateOperatorToken(owner.ID, "a", "hash-a", 0); err != nil {
		t.Fatal(err)
	}
	if err := s.TransferOwner(owner.ID, next.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-a", time.Now().UnixMilli()); ok {
		t.Fatal("a token outlived the hand-over")
	}
	// Taking the role back must not bring it back to life.
	if err := s.TransferOwner(next.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-a", time.Now().UnixMilli()); ok {
		t.Fatal("a token came back when the owner did")
	}
}

func TestResettingTheOwnersCredentialsRevokesTheirOperatorTokens(t *testing.T) {
	s, owner := operatorFixture(t)
	if _, err := s.CreateOperatorToken(owner.ID, "a", "hash-a", 0); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeUserTokens(owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-a", time.Now().UnixMilli()); ok {
		t.Fatal("an operator token survived the credential reset")
	}
}

// A disabled owner's tokens stop at once, whatever else is true of them.
func TestAnOperatorTokenNeedsItsOwnerToBeAnEnabledOwner(t *testing.T) {
	s, owner := operatorFixture(t)
	if _, err := s.CreateOperatorToken(owner.ID, "a", "hash-a", 0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserDisabled(owner.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-a", time.Now().UnixMilli()); ok {
		t.Fatal("a disabled owner's token was accepted")
	}
	// A role changed any way but a hand-over (a restore that names a new owner
	// does it) leaves the token's row alone, so the lookup must check it.
	if err := s.SetUserDisabled(owner.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-a", time.Now().UnixMilli()); !ok {
		t.Fatal("fixture: the owner's token does not work")
	}
	if err := s.UpdateUserRole(owner.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.OperatorTokenFor("hash-a", time.Now().UnixMilli()); ok {
		t.Fatal("a token was accepted for an account that is no longer the owner")
	}
}

// A copy's operator tokens come across by default, as personal tokens do, and
// --drop-tokens ends them with the rest.
func TestAnOperatorTokenInARestoredCopyEndsWithDropTokens(t *testing.T) {
	path := restoreFixture(t)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO operator_tokens(user_id,name,hash,created_at)
		SELECT id,'nightly','op-hash',1 FROM users WHERE role='owner' AND disabled_at=0 LIMIT 1`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	const live = `SELECT COUNT(*) FROM operator_tokens WHERE revoked_at=0`
	if _, err := AdaptDatabaseFile(context.Background(), path, AdaptOptions{}); err != nil || rows(t, path, live) != 1 {
		t.Fatalf("a default restore changed the operator token: %v", err)
	}
	ad, err := AdaptDatabaseFile(context.Background(), path, AdaptOptions{DropTokens: true})
	if err != nil || ad.OperatorTokensRevoked != 1 {
		t.Fatalf("adapt: %+v %v", ad, err)
	}
	if rows(t, path, live) != 0 {
		t.Fatal("an operator token survived --drop-tokens")
	}
}
