package handlers

import (
	"github.com/a-h/templ"
	"github.com/drkgrntt/htmx-test/components/accessibility"
	"github.com/drkgrntt/htmx-test/components/apps"
	"github.com/drkgrntt/htmx-test/components/landing"
	"github.com/drkgrntt/htmx-test/components/tech"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
)

func LandingPage(c *fiber.Ctx) error {
	return adaptor.HTTPHandler(templ.Handler(landing.Page(c)))(c)
}

func TechPage(c *fiber.Ctx) error {
	return adaptor.HTTPHandler(templ.Handler(tech.Page(c)))(c)
}

func AccessibilityPage(c *fiber.Ctx) error {
	return adaptor.HTTPHandler(templ.Handler(accessibility.Page(c)))(c)
}

func AppsPage(c *fiber.Ctx) error {
	return adaptor.HTTPHandler(templ.Handler(apps.Page(c)))(c)
}
