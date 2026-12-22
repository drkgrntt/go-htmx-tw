package controllers

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"
	"time"

	"github.com/drkgrntt/htmx-test/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/mailgun/mailgun-go/v4"
)

// logSecretHeader carries LOG_SECRET on requests to /api/utils/log.
const logSecretHeader = "X-Log-Secret"

type UtilsController struct {
	// send emails a log message. It's a field so tests can replace Mailgun.
	send func(subject, body string) error
	// secret returns LOG_SECRET. A field so tests can set it.
	secret func() string
}

func NewUtilsController(views fiber.Router, api fiber.Router) *UtilsController {
	ac := &UtilsController{
		send:   sendLogEmail,
		secret: func() string { return utils.GetConfig().LogSecret },
	}
	ac.registerApiRoutes(api)

	return ac
}

func (c *UtilsController) registerApiRoutes(api fiber.Router) {
	contact := api.Group("/utils")
	contact.Post("/log", c.emailLog)
}

type EmailLogBody struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// authorized reports whether the request carries the right LOG_SECRET. With no
// secret configured nothing is authorized, so the endpoint is off by default.
func (c *UtilsController) authorized(ctx *fiber.Ctx) bool {
	secret := c.secret()
	if secret == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(ctx.Get(logSecretHeader)), []byte(secret)) == 1
}

func (c *UtilsController) emailLog(ctx *fiber.Ctx) error {
	if !c.authorized(ctx) {
		return ctx.SendStatus(http.StatusNotFound)
	}

	body := new(EmailLogBody)
	if err := ctx.BodyParser(body); err != nil {
		log.Println("utils log: failed to parse body:", err)
		return ctx.SendStatus(http.StatusBadRequest)
	}

	if err := c.send(body.Subject, body.Body); err != nil {
		log.Println("utils log: send failed:", err)
		return ctx.SendStatus(http.StatusInternalServerError)
	}

	return ctx.SendStatus(http.StatusNoContent)
}

func sendLogEmail(subject, body string) error {
	config := utils.GetConfig()

	mg := mailgun.NewMailgun(config.MgDomain, config.MgApiKey)
	message := mg.NewMessage("Email Logging <logs@derekgarnett.com>", subject, body, config.RecipientEmail)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()

	_, _, err := mg.Send(ctx, message)
	return err
}
