package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

// fakeProvider plays Google and GitHub: it checks the PKCE verifier at the
// token endpoint and serves the profile endpoints the app calls.
func fakeProvider(t *testing.T, email string, verified bool) *httptest.Server {
	var challenge string
	mux := http.NewServeMux()
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		challenge = r.URL.Query().Get("code_challenge")
		if r.URL.Query().Get("code_challenge_method") != "S256" || challenge == "" {
			t.Error("authorize without S256 PKCE")
		}
		http.Redirect(w, r, r.URL.Query().Get("redirect_uri")+"?code=good&state="+url.QueryEscape(r.URL.Query().Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if r.Form.Get("code") != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer"}`))
	})
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok" {
				http.Error(w, "no token", http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/userinfo", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"sub": "g-1", "email": email, "email_verified": verified, "name": "Gee"})
	}))
	mux.HandleFunc("/user", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "login": "octo"})
	}))
	mux.HandleFunc("/user/emails", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"email": "other@example.com", "primary": false, "verified": true},
			{"email": email, "primary": true, "verified": verified},
		})
	}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

// signInVia runs start -> provider -> callback in a browser-like client and
// returns where the API finally sent it.
func signInVia(t *testing.T, provider string, jar http.CookieJar, query string) string {
	t.Helper()
	c := &http.Client{Jar: jar, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if strings.HasPrefix(req.URL.String(), front) {
			return http.ErrUseLastResponse // stop at the frontend
		}
		return nil
	}}
	res, err := c.Get(srv.URL + "/auth/" + provider + "/start" + query)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.Header.Get("Location")
}

func TestOAuthFlow(t *testing.T) {
	integration(t)
	const email = "oauth-user@example.com"
	allow(email)
	p := fakeProvider(t, email, true)
	ep := oauth2.Endpoint{AuthURL: p.URL + "/authorize", TokenURL: p.URL + "/token", AuthStyle: oauth2.AuthStyleInParams}
	savedOAuth, savedG, savedGH := app.oauth, googleUserinfoURL, githubAPIURL
	t.Cleanup(func() { app.oauth, googleUserinfoURL, githubAPIURL = savedOAuth, savedG, savedGH })
	googleUserinfoURL, githubAPIURL = p.URL+"/userinfo", p.URL
	app.oauth = map[string]*oauth2.Config{
		"google": {ClientID: "g", ClientSecret: "s", Endpoint: ep, RedirectURL: srv.URL + "/auth/google/callback"},
		"github": {ClientID: "h", ClientSecret: "s", Endpoint: ep, RedirectURL: srv.URL + "/auth/github/callback"},
	}

	// GitHub: primary verified email, lands on /log signed in, time zone from ?tz=
	jar, _ := cookiejar.New(nil)
	if loc := signInVia(t, "github", jar, "?tz=Asia/Tokyo"); loc != front+"/log" {
		t.Fatalf("github sign-in ended at %q", loc)
	}
	c := &client{t: t, http: &http.Client{Jar: jar}}
	if hint := cookieValue(jar, hintCookie); hint != "1" {
		t.Fatalf("hint cookie after sign-in: %q", hint)
	}
	me := c.must(200, "GET", "/api/me", nil)
	if me["email"] != email || me["timeZone"] != "Asia/Tokyo" {
		t.Fatalf("me after github: %v", me)
	}

	// Google with the same email on a second device: same user, both identities
	jar2, _ := cookiejar.New(nil)
	if loc := signInVia(t, "google", jar2, ""); loc != front+"/log" {
		t.Fatalf("google sign-in ended at %q", loc)
	}
	me2 := (&client{t: t, http: &http.Client{Jar: jar2}}).must(200, "GET", "/api/me", nil)
	if me2["id"] != me["id"] || len(me2["identities"].([]any)) != 2 {
		t.Fatalf("google did not map to the same user: %v", me2)
	}

	// A state that does not match the signed cookie is refused
	jar3, _ := cookiejar.New(nil)
	c3 := &http.Client{Jar: jar3, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ := c3.Get(srv.URL + "/auth/github/start")
	res.Body.Close()
	res, _ = c3.Get(srv.URL + "/auth/github/callback?code=good&state=forged")
	res.Body.Close()
	if loc := res.Header.Get("Location"); loc != front+"/sign-in?error=oauth_failed" {
		t.Fatalf("forged state ended at %q", loc)
	}
}

func TestOAuthRefusesUnlistedAndUnverified(t *testing.T) {
	integration(t)
	saved, savedG, savedGH := app.oauth, googleUserinfoURL, githubAPIURL
	t.Cleanup(func() { app.oauth, googleUserinfoURL, githubAPIURL = saved, savedG, savedGH })
	for _, tc := range []struct {
		email    string
		allowed  bool
		verified bool
		want     string
	}{
		{"stranger@example.com", false, true, "not_allowed"},
		{"unverified@example.com", true, false, "oauth_failed"},
	} {
		if tc.allowed {
			allow(tc.email)
		}
		p := fakeProvider(t, tc.email, tc.verified)
		ep := oauth2.Endpoint{AuthURL: p.URL + "/authorize", TokenURL: p.URL + "/token", AuthStyle: oauth2.AuthStyleInParams}
		googleUserinfoURL, githubAPIURL = p.URL+"/userinfo", p.URL
		app.oauth = map[string]*oauth2.Config{"github": {ClientID: "h", ClientSecret: "s", Endpoint: ep, RedirectURL: srv.URL + "/auth/github/callback"}}
		jar, _ := cookiejar.New(nil)
		if loc := signInVia(t, "github", jar, ""); loc != front+"/sign-in?error="+tc.want {
			t.Fatalf("%s ended at %q", tc.email, loc)
		}
		u, _ := url.Parse(srv.URL)
		for _, ck := range jar.Cookies(u) {
			if ck.Name == sessionCookie {
				t.Fatalf("%s got a session", tc.email)
			}
		}
	}
}

func cookieValue(jar http.CookieJar, name string) string {
	u, _ := url.Parse(srv.URL)
	for _, c := range jar.Cookies(u) {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func TestHintCookieClearedOnSignOut(t *testing.T) {
	c := newUser(t)
	jar := c.http.Jar
	if cookieValue(jar, hintCookie) != "1" {
		t.Fatal("no hint cookie after sign-in")
	}
	c.must(204, "POST", "/auth/logout", nil)
	if v := cookieValue(jar, hintCookie); v != "" {
		t.Fatalf("hint cookie after sign-out: %q", v)
	}
}
