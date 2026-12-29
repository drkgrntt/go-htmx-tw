package models

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// Contact statuses. opted_out is final: nothing moves a contact out of it.
const (
	StatusNew      = "new"
	StatusSent     = "sent"
	StatusOptedOut = "opted_out"
)

// OutreachContact is one person we may email once, and the secret token in
// their opt-out link. See outreach/ and controllers/optout.go.
type OutreachContact struct {
	Id         uuid.UUID  `db:"id" json:"-"`
	Email      string     `db:"email" json:"email"`
	Entity     string     `db:"entity" json:"entity"`
	SiteUrl    string     `db:"site_url" json:"site_url"`
	Subject    string     `db:"subject" json:"subject"`
	Body       string     `db:"body" json:"body"`
	Token      string     `db:"token" json:"-"`
	Status     string     `db:"status" json:"-"`
	SentAt     *time.Time `db:"sent_at" json:"-"`
	OptedOutAt *time.Time `db:"opted_out_at" json:"-"`
	CreatedAt  time.Time  `db:"created_at" json:"-"`
}

// NewToken returns 32 random bytes as 43 URL-safe characters.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// ImportContacts adds contacts that are not already known and returns how many
// were new. An existing email is left alone, so a re-import can't reset an
// opt-out.
func ImportContacts(db *sqlx.DB, contacts []OutreachContact) (int, error) {
	added := 0
	for _, c := range contacts {
		res, err := db.Exec(`INSERT INTO outreach_contacts (email, entity, site_url, subject, body, token)
			VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (email) DO NOTHING`,
			NormalizeEmail(c.Email), c.Entity, c.SiteUrl, c.Subject, c.Body, NewToken())
		if err != nil {
			return added, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			added++
		}
	}
	return added, nil
}

// NewContacts returns contacts not yet emailed, oldest first.
func NewContacts(db *sqlx.DB, limit int) ([]OutreachContact, error) {
	var out []OutreachContact
	err := db.Select(&out, "SELECT * FROM outreach_contacts WHERE status = 'new' ORDER BY created_at, email LIMIT $1", limit)
	return out, err
}

// SentSince counts emails sent at or after since.
func SentSince(db *sqlx.DB, since time.Time) (int, error) {
	var n int
	err := db.Get(&n, "SELECT count(*) FROM outreach_contacts WHERE sent_at >= $1", since)
	return n, err
}

func ContactStatus(db *sqlx.DB, id uuid.UUID) (string, error) {
	var s string
	err := db.Get(&s, "SELECT status FROM outreach_contacts WHERE id = $1", id)
	return s, err
}

// MarkSent records a send. It only moves a contact that is still new, so an
// opt-out that arrived meanwhile is never overwritten.
func MarkSent(db *sqlx.DB, id uuid.UUID, at time.Time) error {
	_, err := db.Exec("UPDATE outreach_contacts SET status = 'sent', sent_at = $2 WHERE id = $1 AND status = 'new'", id, at)
	return err
}

// OptOutByToken opts the contact out. It is idempotent, and an unknown token
// is not an error (the page answers the same either way).
func OptOutByToken(db *sqlx.DB, token string) error {
	_, err := db.Exec("UPDATE outreach_contacts SET status = 'opted_out', opted_out_at = COALESCE(opted_out_at, NOW()) WHERE token = $1", token)
	return err
}

// OptOutByEmail handles a STOP reply. An address we never imported is added as
// opted out, so a later import can't contact it.
func OptOutByEmail(db *sqlx.DB, email string) error {
	_, err := db.Exec(`INSERT INTO outreach_contacts (email, token, status, opted_out_at) VALUES ($1, $2, 'opted_out', NOW())
		ON CONFLICT (email) DO UPDATE SET status = 'opted_out', opted_out_at = COALESCE(outreach_contacts.opted_out_at, NOW())`,
		NormalizeEmail(email), NewToken())
	return err
}

func StatusCounts(db *sqlx.DB) (map[string]int, error) {
	rows := []struct {
		Status string `db:"status"`
		N      int    `db:"n"`
	}{}
	if err := db.Select(&rows, "SELECT status, count(*) AS n FROM outreach_contacts GROUP BY status"); err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, r := range rows {
		out[r.Status] = r.N
	}
	return out, nil
}
