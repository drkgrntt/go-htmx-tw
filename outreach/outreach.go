// Package outreach sends the one-off cold emails for the accessibility pilot.
// The rules live here, apart from the database and Mailgun, so they can be
// tested: only contacts still "new" are emailed, a daily cap holds, every
// email carries the opt-out link and postal address, and a dry run sends and
// records nothing.
package outreach

import (
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"time"

	"github.com/drkgrntt/htmx-test/models"
	"github.com/google/uuid"
)

type Config struct {
	From          string // "Derek Garnett <derek@derekgarnett.com>"
	PostalAddress string // required by CAN-SPAM; read from the environment, never committed
	BaseURL       string // https://derekgarnett.com
	DailyCap      int
	Gap           time.Duration
}

func (c Config) Validate() error {
	if _, err := mail.ParseAddress(c.From); err != nil {
		return errors.New("OUTREACH_FROM must be a valid address")
	}
	if strings.TrimSpace(c.PostalAddress) == "" {
		return errors.New("OUTREACH_POSTAL_ADDRESS is required (CAN-SPAM)")
	}
	if !strings.HasPrefix(c.BaseURL, "https://") {
		return errors.New("OUTREACH_BASE_URL must start with https://")
	}
	if c.DailyCap < 1 || c.DailyCap > 50 {
		return errors.New("OUTREACH_DAILY_CAP must be between 1 and 50")
	}
	return nil
}

type Message struct {
	From, To, Subject, Body string
	Headers                 map[string]string
}

// OptOutURL is the per-recipient link.
func OptOutURL(baseURL, token string) string {
	return strings.TrimRight(baseURL, "/") + "/optout/" + token
}

// Compose builds the email: the personalised body, then the STOP line, the
// opt-out link and the postal address.
func Compose(c models.OutreachContact, cfg Config) (Message, error) {
	if err := cfg.Validate(); err != nil {
		return Message{}, err
	}
	if c.Token == "" || c.Email == "" || strings.TrimSpace(c.Subject) == "" || strings.TrimSpace(c.Body) == "" {
		return Message{}, fmt.Errorf("contact %q is missing email, subject, body or token", c.Email)
	}
	from, _ := mail.ParseAddress(cfg.From)
	link := OptOutURL(cfg.BaseURL, c.Token)
	body := strings.TrimRight(c.Body, "\n") + "\n\n--\n" + from.Name + "\n" + cfg.PostalAddress +
		"\n\nIf you'd rather not hear from me again, reply STOP or opt out here:\n" + link + "\n"
	return Message{
		From:    cfg.From,
		To:      c.Email,
		Subject: c.Subject,
		Body:    body,
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + link + ">, <mailto:" + from.Address + "?subject=STOP>",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}, nil
}

type Store interface {
	NewContacts(limit int) ([]models.OutreachContact, error)
	SentSince(since time.Time) (int, error)
	Status(id uuid.UUID) (string, error)
	MarkSent(id uuid.UUID, at time.Time) error
}

type Sender interface{ Send(Message) error }

type Result struct{ Sent, Skipped, Previewed int }

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// Run emails up to the day's remaining cap. With send false it only prints
// each email and records nothing. It stops at the first send failure.
func Run(store Store, sender Sender, cfg Config, send bool, now func() time.Time, sleep func(time.Duration), out io.Writer) (Result, error) {
	var res Result
	if err := cfg.Validate(); err != nil {
		return res, err
	}
	sentToday, err := store.SentSince(startOfDay(now()))
	if err != nil {
		return res, err
	}
	remaining := cfg.DailyCap - sentToday
	if remaining <= 0 {
		fmt.Fprintf(out, "daily cap reached (%d sent today)\n", sentToday)
		return res, nil
	}
	contacts, err := store.NewContacts(remaining)
	if err != nil {
		return res, err
	}
	for i, c := range contacts {
		msg, err := Compose(c, cfg)
		if err != nil {
			return res, err
		}
		if !send {
			fmt.Fprintf(out, "DRY RUN (nothing sent)\nTo: %s\nFrom: %s\nSubject: %s\n\n%s\n----\n", msg.To, msg.From, msg.Subject, msg.Body)
			res.Previewed++
			continue
		}
		// Re-check right before sending: an opt-out may have landed since the list was read.
		status, err := store.Status(c.Id)
		if err != nil {
			return res, err
		}
		if status != models.StatusNew {
			fmt.Fprintf(out, "skipped %s (now %s)\n", c.Email, status)
			res.Skipped++
			continue
		}
		if err := sender.Send(msg); err != nil {
			return res, fmt.Errorf("send to %s failed, stopping: %w", c.Email, err)
		}
		if err := store.MarkSent(c.Id, now()); err != nil {
			return res, fmt.Errorf("sent to %s but could not record it, stopping: %w", c.Email, err)
		}
		fmt.Fprintf(out, "sent %s\n", c.Email)
		res.Sent++
		if i < len(contacts)-1 {
			sleep(cfg.Gap)
		}
	}
	return res, nil
}
