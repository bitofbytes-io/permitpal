package testdb

import (
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestWithQueryParamReplacesValueAndKeepsTheRest(t *testing.T) {
	const conn = "postgres://u:p%40ss@db.example:5433/app?sslmode=disable&application_name=ci_runner&connect_timeout=7"
	got, err := WithQueryParam(conn, "application_name", "child_probe")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("rewritten URL does not parse as a URL: %v", err)
	}
	if vals := u.Query()["application_name"]; len(vals) != 1 {
		t.Fatalf("application_name values = %q, want exactly one", vals)
	}
	cfg, err := pgconn.ParseConfig(got)
	if err != nil {
		t.Fatalf("rewritten URL does not parse: %v", err)
	}
	if cfg.RuntimeParams["application_name"] != "child_probe" {
		t.Fatalf("application_name = %q, want child_probe", cfg.RuntimeParams["application_name"])
	}
	if cfg.Host != "db.example" || cfg.Port != 5433 || cfg.User != "u" || cfg.Password != "p@ss" ||
		cfg.Database != "app" || cfg.ConnectTimeout.Seconds() != 7 {
		t.Fatalf("rewrite changed other settings: %+v", cfg)
	}
}

func TestWithQueryParamRejectsNonURL(t *testing.T) {
	if _, err := WithQueryParam("host=db user=u dbname=app", "search_path", "s"); err == nil {
		t.Fatal("WithQueryParam accepted a keyword/value DSN, want an error")
	}
}
