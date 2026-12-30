package controllers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

type fakeSampleStore struct {
	saved  [][2]string
	exists bool
	err    error
}

func (f *fakeSampleStore) Save(email, host string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	if f.exists {
		return false, nil
	}
	f.saved = append(f.saved, [2]string{email, host})
	return true, nil
}

func sampleApp(store *fakeSampleStore, notifyErr error) (*fiber.App, *[][2]string) {
	notified := &[][2]string{}
	app := fiber.New()
	c := &SampleController{store: store, cap: newDailyCap(sampleDailyCap, time.Now), run: func(f func()) { f() },
		notify: func(email, host string) error {
			*notified = append(*notified, [2]string{email, host})
			return notifyErr
		}}
	c.registerApiRoutes(app.Group("/api"))
	return app, notified
}

func sampleForm(overrides map[string]string) string {
	v := url.Values{"email": {"Clerk@CityOfX.gov"}, "site": {"https://www.cityofx.gov/clerk"}}
	for k, val := range overrides {
		v.Set(k, val)
	}
	return v.Encode()
}

const samplePath = "/api/accessibility/sample"

func TestSampleRequestSavesAndNotifiesWithoutLogin(t *testing.T) {
	store := &fakeSampleStore{}
	app, notified := sampleApp(store, nil)
	res, body := do(t, app, "POST", samplePath, urlencoded, sampleForm(nil))
	if res.StatusCode != 200 || !strings.Contains(body, "www.cityofx.gov") {
		t.Fatalf("want 200 naming the site, got %d %q", res.StatusCode, body)
	}
	want := [2]string{"clerk@cityofx.gov", "www.cityofx.gov"}
	if len(store.saved) != 1 || store.saved[0] != want || len(*notified) != 1 || (*notified)[0] != want {
		t.Fatalf("want one normalized save and one notice %v, got %v / %v", want, store.saved, *notified)
	}
}

func TestSampleRequestAlreadyOnFileSaysThanksButDoesNotNotifyAgain(t *testing.T) {
	app, notified := sampleApp(&fakeSampleStore{exists: true}, nil)
	res, body := do(t, app, "POST", samplePath, urlencoded, sampleForm(nil))
	if res.StatusCode != 200 || !strings.Contains(body, "cityofx.gov") || len(*notified) != 0 {
		t.Fatalf("want 200 and no second notice, got %d %q %v", res.StatusCode, body, *notified)
	}
}

func TestSampleRequestRejectsBadInput(t *testing.T) {
	cases := map[string]map[string]string{
		"no email":           {"email": ""},
		"email without @":    {"email": "clerk"},
		"display-name form":  {"email": "Clerk <clerk@cityofx.gov>"},
		"email with a space": {"email": "cl erk@cityofx.gov"},
		"long email":         {"email": strings.Repeat("a", maxEmailLength) + "@x.gov"},
		"no site":            {"site": ""},
		"localhost site":     {"site": "http://localhost:8080"},
		"ip site":            {"site": "169.254.169.254"},
		"junk site":          {"site": "not a site"},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			store := &fakeSampleStore{}
			app, notified := sampleApp(store, nil)
			res, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(overrides))
			if res.StatusCode != http.StatusUnprocessableEntity || len(store.saved) != 0 || len(*notified) != 0 {
				t.Fatalf("want 422 and nothing saved, got %d saved=%v notified=%v", res.StatusCode, store.saved, *notified)
			}
		})
	}
}

func TestSampleRequestHoneypotSavesNothing(t *testing.T) {
	store := &fakeSampleStore{}
	app, notified := sampleApp(store, nil)
	res, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(map[string]string{"company_url": "http://spam"}))
	if res.StatusCode != 200 || len(store.saved) != 0 || len(*notified) != 0 {
		t.Fatalf("want a quiet 200, got %d saved=%v notified=%v", res.StatusCode, store.saved, *notified)
	}
}

func TestSampleRequestStoreFailureIsAPlain500WithoutDetails(t *testing.T) {
	store := &fakeSampleStore{err: errors.New("pq: password authentication failed for user x")}
	app, notified := sampleApp(store, nil)
	res, body := do(t, app, "POST", samplePath, urlencoded, sampleForm(nil))
	if res.StatusCode != 500 || strings.Contains(body, "pq:") || strings.Contains(body, "password") || len(*notified) != 0 {
		t.Fatalf("want a plain 500 and no notice, got %d %q %v", res.StatusCode, body, *notified)
	}
	if !strings.Contains(body, "hey@derekgarnett.com") {
		t.Fatalf("a failure must tell the visitor how to reach me, got %q", body)
	}
}

