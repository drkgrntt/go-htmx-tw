// Command outreach manages the accessibility-pilot cold emails.
//
//	outreach import contacts.json   add contacts (email, entity, site_url, subject, body)
//	outreach send [--send]          preview the next batch; with --send, really send it
//	outreach optout <email>         record a STOP reply
//	outreach status                 counts by status
//
// It reads the site's .env (database, Mailgun) plus OUTREACH_FROM,
// OUTREACH_POSTAL_ADDRESS, OUTREACH_BASE_URL, and optionally
// OUTREACH_DAILY_CAP (default 10) and OUTREACH_GAP_SECONDS (default 30).
// Connecting runs the site's migration, which creates the contacts table.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/drkgrntt/htmx-test/database"
	"github.com/drkgrntt/htmx-test/models"
	"github.com/drkgrntt/htmx-test/outreach"
	"github.com/drkgrntt/htmx-test/utils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/mailgun/mailgun-go/v4"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: outreach import <file.json> | send [--send] | optout <email> | status")
		os.Exit(2)
	}
	if _, err := utils.LoadConfig("."); err != nil {
		fail(err)
	}
	database.Connect()
	db := database.GetDatabase()

	switch os.Args[1] {
	case "import":
		if len(os.Args) != 3 {
			fail(fmt.Errorf("usage: outreach import <file.json>"))
		}
		raw, err := os.ReadFile(os.Args[2])
		if err != nil {
			fail(err)
		}
		var contacts []models.OutreachContact
		if err := json.Unmarshal(raw, &contacts); err != nil {
			fail(err)
		}
		added, err := models.ImportContacts(db, contacts)
		if err != nil {
			fail(err)
		}
		fmt.Printf("imported %d new of %d\n", added, len(contacts))
	case "send":
		send := len(os.Args) > 2 && os.Args[2] == "--send"
		cfg := loadConfig()
		res, err := outreach.Run(dbStore{db}, mailgunSender{}, cfg, send, time.Now, time.Sleep, os.Stdout)
		fmt.Printf("sent %d, skipped %d, previewed %d\n", res.Sent, res.Skipped, res.Previewed)
		if err != nil {
			fail(err)
		}
	case "optout":
		if len(os.Args) != 3 {
			fail(fmt.Errorf("usage: outreach optout <email>"))
		}
		if err := models.OptOutByEmail(db, os.Args[2]); err != nil {
			fail(err)
		}
		fmt.Println("opted out:", models.NormalizeEmail(os.Args[2]))
	case "status":
		counts, err := models.StatusCounts(db)
		if err != nil {
			fail(err)
		}
		fmt.Println(counts)
	default:
		fail(fmt.Errorf("unknown command %q", os.Args[1]))
	}
}

func loadConfig() outreach.Config {
	capN, gap := 10, 30
	if v := os.Getenv("OUTREACH_DAILY_CAP"); v != "" {
		capN, _ = strconv.Atoi(v)
	}
	if v := os.Getenv("OUTREACH_GAP_SECONDS"); v != "" {
		gap, _ = strconv.Atoi(v)
	}
	return outreach.Config{
		From:          os.Getenv("OUTREACH_FROM"),
		PostalAddress: os.Getenv("OUTREACH_POSTAL_ADDRESS"),
		BaseURL:       os.Getenv("OUTREACH_BASE_URL"),
		DailyCap:      capN,
		Gap:           time.Duration(gap) * time.Second,
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

type dbStore struct{ db *sqlx.DB }

func (s dbStore) NewContacts(limit int) ([]models.OutreachContact, error) {
	return models.NewContacts(s.db, limit)
}
func (s dbStore) SentSince(since time.Time) (int, error)    { return models.SentSince(s.db, since) }
func (s dbStore) Status(id uuid.UUID) (string, error)       { return models.ContactStatus(s.db, id) }
func (s dbStore) MarkSent(id uuid.UUID, at time.Time) error { return models.MarkSent(s.db, id, at) }

type mailgunSender struct{}

func (mailgunSender) Send(m outreach.Message) error {
	config := utils.GetConfig()
	mg := mailgun.NewMailgun(config.MgDomain, config.MgApiKey)
	msg := mg.NewMessage(m.From, m.Subject, m.Body, m.To)
	for k, v := range m.Headers {
		msg.AddHeader(k, v)
	}
	msg.SetTracking(false)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, _, err := mg.Send(ctx, msg)
	return err
}
