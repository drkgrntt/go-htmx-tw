package models

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/jmoiron/sqlx"
)

var ErrBadSite = errors.New("that doesn't look like a website address")

var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// reservedSuffixes are names that never point at a public website.
var reservedSuffixes = map[string]bool{
	"local": true, "localhost": true, "internal": true, "test": true, "invalid": true,
	"lan": true, "home": true, "corp": true, "intranet": true,
}

// ParseSiteHost turns what a visitor typed ("https://www.town.gov/clerk") into a
// bare lowercase host ("www.town.gov"). Only a public-looking domain name passes:
// no IP addresses, single names, reserved suffixes, logins, odd characters or
// spaces. The host later goes into an email to me and a command I run by hand,
// so anything unusual is refused here.
func ParseSiteHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", ErrBadSite
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ErrBadSite
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if len(host) > 253 {
		return "", ErrBadSite
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", ErrBadSite
	}
	for _, l := range labels {
		if !hostLabel.MatchString(l) {
			return "", ErrBadSite
		}
	}
	tld := labels[len(labels)-1]
	if reservedSuffixes[tld] || !validTLD(tld) {
		return "", ErrBadSite
	}
	return host, nil
}

// validTLD accepts two or more letters, or an internationalised "xn--" name.
// All-digit endings are IP addresses and are refused.
func validTLD(tld string) bool {
	if strings.HasPrefix(tld, "xn--") {
		return true
	}
	if len(tld) < 2 {
		return false
	}
	for _, r := range tld {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// SaveSampleRequest records a free-sample request and reports whether it was
// new. The same email asking about the same site again changes nothing.
func SaveSampleRequest(db *sqlx.DB, email, host string) (bool, error) {
	res, err := db.Exec(`INSERT INTO sample_requests (email, host) VALUES ($1, $2)
		ON CONFLICT (email, host) DO NOTHING`, NormalizeEmail(email), host)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
