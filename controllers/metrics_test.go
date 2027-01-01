package controllers

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

// The server monitor showed live CPU and memory to anyone.
func TestMetricsIsNotPublic(t *testing.T) {
	app := fiber.New()
	InitializeControllers(app)
	res, err := app.Test(httptest.NewRequest("GET", "/metrics", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != fiber.StatusNotFound {
		t.Fatalf("GET /metrics = %d, want 404", res.StatusCode)
	}
}
