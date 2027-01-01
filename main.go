package main

import (
	"embed"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/drkgrntt/htmx-test/controllers"
	"github.com/drkgrntt/htmx-test/database"
	"github.com/drkgrntt/htmx-test/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
	"github.com/gofiber/fiber/v2/middleware/recover"
	// "github.com/gofiber/template/html/v2"
)

//go:embed static
var staticFiles embed.FS

func main() {
	config, err := utils.LoadConfig(".")
	if err != nil {
		log.Fatal("? Could not load environment variables", err)
	}

	database.Connect()

	app := fiber.New(fiber.Config{
		// Views:             html.New("./views", ".html"),
		ViewsLayout:       "layout/main",
		PassLocalsToViews: true,
	})

	// A panic in one request must not take the whole site down.
	app.Use(recover.New())

	// First: a compressed body is decompressed with no size limit.
	app.Use(controllers.NoContentEncoding)

	app.Use("/static", filesystem.New(filesystem.Config{
		Root:       http.FS(staticFiles),
		PathPrefix: "static",
		MaxAge:     86400,
	}))

	app.Use(func(c *fiber.Ctx) error {
		c.Locals("Year", time.Now().Year())
		c.Locals("Environment", config.Environment)
		return c.Next()
	})

	controllers.InitializeControllers(app)

	log.Fatal(app.Listen(fmt.Sprintf(":%s", config.ServerPort)))
}
