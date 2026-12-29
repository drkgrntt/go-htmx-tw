package controllers

import (
	"html/template"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/drkgrntt/htmx-test/database"
	"github.com/drkgrntt/htmx-test/models"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

// The opt-out routes are public on purpose: the 43-character random token in
// the link is the credential. GET only shows a button, because mail scanners
// prefetch links and must not opt anyone out. POST does it. Every token,
// known or not, gets the same answer, so tokens can't be probed.

const (
	optOutLimit       = 200
	optOutLimitWindow = 10 * time.Minute
	optOutFailed      = "Something went wrong. Please reply to my email with STOP and I'll remove you by hand."
)

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

type optOutStore interface {
	OptOutByToken(token string) error
}

type dbOptOutStore struct{}

func (dbOptOutStore) OptOutByToken(token string) error {
	return models.OptOutByToken(database.GetDatabase(), token)
}

type OptOutController struct {
	store optOutStore
}

func NewOptOutController(views fiber.Router, api fiber.Router) *OptOutController {
	c := &OptOutController{store: dbOptOutStore{}}
	c.registerViewRoutes(views)
	return c
}

// newOptOutLimiter makes one bucket. GET and POST get separate ones: a mail
// gateway that opens every link from one IP must not be able to use up the
// budget a real person needs to press the button. The limit is high on purpose;
// it only guards the database against floods.
func newOptOutLimiter() fiber.Handler {
	return limiter.New(limiter.Config{
		Max:        optOutLimit,
		Expiration: optOutLimitWindow,
		KeyGenerator: func(ctx *fiber.Ctx) string {
			return clientIP(ctx.Context().RemoteIP(), ctx.Get("CF-Connecting-IP"), ctx.Get("X-Real-IP"), ctx.Get(fiber.HeaderXForwardedFor))
		},
		LimitReached: func(ctx *fiber.Ctx) error {
			return ctx.Status(http.StatusTooManyRequests).SendString(contactTooMany)
		},
	})
}

func (c *OptOutController) registerViewRoutes(views fiber.Router) {
	views.Get("/optout/:token", newOptOutLimiter(), c.showPage)
	views.Post("/optout/:token", newOptOutLimiter(), c.optOut)
}

func (c *OptOutController) showPage(ctx *fiber.Ctx) error {
	return renderOptOut(ctx, false)
}

func (c *OptOutController) optOut(ctx *fiber.Ctx) error {
	token := ctx.Params("token")
	if tokenPattern.MatchString(token) {
		if err := c.store.OptOutByToken(token); err != nil {
			log.Println("optout: could not record an opt-out:", err) // never log the token
			return ctx.Status(http.StatusInternalServerError).SendString(optOutFailed)
		}
	}
	// Mail clients that support one-click unsubscribe post this form field and want a bare 200.
	if ctx.FormValue("List-Unsubscribe") == "One-Click" {
		return ctx.SendStatus(http.StatusOK)
	}
	return renderOptOut(ctx, true)
}

var optOutPage = template.Must(template.New("optout").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{if .Done}}You're off my list{{else}}Stop emails from Derek Garnett{{end}} | Derek Garnett</title>
<style>
body{margin:0;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;font-size:1.125rem;line-height:1.6;color:#1a1a1a;background:#fff}
main{max-width:36rem;margin:0 auto;padding:2rem 1.25rem}
h1{font-size:1.75rem;line-height:1.25}
button{font:inherit;min-height:44px;padding:.5rem 1.25rem;color:#fff;background:#0b5d59;border:2px solid #0b5d59;border-radius:.25rem;cursor:pointer}
button:hover{background:#08403d}
button:focus-visible,a:focus-visible{outline:3px solid #1a1a1a;outline-offset:3px}
a{color:#0b5d59}
</style>
</head>
<body>
<main>
{{if .Done}}
<h1>You're off my list</h1>
<p>I won't email you again. If this was a mistake, write to <a href="mailto:hey@derekgarnett.com">hey@derekgarnett.com</a>.</p>
{{else}}
<h1>Stop emails from Derek Garnett</h1>
<p>Press the button and I won't email you again.</p>
<form method="post" action="">
<button type="submit">Stop emails</button>
</form>
{{end}}
</main>
</body>
</html>
`))

func renderOptOut(ctx *fiber.Ctx, done bool) error {
	ctx.Set("Content-Type", fiber.MIMETextHTMLCharsetUTF8)
	ctx.Set("Cache-Control", "no-store")
	ctx.Set("Referrer-Policy", "no-referrer")
	ctx.Set("X-Robots-Tag", "noindex")
	return optOutPage.Execute(ctx, struct{ Done bool }{done})
}
