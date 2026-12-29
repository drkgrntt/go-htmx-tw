package outreach

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/drkgrntt/htmx-test/models"
	"github.com/google/uuid"
)

func cfg() Config {
	return Config{From: "Derek Garnett <derek@example.com>", PostalAddress: "1 Test St, Town, MO 64000", BaseURL: "https://example.com", DailyCap: 2, Gap: time.Second}
}

func contact(email string) models.OutreachContact {
	return models.OutreachContact{Id: uuid.New(), Email: email, Subject: "Your site", Body: "Hello.", Token: strings.Repeat("t", 43), Status: models.StatusNew}
}

type fakeStore struct {
	contacts  []models.OutreachContact
	sentToday int
	status    map[uuid.UUID]string
	marked    []uuid.UUID
}

func (f *fakeStore) NewContacts(limit int) ([]models.OutreachContact, error) {
	if limit > len(f.contacts) {
		limit = len(f.contacts)
	}
	return f.contacts[:limit], nil
}
func (f *fakeStore) SentSince(time.Time) (int, error) { return f.sentToday, nil }
func (f *fakeStore) Status(id uuid.UUID) (string, error) {
	if s, ok := f.status[id]; ok {
		return s, nil
	}
	return models.StatusNew, nil
}
func (f *fakeStore) MarkSent(id uuid.UUID, _ time.Time) error {
	f.marked = append(f.marked, id)
	return nil
}

type fakeSender struct {
	sent []Message
	err  error
}

func (f *fakeSender) Send(m Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, m)
	return nil
}

func run(t *testing.T, st *fakeStore, sn *fakeSender, c Config, send bool) (Result, string, error) {
	t.Helper()
	var out bytes.Buffer
	res, err := Run(st, sn, c, send, time.Now, func(time.Duration) {}, &out)
	return res, out.String(), err
}

func TestComposeIncludesLinkAddressStopLineAndHeaders(t *testing.T) {
	m, err := Compose(contact("a@b.gov"), cfg())
	if err != nil {
		t.Fatal(err)
	}
	link := "https://example.com/optout/" + strings.Repeat("t", 43)
	for _, want := range []string{"Hello.", "1 Test St, Town, MO 64000", "reply STOP", link} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("body missing %q:\n%s", want, m.Body)
		}
	}
	if m.Headers["List-Unsubscribe"] != "<"+link+">, <mailto:derek@example.com?subject=STOP>" || m.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Errorf("bad unsubscribe headers: %v", m.Headers)
	}
}

func TestComposeRefusesAnIncompleteContactOrConfig(t *testing.T) {
	noToken := contact("a@b.gov")
	noToken.Token = ""
	if _, err := Compose(noToken, cfg()); err == nil {
		t.Error("a contact without a token must not compose")
	}
	noAddr := cfg()
	noAddr.PostalAddress = " "
	if _, err := Compose(contact("a@b.gov"), noAddr); err == nil {
		t.Error("a missing postal address must not compose")
	}
	http := cfg()
	http.BaseURL = "http://example.com"
	if _, err := Compose(contact("a@b.gov"), http); err == nil {
		t.Error("an http link must not compose")
	}
}

func TestDryRunSendsAndRecordsNothing(t *testing.T) {
	st := &fakeStore{contacts: []models.OutreachContact{contact("a@b.gov")}}
	sn := &fakeSender{}
	res, out, err := run(t, st, sn, cfg(), false)
	if err != nil || len(sn.sent) != 0 || len(st.marked) != 0 || res.Previewed != 1 || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("dry run leaked: res=%+v sent=%d marked=%d err=%v", res, len(sn.sent), len(st.marked), err)
	}
}

func TestSendRespectsTheDailyCap(t *testing.T) {
	st := &fakeStore{contacts: []models.OutreachContact{contact("a@b.gov"), contact("c@d.gov"), contact("e@f.gov")}, sentToday: 1}
	sn := &fakeSender{}
	res, _, err := run(t, st, sn, cfg(), true) // cap 2, 1 already sent today
	if err != nil || res.Sent != 1 || len(sn.sent) != 1 {
		t.Fatalf("want exactly 1 send, got res=%+v err=%v", res, err)
	}
}

func TestSendDoesNothingOnceTheCapIsReached(t *testing.T) {
	st := &fakeStore{contacts: []models.OutreachContact{contact("a@b.gov")}, sentToday: 2}
	sn := &fakeSender{}
	res, out, _ := run(t, st, sn, cfg(), true)
	if res.Sent != 0 || len(sn.sent) != 0 || !strings.Contains(out, "cap reached") {
		t.Fatalf("cap not honored: %+v %q", res, out)
	}
}

func TestAContactWhoOptedOutAfterTheListWasReadIsNeverSent(t *testing.T) {
	c := contact("a@b.gov")
	st := &fakeStore{contacts: []models.OutreachContact{c}, status: map[uuid.UUID]string{c.Id: models.StatusOptedOut}}
	sn := &fakeSender{}
	res, _, err := run(t, st, sn, cfg(), true)
	if err != nil || res.Sent != 0 || res.Skipped != 1 || len(sn.sent) != 0 || len(st.marked) != 0 {
		t.Fatalf("opted-out contact was emailed: res=%+v sent=%d err=%v", res, len(sn.sent), err)
	}
}

func TestSendRecordsEachSendAndStopsAtTheFirstFailure(t *testing.T) {
	st := &fakeStore{contacts: []models.OutreachContact{contact("a@b.gov"), contact("c@d.gov")}}
	sn := &fakeSender{err: errors.New("mailgun down")}
	res, _, err := run(t, st, sn, cfg(), true)
	if err == nil || res.Sent != 0 || len(st.marked) != 0 {
		t.Fatalf("a failed send must stop and record nothing: res=%+v marked=%d err=%v", res, len(st.marked), err)
	}
}
