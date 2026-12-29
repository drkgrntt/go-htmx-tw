package models

import (
	"os"
	"testing"
	"time"

	"github.com/drkgrntt/htmx-test/database"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// These run against a throwaway Postgres only: set OUTREACH_TEST_DSN, e.g.
// "host=localhost port=55432 user=postgres password=test dbname=postgres sslmode=disable".
// They create and empty outreach_contacts, so never point them at real data.
func testDB(t *testing.T) *sqlx.DB {
	dsn := os.Getenv("OUTREACH_TEST_DSN")
	if dsn == "" {
		t.Skip("OUTREACH_TEST_DSN not set")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.MustExec(`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`)
	db.MustExec(database.OutreachSchema)
	db.MustExec("DELETE FROM outreach_contacts")
	return db
}

func two(t *testing.T, db *sqlx.DB) (OutreachContact, OutreachContact) {
	t.Helper()
	n, err := ImportContacts(db, []OutreachContact{
		{Email: " A@Town.gov ", Entity: "A", Subject: "s", Body: "b"},
		{Email: "b@town.gov", Entity: "B", Subject: "s", Body: "b"},
	})
	if err != nil || n != 2 {
		t.Fatalf("import: %d %v", n, err)
	}
	cs, _ := NewContacts(db, 10)
	if len(cs) != 2 {
		t.Fatalf("want 2 new, got %d", len(cs))
	}
	return cs[0], cs[1]
}

func TestImportNormalizesAndNeverResetsAnOptOut(t *testing.T) {
	db := testDB(t)
	a, _ := two(t, db)
	if a.Email != "a@town.gov" || len(a.Token) != 43 {
		t.Fatalf("bad email or token: %q %q", a.Email, a.Token)
	}
	if err := OptOutByToken(db, a.Token); err != nil {
		t.Fatal(err)
	}
	if n, _ := ImportContacts(db, []OutreachContact{{Email: "A@town.gov", Subject: "s", Body: "b"}}); n != 0 {
		t.Fatalf("re-import must add nothing, added %d", n)
	}
	if s, _ := ContactStatus(db, a.Id); s != StatusOptedOut {
		t.Fatalf("re-import reset the opt-out: %s", s)
	}
}

func TestOptOutByTokenIsIdempotentAndUnknownTokenIsHarmless(t *testing.T) {
	db := testDB(t)
	a, b := two(t, db)
	for i := 0; i < 2; i++ {
		if err := OptOutByToken(db, a.Token); err != nil {
			t.Fatal(err)
		}
	}
	if err := OptOutByToken(db, "no-such-token"); err != nil {
		t.Fatal(err)
	}
	if s, _ := ContactStatus(db, a.Id); s != StatusOptedOut {
		t.Fatalf("a: %s", s)
	}
	if s, _ := ContactStatus(db, b.Id); s != StatusNew {
		t.Fatalf("b must be untouched: %s", s)
	}
}

func TestMarkSentNeverOverwritesAnOptOut(t *testing.T) {
	db := testDB(t)
	a, b := two(t, db)
	OptOutByToken(db, a.Token)
	MarkSent(db, a.Id, time.Now())
	MarkSent(db, b.Id, time.Now())
	if s, _ := ContactStatus(db, a.Id); s != StatusOptedOut {
		t.Fatalf("opt-out overwritten: %s", s)
	}
	if s, _ := ContactStatus(db, b.Id); s != StatusSent {
		t.Fatalf("b should be sent: %s", s)
	}
	if n, _ := SentSince(db, time.Now().Add(-time.Hour)); n != 1 {
		t.Fatalf("want 1 sent in the last hour, got %d", n)
	}
	if c, _ := NewContacts(db, 10); len(c) != 0 {
		t.Fatalf("nobody should be new, got %d", len(c))
	}
}

func TestOptOutByEmailCoversKnownAndUnknownAddresses(t *testing.T) {
	db := testDB(t)
	a, _ := two(t, db)
	if err := OptOutByEmail(db, "A@town.gov"); err != nil {
		t.Fatal(err)
	}
	if err := OptOutByEmail(db, "stranger@else.org"); err != nil {
		t.Fatal(err)
	}
	if s, _ := ContactStatus(db, a.Id); s != StatusOptedOut {
		t.Fatalf("known: %s", s)
	}
	if n, _ := ImportContacts(db, []OutreachContact{{Email: "stranger@else.org", Subject: "s", Body: "b"}}); n != 0 {
		t.Fatal("an unknown STOP address must block a later import")
	}
	counts, _ := StatusCounts(db)
	if counts[StatusOptedOut] != 2 || counts[StatusNew] != 1 {
		t.Fatalf("counts: %v", counts)
	}
}