func TestSampleRequestStaysSavedWhenTheNoticeFails(t *testing.T) {
	store := &fakeSampleStore{}
	app, _ := sampleApp(store, errors.New("mailgun down"))
	res, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(nil))
	if res.StatusCode != 200 || len(store.saved) != 1 {
		t.Fatalf("a saved request is a success even if the email to me failed, got %d saved=%v", res.StatusCode, store.saved)
	}
}

func TestSampleRequestIsRateLimitedPerVisitor(t *testing.T) {
	app, _ := sampleApp(&fakeSampleStore{}, nil)
	var last int
	for i := 0; i < sampleLimit+1; i++ {
		res, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(map[string]string{"site": "town" + string(rune('a'+i)) + ".gov"}))
		last = res.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("want 429 after %d requests, got %d", sampleLimit, last)
	}
}

func TestSampleRequestAcceptsOrdinaryAddresses(t *testing.T) {
	for _, e := range []string{"clerk@cityofx.gov", "j.smith+sample@mail.cityofx.mo.us", "a-b_c@x-y.org"} {
		store := &fakeSampleStore{}
		app, _ := sampleApp(store, nil)
		res, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(map[string]string{"email": e}))
		if res.StatusCode != 200 || len(store.saved) != 1 {
			t.Errorf("%q: want accepted, got %d saved=%v", e, res.StatusCode, store.saved)
		}
	}
}

func TestIPBucketGroupsIPv6ByPrefix(t *testing.T) {
	cases := []struct {
		a, b string
		same bool
	}{
		{"2001:db8:1:2::1", "2001:db8:1:2:ffff::9", true},
		{"2001:db8:1:2::1", "2001:db8:1:3::1", false},
		{"203.0.113.5", "203.0.113.5", true},
		{"203.0.113.5", "203.0.113.6", false},
		{"::ffff:203.0.113.5", "203.0.113.5", true},
	}
	for _, c := range cases {
		if got := ipBucket(c.a) == ipBucket(c.b); got != c.same {
			t.Errorf("ipBucket(%q)==ipBucket(%q) is %v, want %v", c.a, c.b, got, c.same)
		}
	}
	if ipBucket("not an ip") != "not an ip" {
		t.Error("unparseable input should pass through unchanged")
	}
}

func TestDailyCapStopsAfterTheLimitAndResetsNextDay(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	c := newDailyCap(2, func() time.Time { return now })
	if !c.allow() || !c.allow() {
		t.Fatal("first two must be allowed")
	}
	if c.allow() {
		t.Fatal("third must be refused")
	}
	now = now.Add(24 * time.Hour)
	if !c.allow() {
		t.Fatal("a new day must reset the count")
	}
}

func TestSampleRequestGlobalCapReturns429AndSavesNothingMore(t *testing.T) {
	store := &fakeSampleStore{}
	notified := &[][2]string{}
	c := &SampleController{store: store, cap: newDailyCap(1, time.Now), run: func(f func()) { f() },
		notify: func(e, h string) error { *notified = append(*notified, [2]string{e, h}); return nil }}
	app := fiber.New()
	c.registerApiRoutes(app.Group("/api"))
	r1, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(nil))
	r2, body := do(t, app, "POST", samplePath, urlencoded, sampleForm(map[string]string{"site": "other.gov"}))
	if r1.StatusCode != 200 || r2.StatusCode != http.StatusTooManyRequests || len(store.saved) != 1 || len(*notified) != 1 {
		t.Fatalf("want 200 then 429 with one save, got %d %d saved=%v", r1.StatusCode, r2.StatusCode, store.saved)
	}
	if !strings.Contains(body, "hey@derekgarnett.com") {
		t.Fatalf("a refusal must say how to reach me, got %q", body)
	}
}

func TestSampleNoticeRunsOffTheRequestAndSurvivesAPanic(t *testing.T) {
	store := &fakeSampleStore{}
	done := make(chan struct{})
	block := make(chan struct{})
	c := &SampleController{store: store, cap: newDailyCap(10, time.Now),
		notify: func(e, h string) error { defer close(done); <-block; panic("boom") }}
	app := fiber.New()
	c.registerApiRoutes(app.Group("/api"))
	res, _ := do(t, app, "POST", samplePath, urlencoded, sampleForm(nil))
	if res.StatusCode != 200 {
		t.Fatalf("the response must not wait for the notice, got %d", res.StatusCode)
	}
	close(block)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("notice never ran")
	}
	time.Sleep(50 * time.Millisecond) // a panic that escaped would have crashed the test binary
}
