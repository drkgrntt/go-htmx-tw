package models

import (
	"strings"
	"testing"

	"github.com/drkgrntt/htmx-test/database"
	"github.com/jmoiron/sqlx"
)

func TestParseSiteHostAccepts(t *testing.T) {
	cases := map[string]string{
		"cityofx.gov":                         "cityofx.gov",
		"  CityOfX.GOV  ":                     "cityofx.gov",
		"www.cityofx.gov":                     "www.cityofx.gov",
		"https://www.cityofx.gov/clerk?a=b#c": "www.cityofx.gov",
		"http://cityofx.gov:8080/":            "cityofx.gov",
		"cityofx.gov.":                        "cityofx.gov",
		"cityofx.gov/agendas":                 "cityofx.gov",
		"city-of-x.mo.us":                     "city-of-x.mo.us",
		"xn--bcher-kva.example.org":           "xn--bcher-kva.example.org",
	}
	for in, want := range cases {
		got, err := ParseSiteHost(in)
		if err != nil || got != want {
			t.Errorf("ParseSiteHost(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestParseSiteHostRejects(t *testing.T) {
	long := strings.Repeat("a", 64) + ".gov"
	cases := []string{
		"", "   ", "localhost", "city", "127.0.0.1", "10.0.0.5", "[::1]", "169.254.169.254",
		"city.local", "box.internal", "x.localhost", "city.test", "city..gov", "-bad.gov", "bad-.gov",
		"under_score.gov", "a b.gov", "ftp://city.gov", "javascript:alert(1)",
		"https://user:pw@city.gov", "city.gov\nBcc: x@y.z", long, strings.Repeat("a.", 130) + "gov",
		"city.g", "city.123",
	}
	for _, in := range cases {
		if got, err := ParseSiteHost(in); err == nil {
			t.Errorf("ParseSiteHost(%q) = %q, want an error", in, got)
		}
	}
}

func sampleDB(t *testing.T) *sqlx.DB {
	db := testDB(t)
	db.MustExec(database.SampleRequestSchema)
	db.MustExec("DELETE FROM sample_requests")
	return db
}

func TestSaveSampleRequestDedupesByEmailAndHost(t *testing.T) {
	db := sampleDB(t)
	created, err := SaveSampleRequest(db, "Clerk@CityOfX.gov", "cityofx.gov")
	if err != nil || !created {
		t.Fatalf("first save: %v %v", created, err)
	}
	created, err = SaveSampleRequest(db, " clerk@cityofx.gov ", "cityofx.gov")
	if err != nil || created {
		t.Fatalf("same email and host again must not create: %v %v", created, err)
	}
	created, err = SaveSampleRequest(db, "clerk@cityofx.gov", "other.gov")
	if err != nil || !created {
		t.Fatalf("a different host is a new request: %v %v", created, err)
	}
	var n int
	db.Get(&n, "SELECT count(*) FROM sample_requests")
	if n != 2 {
		t.Fatalf("want 2 rows, got %d", n)
	}
	var status, email string
	db.QueryRow("SELECT status, email FROM sample_requests ORDER BY created_at LIMIT 1").Scan(&status, &email)
	if status != "new" || email != "clerk@cityofx.gov" {
		t.Fatalf("want status new and a normalized email, got %q %q", status, email)
	}
}
