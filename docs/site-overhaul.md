# Site overhaul

Written 2026-12-21 from the code and the live site. Nothing here is built yet.

**Rules:** no commits or pushes during the work day. Deploy only on an explicit go-ahead.
Delete this file when the work is done. Don't push it before phase 1 is live: it describes
a way to crash the site.

## Goal
- `/` wins local small businesses (fixed-price projects).
- `/tech` serves recruiters. **The URL must keep working**: it is on the resume and every
  application already sent.

## Phase 1: fix what's broken (built 2026-12-21, uncommitted, not deployed)
- [x] `controllers/contact.go`: replace both `log.Fatal` calls. Log the error, return a
      friendly message, keep the server up. Log enough to recover a message that failed to send.
- [x] Require a name, a message and at least one of email or phone. Limit field lengths.
- [x] Spam protection (**checked 2026-12-21: nginx does NOT send X-Real-IP or X-Forwarded-For for derekgarnett.com. Add them before deploying, or every visitor shares one 5-per-10-minutes limit.**): honeypot field and a per-IP rate limit (check the real client IP
      behind the proxy first).
- [x] `GET /contact` returns 500. Remove the route or point it at the form.
- [x] Check `controllers/blog.go` and `controllers/utils.go` for other fatal calls on request paths.
- [x] Tests for the form's failure cases (the repo has none yet).

## Phase 2: remove music and blog (built 2026-12-21, uncommitted, not deployed)
- [x] Remove music page, route and nav button (it also has a `VIDEO_ID` placeholder embed).
      Redirect `/music` to `/`.
- [x] Remove blog controller, components, handlers, model, admin checks and the EasyMDE and
      marked scripts.
- [x] Leave the `blogs` table in the database. Dropping data is a separate decision.
- [x] **Keep** the email reply relay (`controllers/mail.go`, `email_relays`).
- [x] Update `CLAUDE.md`.

## Phase 3: design. Home page built from mockup A (2026-12-21); `/tech` rebuilt in the same look on branch `tech-page` (2026-12-21, not deployed)
What's wrong now:
- The first screen is an empty gradient with a name or slogan. Nothing else shows until you scroll.
- Default font, default colors, coral buttons against cyan. It reads as a template.
- Every section is the same stack of boxes. No pictures of the work, no photo.

Steps:
- [x] Make 3 clearly different mockups (in `docs/mockups/`, open the `.html` files; desktop checked, phone width has no overflow) of `/` (desktop and phone). Derek picks one.
- [ ] Set a small system: one typeface pair, one accent color, spacing scale.
- [ ] Screenshot each project for its card. Add a photo of Derek.
- [ ] Compile Tailwind at build time instead of the CDN script.
- [ ] Check contrast, keyboard use and phone widths. (Home page: phone width checked, no overflow. Contrast and keyboard not checked.)

## Phase 4: content. Home page text is first-draft copy for Derek to edit; the rest is open
`/` (business owners, plain words)
- [ ] One sentence: who it's for and what problem gets solved.
- [ ] Three or so services in their terms (a website that brings calls, online sales,
      getting rid of manual paperwork), replacing the 15 tags.
- [ ] Two or three examples, led by Haier Homes and Midwest Daisy.
- [ ] How working together goes: talk, fixed price, build, monthly care.
- [ ] Contact form.

`/tech` (recruiters)
- [ ] Title first: Senior full-stack engineer, plus the main stack.
- [ ] Short experience summary, resume PDF, GitHub and LinkedIn links.
- [ ] Source: `~/Downloads/Derek Garnett - Resume.pdf` (2026-12-18), plus `~/projects/hq/work/`.
- [ ] Projects with the stack used.
- [ ] Testimonials with role and company, if the people agree.

Both
- [ ] Drop Resonance (probably dead).
- [ ] Rewrite the Contour blurb: it says "no mood scores", its site now says "rate your day".
- [ ] Page titles, descriptions, link preview image, favicon.

## Decisions needed
| Question | Default |
|---|---|
| Show "Garnett Tech Solutions LLC" or the studio business with Jake? | Keep the current name |
| Show prices? | No |
| Publish a resume PDF? | Yes, without phone or address |
| Photo? | Yes |
| Anything public that hints at job searching? | No |

## Done when
- `/tech` loads and the form delivers a real test message.
- A bad or failing form post leaves the site running.
- Both pages look right on a phone and a desktop.
