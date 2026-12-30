package database

var schema = `
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS blogs (
	id UUID PRIMARY KEY NOT NULL DEFAULT uuid_generate_v4(),
	date TIMESTAMP,
	title VARCHAR(255),
	content TEXT,
	published_at TIMESTAMP,
	created_at TIMESTAMP NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Each row represents one inbound message from an outside sender to one of
-- our @<domain> aliases (e.g. hey@derekgarnett.com). Its id doubles as the
-- token embedded in the relay+<id>@<domain> reply-to address we hand back to
-- the personal inbox, so a reply from there can be traced back to who it
-- should actually go out to and from which alias.
CREATE TABLE IF NOT EXISTS email_relays (
	id UUID PRIMARY KEY NOT NULL DEFAULT uuid_generate_v4(),
	alias_address VARCHAR(255) NOT NULL,
	external_address VARCHAR(255) NOT NULL,
	external_name VARCHAR(255) NOT NULL DEFAULT '',
	subject VARCHAR(998) NOT NULL DEFAULT '',
	message_id VARCHAR(998) NOT NULL DEFAULT '',
	created_at TIMESTAMP NOT NULL DEFAULT NOW(),
	last_used_at TIMESTAMP NOT NULL DEFAULT NOW()
);
`

// OutreachSchema is the cold-outreach table, kept separate so tests can create it alone.
var OutreachSchema = `
-- Cold-outreach contacts for the accessibility pilot (see outreach/ and
-- controllers/optout.go). token is the secret in each email's opt-out link;
-- status moves new -> sent -> opted_out, and opted_out is final. email and
-- token are UNIQUE, which also gives the lookups their indexes.
CREATE TABLE IF NOT EXISTS outreach_contacts (
	id UUID PRIMARY KEY NOT NULL DEFAULT uuid_generate_v4(),
	email VARCHAR(255) NOT NULL UNIQUE,
	entity VARCHAR(255) NOT NULL DEFAULT '',
	site_url VARCHAR(500) NOT NULL DEFAULT '',
	subject VARCHAR(998) NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	token VARCHAR(64) NOT NULL UNIQUE,
	status VARCHAR(20) NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'sent', 'opted_out')),
	sent_at TIMESTAMPTZ,
	opted_out_at TIMESTAMPTZ,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`

func Migrate() {
	db.MustExec(schema)
	db.MustExec(OutreachSchema)
	db.MustExec(SampleRequestSchema)
}

// SampleRequestSchema is the free-sample request table, kept separate so tests can create it alone.
var SampleRequestSchema = `
-- Free-sample requests from the form on /accessibility (see controllers/sample.go).
-- One row per email and site; UNIQUE (email, host) stops repeat submissions and
-- backs the lookup. status is for me to move by hand: new -> sent or closed.
CREATE TABLE IF NOT EXISTS sample_requests (
	id UUID PRIMARY KEY NOT NULL DEFAULT uuid_generate_v4(),
	email VARCHAR(255) NOT NULL,
	host VARCHAR(253) NOT NULL,
	status VARCHAR(20) NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'sent', 'closed')),
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	UNIQUE (email, host)
);
`
