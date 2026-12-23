package controllers

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/drkgrntt/htmx-test/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/mailgun/mailgun-go/v4"
)

const (
	contactThanks     = "Thank you for reaching out! I will get back to you soon."
	contactSendFailed = "Sorry, your message didn't send. Please email hey@derekgarnett.com instead."
	contactTooMany    = "That's a lot of messages. Please wait a few minutes and try again."

	contactLimit       = 5
	contactLimitWindow = 10 * time.Minute

	maxNameLength    = 100
	maxEmailLength   = 200
	maxPhoneLength   = 40
	maxMessageLength = 5000
)

type ContactController struct {
	// send delivers the email body. It's a field so tests can replace Mailgun.
	send func(body string) error
}

func NewContactController(views fiber.Router, api fiber.Router) *ContactController {
	cc := &ContactController{send: sendWithMailgun}
	cc.registerViewRoutes(views)
	cc.registerApiRoutes(api)

	return cc
}

func (c *ContactController) registerViewRoutes(views fiber.Router) {
	views.Get("/contact", func(ctx *fiber.Ctx) error {
		return ctx.Redirect("/#contact")
	})
}

func (c *ContactController) registerApiRoutes(api fiber.Router) {
	rateLimit := limiter.New(limiter.Config{
		Max:        contactLimit,
		Expiration: contactLimitWindow,
		KeyGenerator: func(ctx *fiber.Ctx) string {
			return clientIP(ctx.Context().RemoteIP(), ctx.Get("CF-Connecting-IP"), ctx.Get("X-Real-IP"), ctx.Get(fiber.HeaderXForwardedFor))
		},
		LimitReached: func(ctx *fiber.Ctx) error {
			return ctx.Status(http.StatusTooManyRequests).SendString(contactTooMany)
		},
	})

	api.Post("/contact", rateLimit, c.sendContactEmail)
}

// clientIP returns the visitor's address. Production traffic reaches the app
// through the Cloudflare tunnel (or nginx) on loopback, so the proxy headers are
// trusted only then; anyone connecting directly could set them to anything.
// CF-Connecting-IP comes first because Cloudflare overwrites what a visitor
// sends. X-Real-IP and X-Forwarded-For cover nginx and local runs.
func clientIP(remote net.IP, cfIP, realIP, forwardedFor string) string {
	if remote.IsLoopback() {
		if ip := net.ParseIP(strings.TrimSpace(cfIP)); ip != nil {
			return ip.String()
		}
		if ip := net.ParseIP(strings.TrimSpace(realIP)); ip != nil {
			return ip.String()
		}
		// The last entry is the one our proxy appended.
		hops := strings.Split(forwardedFor, ",")
		if ip := net.ParseIP(strings.TrimSpace(hops[len(hops)-1])); ip != nil {
			return ip.String()
		}
	}
	return remote.String()
}

type ContactInfo struct {
	Name    string `form:"name"`
	Email   string `form:"email"`
	Phone   string `form:"phone"`
	Message string `form:"message"`
	// Honeypot: hidden from people, so only bots fill it in.
	CompanyUrl string `form:"company_url"`
}

// problem returns what to tell the visitor, or "" if the message can be sent.
func (i *ContactInfo) problem() string {
	i.Name = strings.TrimSpace(i.Name)
	i.Email = strings.TrimSpace(i.Email)
	i.Phone = strings.TrimSpace(i.Phone)
	i.Message = strings.TrimSpace(i.Message)

	switch {
	case i.Name == "":
		return "Please add your name."
	case i.Message == "":
		return "Please add a message."
	case i.Email == "" && i.Phone == "":
		return "Please add an email or phone number so I can reply."
	case i.Email != "" && !strings.Contains(i.Email, "@"):
		return "That email address doesn't look right."
	case utf8.RuneCountInString(i.Name) > maxNameLength,
		utf8.RuneCountInString(i.Email) > maxEmailLength,
		utf8.RuneCountInString(i.Phone) > maxPhoneLength:
		return "Your name, email or phone number is too long."
	// Browsers count a line break as one character but send two.
	case utf8.RuneCountInString(strings.ReplaceAll(i.Message, "\r\n", "\n")) > maxMessageLength:
		return "Your message is too long. Please shorten it."
	}
	return ""
}

func (c *ContactController) sendContactEmail(ctx *fiber.Ctx) error {
	body := new(ContactInfo)
	if err := ctx.BodyParser(body); err != nil {
		log.Println("contact: failed to parse form:", err)
		return ctx.Status(http.StatusBadRequest).SendString(contactSendFailed)
	}

	if body.CompanyUrl != "" {
		// Logged in full in case a real person's browser filled the field.
		log.Printf("contact: dropped by honeypot: %q", *body)
		return ctx.SendString(contactThanks)
	}

	if problem := body.problem(); problem != "" {
		return ctx.Status(http.StatusUnprocessableEntity).SendString(problem)
	}

	emailBody := fmt.Sprintf(
		"New Message from %s\n%s\n%s\n\n%s",
		body.Name,
		body.Email,
		body.Phone,
		body.Message,
	)

	if err := c.send(emailBody); err != nil {
		// The log is the only copy of the message now, so keep all of it.
		log.Printf("contact: send failed: %v; lost message: %q", err, emailBody)
		return ctx.Status(http.StatusInternalServerError).SendString(contactSendFailed)
	}

	return ctx.SendString(contactThanks)
}

func sendWithMailgun(emailBody string) error {
	config := utils.GetConfig()

	mg := mailgun.NewMailgun(config.MgDomain, config.MgApiKey)
	message := mg.NewMessage("Contact Form <contact@derekgarnett.com>", "New Contact!", emailBody, config.RecipientEmail)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()

	resp, id, err := mg.Send(ctx, message)
	if err != nil {
		return err
	}

	log.Printf("contact: sent %s %s", id, resp)
	return nil
}
