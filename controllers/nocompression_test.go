package controllers

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// A compressed body is decompressed with no size limit, so BodyLimit would not
// bound it. It is refused before any handler reads it.
func TestCompressedRequestsAreRefused(t *testing.T) {
	sent := 0
	app := fiber.New()
	app.Use(NoContentEncoding)
	cc := &ContactController{send: func(string) error { sent++; return nil }}
	cc.registerApiRoutes(app.Group("/api"))

	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	z.Write([]byte("name=A&email=a%40example.com&message=hello"))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	// The second is a repeated header: the first value is not the one read.
	for _, values := range [][]string{{"gzip"}, {"", "gzip"}} {
		req := httptest.NewRequest(http.MethodPost, "/api/contact", bytes.NewReader(packed.Bytes()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, v := range values {
			req.Header.Add("Content-Encoding", v)
		}
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusUnsupportedMediaType || sent != 0 {
			t.Errorf("%q: %d, %d messages sent", values, res.StatusCode, sent)
		}
	}
}
