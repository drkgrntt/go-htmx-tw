package controllers

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/drkgrntt/htmx-test/database"
	"github.com/drkgrntt/htmx-test/models"
	"github.com/drkgrntt/htmx-test/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/mailgun/mailgun-go/v4"
)

// The free-sample request form on /accessibility. Public on purpose: it only
// records who asked about which site and emails me. It never fetches the site;
// I run the check by hand (see business/a11y-checker-design.md, phase 0).

const (
	sampleThanks  = "Thank you. I'll look over %s by hand and email a short sample to %s within a few business days. I may follow up once. Reply STOP to anything I send and I won't write again."
	sampleFailed  = "Sorry, that didn't go through. Please email hey@derekgarnett.com with your site address and I'll send the sample."
	sampleBadMail = "That email address doesn't look right."
	sampleBadSite = "Please enter your website address, like www.yourcity.gov."

	sampleBusy = "I've had a lot of requests today. Please email hey@derekgarnett.com with your site address and I'll send the sample."

	// Lower than the contact form: one real request is enough per visitor.
	sampleLimit = 3
	// A ceiling on everyone together, so rotating addresses can't flood my inbox
	// or the shared Mailgun quota. In memory: a restart resets it, which is fine.
	sampleDailyCap = 50
)

// dailyCap lets at most max requests through per calendar day (UTC).
type dailyCap struct {
	mu    sync.Mutex
	max   int
	now   func() time.Time
	day   string
	count int
}

func newDailyCap(max int, now func() time.Time) *dailyCap {
	return &dailyCap{max: max, now: now}
}

func (c *dailyCap) allow() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	day := c.now().UTC().Format("2006-01-02")
	if day != c.day {
		c.day, c.count = day, 0
	}
	if c.count >= c.max {
		return false
	}
	c.count++
	return true
}

// ipBucket is the rate-limit key. An IPv6 visitor usually controls a whole /64,
// so every address in it counts as one visitor; IPv4 stays per address.
func ipBucket(ip string) string {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return ip
	}
	if v4 := parsed.To4(); v4 != nil {
		return v4.String()
	}
	return parsed.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

type sampleStore interface {
	Save(email, host string) (bool, error)
}

type dbSampleStore struct{}

func (dbSampleStore) Save(email, host string) (bool, error) {
	return models.SaveSampleRequest(database.GetDatabase(), email, host)
}

type SampleController struct {
	store sampleStore
	cap   *dailyCap
	// run starts the notice off the request; tests run it inline.
	run func(func())
	// notify emails me about a new request. A field so tests can replace Mailgun.
	notify func(email, host string) error
}

func NewSampleController(views fiber.Router, api fiber.Router) *SampleController {
	c := &SampleController{store: dbSampleStore{}, notify: notifyWithMailgun, cap: newDailyCap(sampleDailyCap, time.Now)}
	c.registerApiRoutes(api)
	return c
}

func (c *SampleController) registerApiRoutes(api fiber.Router) {
	rateLimit := limiter.New(limiter.Config{
		Max:        sampleLimit,
		Expiration: contactLimitWindow,
		KeyGenerator: func(ctx *fiber.Ctx) string {
			return ipBucket(clientIP(ctx.Context().RemoteIP(), ctx.Get("CF-Connecting-IP"), ctx.Get("X-Real-IP"), ctx.Get(fiber.HeaderXForwardedFor)))
		},
		LimitReached: func(ctx *fiber.Ctx) error {
			return ctx.Status(http.StatusTooManyRequests).SendString(contactTooMany)
		},
	})
	api.Post("/accessibility/sample", rateLimit, c.request)
}

type sampleInput struct {
	Email string `form:"email"`
	Site  string `form:"site"`
	// Honeypot: hidden from people, so only bots fill it in.
	CompanyUrl string `form:"company_url"`
}

var emailLocal = regexp.MustCompile(`^[a-z0-9][a-z0-9._+-]{0,63}$`)

// validEmail accepts a plain ASCII address only. The address is stored and later
// pasted into commands by hand, so shell characters, quotes, a leading dash,
// invisible Unicode and "a..b" are refused. A few legal but rare addresses
// (an apostrophe, for one) are turned away on purpose.
func validEmail(e string) bool {
	if utf8.RuneCountInString(e) > maxEmailLength {
		return false
	}
	local, domain, ok := strings.Cut(e, "@")
	if !ok || !emailLocal.MatchString(local) || strings.Contains(local, "..") {
		return false
	}
	// The domain must pass the same rules as a site address and come back unchanged.
	host, err := models.ParseSiteHost(domain)
	return err == nil && host == domain
}

func (c *SampleController) request(ctx *fiber.Ctx) error {
	body := new(sampleInput)
	if err := ctx.BodyParser(body); err != nil {
		return ctx.Status(http.StatusBadRequest).SendString(sampleFailed)
	}
	if body.CompanyUrl != "" {
		return ctx.SendString("Thank you.")
	}

	email := models.NormalizeEmail(body.Email)
	if !validEmail(email) {
		return ctx.Status(http.StatusUnprocessableEntity).SendString(sampleBadMail)
	}
	host, err := models.ParseSiteHost(body.Site)
	if err != nil {
		return ctx.Status(http.StatusUnprocessableEntity).SendString(sampleBadSite)
	}

	if c.cap != nil && !c.cap.allow() {
		log.Println("sample: daily cap reached")
		return ctx.Status(http.StatusTooManyRequests).SendString(sampleBusy)
	}

	created, err := c.store.Save(email, host)
	if err != nil {
		log.Println("sample: could not save a request for", host+":", err) // not the email
		return ctx.Status(http.StatusInternalServerError).SendString(sampleFailed)
	}
	if created {
		// Off the request, so a new row and a repeat answer equally fast and a slow
		// Mailgun never holds a visitor. The row is saved, so a failed notice loses
		// nothing: it still shows as status new.
		run := c.run
		if run == nil {
			run = func(f func()) { go f() }
		}
		run(func() {
			defer func() {
				if r := recover(); r != nil {
					log.Println("sample: the notice for", host, "panicked:", r)
				}
			}()
			if err := c.notify(email, host); err != nil {
				log.Println("sample: saved a request for", host, "but the notice to me failed:", err)
			}
		})
	}
	return ctx.SendString(fmt.Sprintf(sampleThanks, host, email))
}

// notifyWithMailgun tells me a request arrived. The subject is fixed and the
// visitor's text goes only in the body, so nothing they type can reach a header.
func notifyWithMailgun(email, host string) error {
	config := utils.GetConfig()
	mg := mailgun.NewMailgun(config.MgDomain, config.MgApiKey)
	text := fmt.Sprintf("Free sample requested.\nSite: %s\nEmail: %s\n\nNew rows: SELECT * FROM sample_requests WHERE status = 'new';", host, email)
	message := mg.NewMessage("Sample Requests <contact@derekgarnett.com>", "New free sample request", text, config.RecipientEmail)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, err := mg.Send(ctx, message)
	return err
}
