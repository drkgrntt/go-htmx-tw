package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func logApp(secret string) (*fiber.App, *[]string) {
	sent := &[]string{}
	app := fiber.New()
	uc := &UtilsController{
		send:   func(subject, body string) error { *sent = append(*sent, subject+"|"+body); return nil },
		secret: func() string { return secret },
	}
	uc.registerApiRoutes(app.Group("/api"))
	return app, sent
}

func postLog(t *testing.T, app *fiber.App, header string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/utils/log", strings.NewReader(`{"subject":"s","body":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	if header != "" {
		req.Header.Set(logSecretHeader, header)
	}
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

func TestLogNeedsTheSecret(t *testing.T) {
	cases := map[string]struct {
		secret, header string
		status         int
		sent           int
	}{
		"right secret":        {"s3cret", "s3cret", http.StatusNoContent, 1},
		"wrong secret":        {"s3cret", "nope", http.StatusNotFound, 0},
		"no header":           {"s3cret", "", http.StatusNotFound, 0},
		"no secret set":       {"", "", http.StatusNotFound, 0},
		"no secret set, junk": {"", "anything", http.StatusNotFound, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			app, sent := logApp(tc.secret)
			if status := postLog(t, app, tc.header); status != tc.status || len(*sent) != tc.sent {
				t.Fatalf("status %d (want %d), sent %d (want %d)", status, tc.status, len(*sent), tc.sent)
			}
		})
	}
}
