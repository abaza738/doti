// Package config loads and validates settings from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type Config struct {
	Env           string // development, test, production
	Port          string
	DatabaseURL   string
	FrontendURL   string // e.g. https://doti.example.com
	APIURL        string // e.g. https://api.example.com
	CookieDomain  string // e.g. .example.com; empty in development
	SessionSecret []byte
	AllowedEmails map[string]bool
	AdminEmail    string // who sees /admin; empty means nobody

	GoogleClientID, GoogleClientSecret string
	GitHubClientID, GitHubClientSecret string

	SMTPHost, SMTPUser, SMTPPassword, SMTPFrom string
	SMTPPort                                   int
}

func (c *Config) Dev() bool  { return c.Env == "development" }
func (c *Config) Test() bool { return c.Env == "test" }

// Load reads the environment. It returns every problem at once so a bad
// deploy fails with one clear message.
func Load() (*Config, error) {
	var errs []string
	get := func(k string, required bool) string {
		v := strings.TrimSpace(os.Getenv(k))
		if v == "" && required {
			errs = append(errs, k+" is required")
		}
		return v
	}
	c := &Config{
		Env:          get("APP_ENV", false),
		Port:         get("PORT", false),
		DatabaseURL:  get("DATABASE_URL", true),
		FrontendURL:  strings.TrimRight(get("FRONTEND_URL", true), "/"),
		APIURL:       strings.TrimRight(get("API_URL", true), "/"),
		CookieDomain: get("COOKIE_DOMAIN", false),

		GoogleClientID:     get("GOOGLE_CLIENT_ID", false),
		GoogleClientSecret: get("GOOGLE_CLIENT_SECRET", false),
		GitHubClientID:     get("GITHUB_CLIENT_ID", false),
		GitHubClientSecret: get("GITHUB_CLIENT_SECRET", false),

		SMTPHost:     get("SMTP_HOST", false),
		SMTPUser:     get("SMTP_USER", false),
		SMTPPassword: get("SMTP_PASSWORD", false),
		SMTPFrom:     get("SMTP_FROM", false),
	}
	if c.Env == "" {
		c.Env = "development"
	}
	if c.Env != "development" && c.Env != "test" && c.Env != "production" {
		errs = append(errs, "APP_ENV must be development, test or production")
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	for _, k := range []string{"FRONTEND_URL", "API_URL"} {
		if v := os.Getenv(k); v != "" {
			if u, err := url.Parse(v); err != nil || u.Scheme == "" || u.Host == "" {
				errs = append(errs, k+" must be an absolute URL like https://doti.example.com")
			}
		}
	}
	secret := get("SESSION_SECRET", true)
	if secret != "" && len(secret) < 32 {
		errs = append(errs, "SESSION_SECRET must be at least 32 characters")
	}
	c.SessionSecret = []byte(secret)

	c.AllowedEmails = map[string]bool{}
	for _, e := range strings.Split(get("ALLOWED_EMAILS", true), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			c.AllowedEmails[e] = true
		}
	}
	c.AdminEmail = get("ADMIN_EMAIL", false)
	if c.AdminEmail != "" && !regexp.MustCompile(`^[!-~]+@[!-~]+$`).MatchString(c.AdminEmail) || strings.ContainsAny(c.AdminEmail, "*,;") {
		errs = append(errs, "ADMIN_EMAIL must be one email address, or empty")
	}
	if (c.GoogleClientID == "") != (c.GoogleClientSecret == "") {
		errs = append(errs, "set both GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET, or neither")
	}
	if (c.GitHubClientID == "") != (c.GitHubClientSecret == "") {
		errs = append(errs, "set both GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET, or neither")
	}
	if c.Env == "production" {
		if c.GoogleClientID == "" && c.GitHubClientID == "" {
			errs = append(errs, "configure at least one of Google or GitHub OAuth")
		}
		if c.CookieDomain == "" {
			errs = append(errs, "COOKIE_DOMAIN is required in production (e.g. .example.com)")
		}
	}
	c.SMTPPort = 587
	if p := get("SMTP_PORT", false); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			errs = append(errs, "SMTP_PORT must be a number")
		}
		c.SMTPPort = n
	}
	if c.SMTPHost != "" && c.SMTPFrom == "" {
		errs = append(errs, "SMTP_FROM is required when SMTP_HOST is set")
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("invalid configuration:\n  - %s", strings.Join(errs, "\n  - "))
	}
	return c, nil
}

// EmailAllowed reports whether email is on the allowlist (case-insensitive).
// A * on the list allows everyone.
func (c *Config) EmailAllowed(email string) bool {
	return email != "" && (c.AllowedEmails["*"] || c.AllowedEmails[strings.ToLower(strings.TrimSpace(email))])
}
