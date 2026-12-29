package controllers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

type fakeOptOutStore struct {
	opted []string
	err   error
}

func (f *fakeOptOutStore) OptOutByToken(token string) error {
	if f.err != nil {
		return f.err
	}
	f.opted = append(f.opted, token)
	return nil
}

var goodToken = strings.Repeat("a", 43)

func optOutApp(store *fakeOptOutStore) *fiber.App {
	app := fiber.New()
	(&OptOutController{store: store}).registerViewRoutes(app.Group("/"))
	return app
}

func do(t *testing.T, app *fiber.App, method, path, contentType, body string) (*http.Response, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(res.Body)
	return res, string(text)
}

func TestOptOutGetShowsAButtonAndChangesNothing(t *testing.T) {
	store := &fakeOptOutStore{}
	res, body := do(t, optOutApp(store), "GET", "/optout/"+goodToken, "", "")
	if res.StatusCode != 200 || !strings.Contains(body, "<button") {
		t.Fatalf("want a page with a button, got %d %q", res.StatusCode, body)
	}
	if len(store.opted) != 0 {
		t.Fatalf("GET must not opt anyone out, got %v", store.opted)
	}
}

func TestOptOutPostRecordsTheToken(t *testing.T) {
	store := &fakeOptOutStore{}
	res, body := do(t, optOutApp(store), "POST", "/optout/"+goodToken, urlencoded, "")
	if res.StatusCode != 200 || !strings.Contains(body, "off my list") {
		t.Fatalf("want a confirmation, got %d %q", res.StatusCode, body)
	}
	if len(store.opted) != 1 || store.opted[0] != goodToken {
		t.Fatalf("token not recorded: %v", store.opted)
	}
}

func TestOptOutPostTwiceIsFine(t *testing.T) {
	store := &fakeOptOutStore{}
	app := optOutApp(store)
	for i := 0; i < 2; i++ {
		if res, _ := do(t, app, "POST", "/optout/"+goodToken, urlencoded, ""); res.StatusCode != 200 {
			t.Fatalf("post %d: %d", i, res.StatusCode)
		}
	}
}

func TestOptOutOneClickGetsABare200(t *testing.T) {
	store := &fakeOptOutStore{}
	res, body := do(t, optOutApp(store), "POST", "/optout/"+goodToken, urlencoded, "List-Unsubscribe=One-Click")
	if res.StatusCode != 200 || strings.Contains(body, "<html") {
		t.Fatalf("want a bare 200, got %d %q", res.StatusCode, body)
	}
	if len(store.opted) != 1 {
		t.Fatalf("one-click must opt out: %v", store.opted)
	}
}

func TestOptOutMalformedTokenGetsTheSameAnswerAndTouchesNothing(t *testing.T) {
	store := &fakeOptOutStore{}
	app := optOutApp(store)
	_, good := do(t, app, "POST", "/optout/"+goodToken, urlencoded, "")
	for _, tok := range []string{"short", strings.Repeat("a", 44), strings.Repeat("!", 43), "a%27%3B--"} {
		res, body := do(t, app, "POST", "/optout/"+tok, urlencoded, "")
		if res.StatusCode != 200 || body != good {
			t.Errorf("token %q: want the same page, got %d", tok, res.StatusCode)
		}
	}
	if len(store.opted) != 1 {
		t.Fatalf("only the good token may reach the store, got %v", store.opted)
	}
}

func TestOptOutStoreFailureIsA500WithoutTheToken(t *testing.T) {
	store := &fakeOptOutStore{err: errors.New("db down")}
	res, body := do(t, optOutApp(store), "POST", "/optout/"+goodToken, urlencoded, "")
	if res.StatusCode != 500 {
		t.Fatalf("want 500, got %d", res.StatusCode)
	}
	if strings.Contains(body, goodToken) || strings.Contains(body, "db down") {
		t.Fatalf("response leaks details: %q", body)
	}
}

func TestOptOutPageIsNotCachedOrIndexedAndSetsNoReferrer(t *testing.T) {
	res, _ := do(t, optOutApp(&fakeOptOutStore{}), "GET", "/optout/"+goodToken, "", "")
	if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" || res.Header.Get("X-Robots-Tag") != "noindex" {
		t.Fatalf("missing privacy headers: %v", res.Header)
	}
}

func TestOptOutIsRateLimited(t *testing.T) {
	app := optOutApp(&fakeOptOutStore{})
	var last int
	for i := 0; i < optOutLimit+1; i++ {
		res, _ := do(t, app, "GET", "/optout/"+goodToken, "", "")
		last = res.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("want 429 after %d requests, got %d", optOutLimit, last)
	}
}

// A city's mail gateway can open every link in an email from one IP. That must
// never stop a real person from pressing the button.
func TestOptOutPostStillWorksAfterManyGets(t *testing.T) {
	store := &fakeOptOutStore{}
	app := optOutApp(store)
	for i := 0; i < optOutLimit+1; i++ {
		do(t, app, "GET", "/optout/"+goodToken, "", "")
	}
	res, _ := do(t, app, "POST", "/optout/"+goodToken, urlencoded, "")
	if res.StatusCode != 200 || len(store.opted) != 1 {
		t.Fatalf("POST after a flood of GETs: want 200 and an opt-out, got %d %v", res.StatusCode, store.opted)
	}
}
