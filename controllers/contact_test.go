package controllers

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// contactApp wires the real routes to a fake sender and records what it got.
func contactApp(sendErr error) (*fiber.App, *[]string) {
	sent := &[]string{}
	app := fiber.New()
	cc := &ContactController{send: func(body string) error {
		*sent = append(*sent, body)
		return sendErr
	}}
	cc.registerViewRoutes(app.Group("/"))
	cc.registerApiRoutes(app.Group("/api"))
	return app, sent
}

func post(t *testing.T, app *fiber.App, contentType, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(text)
}

func form(overrides map[string]string) string {
	values := url.Values{"name": {"Jane"}, "email": {"jane@example.com"}, "message": {"Hello"}}
	for k, v := range overrides {
		values.Set(k, v)
	}
	return values.Encode()
}

const urlencoded = "application/x-www-form-urlencoded"

func TestContactSends(t *testing.T) {
	cases := map[string]map[string]string{
		"email only":                      nil,
		"phone only":                      {"email": "", "phone": "555-0100"},
		"message at the limit with CRLFs": {"message": strings.Repeat("a\r\n", maxMessageLength/2-1) + "aa"},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			app, sent := contactApp(nil)
			status, text := post(t, app, urlencoded, form(overrides))
			if status != http.StatusOK || text != contactThanks || len(*sent) != 1 {
				t.Fatalf("status %d, %q, sent %d", status, text, len(*sent))
			}
		})
	}
}

func TestContactRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"no name":         {"name": "   "},
		"no message":      {"message": ""},
		"no way to reply": {"email": ""},
		"bad email":       {"email": "jane"},
		"long name":       {"name": strings.Repeat("a", maxNameLength+1)},
		"long email":      {"email": strings.Repeat("a", maxEmailLength) + "@x.com"},
		"long phone":      {"phone": strings.Repeat("1", maxPhoneLength+1)},
		"long message":    {"message": strings.Repeat("a", maxMessageLength+1)},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			app, sent := contactApp(nil)
			status, _ := post(t, app, urlencoded, form(overrides))
			if status != http.StatusUnprocessableEntity || len(*sent) != 0 {
				t.Fatalf("status %d, sent %d", status, len(*sent))
			}
		})
	}
}

func TestContactUnreadableBody(t *testing.T) {
	app, sent := contactApp(nil)
	status, _ := post(t, app, "application/json", "{not json")
	if status != http.StatusBadRequest || len(*sent) != 0 {
		t.Fatalf("status %d, sent %d", status, len(*sent))
	}
}

func TestContactSendFailureKeepsServing(t *testing.T) {
	app, sent := contactApp(errors.New("mailgun down"))
	for range 2 {
		status, text := post(t, app, urlencoded, form(nil))
		if status != http.StatusInternalServerError || text != contactSendFailed {
			t.Fatalf("status %d, %q", status, text)
		}
	}
	if len(*sent) != 2 {
		t.Fatalf("sent %d", len(*sent))
	}
}

func TestContactHoneypot(t *testing.T) {
	app, sent := contactApp(nil)
	status, text := post(t, app, urlencoded, form(map[string]string{"company_url": "http://spam.example"}))
	if status != http.StatusOK || text != contactThanks || len(*sent) != 0 {
		t.Fatalf("status %d, %q, sent %d", status, text, len(*sent))
	}
}

func TestContactRateLimit(t *testing.T) {
	app, sent := contactApp(nil)
	for range contactLimit {
		if status, _ := post(t, app, urlencoded, form(nil)); status != http.StatusOK {
			t.Fatalf("status %d", status)
		}
	}
	status, text := post(t, app, urlencoded, form(nil))
	if status != http.StatusTooManyRequests || text != contactTooMany || len(*sent) != contactLimit {
		t.Fatalf("status %d, %q, sent %d", status, text, len(*sent))
	}
}

func TestContactViewRedirects(t *testing.T) {
	app, _ := contactApp(nil)
	res, err := app.Test(httptest.NewRequest(http.MethodGet, "/contact", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/#contact" {
		t.Fatalf("status %d, location %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestClientIP(t *testing.T) {
	loopback, public := net.ParseIP("127.0.0.1"), net.ParseIP("203.0.113.9")
	cases := []struct {
		name                    string
		remote                  net.IP
		cfIP, realIP, forwarded string
		want                    string
	}{
		{"proxy sets real ip", loopback, "", "198.51.100.1", "", "198.51.100.1"},
		{"proxy appends forwarded", loopback, "", "", "1.1.1.1, 198.51.100.2", "198.51.100.2"},
		{"direct visitor cannot spoof", public, "192.0.2.5", "198.51.100.1", "198.51.100.2", "203.0.113.9"},
		{"junk headers", loopback, "nope", "nope", "also nope", "127.0.0.1"},
		{"tunnel header is used", loopback, "203.0.113.7", "", "", "203.0.113.7"},
		{"tunnel header beats a spoofed real ip and forwarded", loopback, "203.0.113.7", "198.51.100.1", "9.9.9.9, 198.51.100.2", "203.0.113.7"},
		{"garbage tunnel header falls back to real ip", loopback, "nope", "198.51.100.1", "", "198.51.100.1"},
	}
	for _, tc := range cases {
		if got := clientIP(tc.remote, tc.cfIP, tc.realIP, tc.forwarded); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
