package controllers

import (
	"github.com/drkgrntt/htmx-test/handlers"
	"github.com/gofiber/fiber/v2"
)

type LandingController struct {
}

func NewLandingController(views fiber.Router, api fiber.Router) *LandingController {
	lc := &LandingController{}
	lc.registerViewRoutes(views)
	lc.registerApiRoutes(api)

	return lc
}

func (c *LandingController) registerViewRoutes(views fiber.Router) {
	views.Get("/", handlers.LandingPage)
	views.Get("/tech", handlers.TechPage)
	// Public on purpose and linked from nowhere: outreach recipients get the URL.
	views.Get("/accessibility", handlers.AccessibilityPage)
	// Public, linked from /tech.
	views.Get("/apps", handlers.AppsPage)
	// The music page is gone; old links land on the home page.
	views.Get("/music", func(c *fiber.Ctx) error { return c.Redirect("/", fiber.StatusMovedPermanently) })
}

func (c *LandingController) registerApiRoutes(api fiber.Router) {
}
