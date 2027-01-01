package controllers

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func pageApp() *fiber.App {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("Year", 2026)
		return c.Next()
	})
	NewLandingController(app.Group("/"), app.Group("/api"))
	return app
}

func get(t *testing.T, path string) (int, string) {
	t.Helper()
	res, err := pageApp().Test(httptest.NewRequest("GET", path, nil))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestTechPageShowsTheEngineeringWork(t *testing.T) {
	status, body := get(t, "/tech")
	if status != 200 {
		t.Fatalf("status = %d, want 200", status)
	}
	for _, want := range []string{
		"<title>Derek Garnett | Senior Software Engineer",
		"Deck Commerce",
		"Duffy Dashboard",
		"Serviam Care Network",
		`id="contactForm"`,
		`href="/"`,
		`href="/apps"`,
		`href="https://github.com/drkgrntt/desk"`,
		`href="https://github.com/drkgrntt/claude-config"`,
		"Tests that can fail",
		"one library all four use",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/tech is missing %q", want)
		}
	}
}

func TestTechPageLeavesOutWhatShouldNotBePublic(t *testing.T) {
	_, body := get(t, "/tech")
	for _, banned := range []string{
		"(816)", "816-", "gmail.com", "Grain Valley", // resume contact details
		"Resonance",             // dropped project
		"cdn.tailwindcss.com",   // the old styling
		"looking for work",      // nothing that hints at a job search
		"open to opportunities", // same
	} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(banned)) {
			t.Errorf("/tech contains %q", banned)
		}
	}
}

func TestHomePageStillRendersAndLinksToTech(t *testing.T) {
	status, body := get(t, "/")
	if status != 200 {
		t.Fatalf("status = %d, want 200", status)
	}
	for _, want := range []string{"Find where customers slip away", `href="/tech"`, `id="contactForm"`} {
		if !strings.Contains(body, want) {
			t.Errorf("home page is missing %q", want)
		}
	}
}

func TestAccessibilityPageDescribesTheOfferWithoutAPrice(t *testing.T) {
	status, body := get(t, "/accessibility")
	if status != 200 {
		t.Fatalf("status = %d, want 200", status)
	}
	for _, want := range []string{
		`<html lang="en">`,
		"<title>Website accessibility checks for local governments",
		"WCAG 2.1 AA",
		"April 26, 2028",
		"Free sample",
		"quoted up front",
		`<meta name="robots" content="noindex"`,
		`hx-post="/api/contact"`,
		`hx-post="/api/accessibility/sample"`,
		`for="sample-site"`,
		`for="sample-email"`,
		"follow up once",
		`for="a11y-email"`,
		`name="company_url"`,
		"help making the fixes",
		"<main",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/accessibility is missing %q", want)
		}
	}
	if n := strings.Count(body, "<h1"); n != 1 {
		t.Errorf("h1 count = %d, want 1", n)
	}
	// The first message and this page stay price-free; the number is for the reply.
	for _, banned := range []string{"$1,000", "1000", "compliant.", "guarantee"} {
		if strings.Contains(body, banned) {
			t.Errorf("/accessibility must not contain %q", banned)
		}
	}
	// The page takes contact through the form, and the opt-out lives in the emails.
	for _, banned := range []string{"mailto:", "tel:", "STOP"} {
		if strings.Contains(body, banned) {
			t.Errorf("/accessibility must not contain %q", banned)
		}
	}
	// The page sells; the limits of the work live in the engagement letter, not here.
	for _, banned := range []string{"lawyer", "certify", "Good to know"} {
		if strings.Contains(body, banned) {
			t.Errorf("/accessibility must not contain %q", banned)
		}
	}
	// A zoom-blocking viewport is the exact fault this page warns about.
	if strings.Contains(body, "maximum-scale") || strings.Contains(body, "user-scalable") {
		t.Error("viewport must not block zoom")
	}
}

func TestAccessibilityPageIsNotLinkedFromThePublicPages(t *testing.T) {
	for _, path := range []string{"/", "/tech"} {
		_, body := get(t, path)
		if strings.Contains(body, "/accessibility") {
			t.Errorf("%s links to /accessibility; the page must stay unlinked", path)
		}
	}
}

// The first "tight" section follows the hero directly, so it needs its own top
// padding or its heading touches the hero's edge.
func TestFirstSectionAfterTheHeroHasTopPadding(t *testing.T) {
	for _, path := range []string{"/", "/tech"} {
		_, body := get(t, path)
		if !strings.Contains(body, ".hero+section.tight{padding-top:64px}") {
			t.Errorf("%s: no top padding rule for the section right after the hero", path)
		}
	}
}

func TestAppsPageDescribesEachAppWithADemoRequestLink(t *testing.T) {
	status, body := get(t, "/apps")
	if status != 200 {
		t.Fatalf("status = %d, want 200", status)
	}
	for _, want := range []string{
		`<html lang="en">`,
		"<title>Apps I built | Derek Garnett</title>",
		`href="https://ledger.derekgarnett.com/request-access"`,
		`href="https://pipeline.derekgarnett.com/request-access"`,
		`href="https://desk.derekgarnett.com/request-access"`,
		`href="https://jobs.derekgarnett.com/request-access"`,
		`src="/static/img/app-ledger.jpg"`,
		`src="/static/img/app-pipeline.jpg"`,
		`src="/static/img/app-desk.jpg"`,
		`src="/static/img/app-tracker.jpg"`,
		"made-up data",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/apps is missing %q", want)
		}
	}
	if n := strings.Count(body, "<h1"); n != 1 {
		t.Errorf("h1 count = %d, want 1", n)
	}
}
