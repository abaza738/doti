package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
	"workledger/internal/db"
)

const (
	sessionCookie  = "wl_session"
	hintCookie     = "wl_signed_in" // readable by the frontend; holds no secret
	oauthCookie    = "wl_oauth"
	sessionTTL     = 30 * 24 * time.Hour
	sessionRefresh = 15 * 24 * time.Hour
)

func (a *App) initOAuth() {
	a.oauth = map[string]*oauth2.Config{}
	if a.cfg.GoogleClientID != "" {
		a.oauth["google"] = &oauth2.Config{
			ClientID:     a.cfg.GoogleClientID,
			ClientSecret: a.cfg.GoogleClientSecret,
			Endpoint:     endpoints.Google,
			RedirectURL:  a.cfg.APIURL + "/auth/google/callback",
			Scopes:       []string{"openid", "email", "profile"},
		}
	}
	if a.cfg.GitHubClientID != "" {
		a.oauth["github"] = &oauth2.Config{
			ClientID:     a.cfg.GitHubClientID,
			ClientSecret: a.cfg.GitHubClientSecret,
			Endpoint:     endpoints.GitHub,
			RedirectURL:  a.cfg.APIURL + "/auth/github/callback",
			Scopes:       []string{"read:user", "user:email"},
		}
	}
}

// --- tokens and signing ---

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// hashToken is what we store: a leaked sessions table cannot be replayed.
func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// slideExpiry extends a session to a fresh 30 days once fewer than 15 remain.
func slideExpiry(now, expires time.Time) (time.Time, bool) {
	if expires.Sub(now) < sessionRefresh {
		return now.Add(sessionTTL), true
	}
	return expires, false
}

func (a *App) sign(payload []byte) string {
	m := hmac.New(sha256.New, a.cfg.SessionSecret)
	m.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *App) verify(signed string) ([]byte, bool) {
	p, s, found := strings.Cut(signed, ".")
	if !found {
		return nil, false
	}
	payload, err1 := base64.RawURLEncoding.DecodeString(p)
	sig, err2 := base64.RawURLEncoding.DecodeString(s)
	if err1 != nil || err2 != nil {
		return nil, false
	}
	m := hmac.New(sha256.New, a.cfg.SessionSecret)
	m.Write(payload)
	return payload, hmac.Equal(sig, m.Sum(nil))
}

func (a *App) cookie(name, value string, maxAge int, path string) *http.Cookie {
	c := &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: !a.cfg.Dev(),
	}
	if !a.cfg.Dev() && (name == sessionCookie || name == hintCookie) {
		c.Domain = a.cfg.CookieDomain
	}
	if name == hintCookie {
		c.HttpOnly = false
	}
	return c
}

// setSession sets (or with an empty token, clears) the session cookie and the
// hint cookie that lets the frontend skip GET /api/me when signed out.
func (a *App) setSession(w http.ResponseWriter, token string) {
	age, hint := int(sessionTTL.Seconds()), "1"
	if token == "" {
		age, hint = -1, ""
	}
	http.SetCookie(w, a.cookie(sessionCookie, token, age, "/"))
	http.SetCookie(w, a.cookie(hintCookie, hint, age, "/"))
}

// --- session middleware ---

func currentUser(r *http.Request) db.User {
	u, _ := r.Context().Value(keyUser).(db.User)
	return u
}

func currentSession(r *http.Request) []byte {
	s, _ := r.Context().Value(keySession).([]byte)
	return s
}

func (a *App) sessionUser(r *http.Request) (db.User, db.Session, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return db.User{}, db.Session{}, pgx.ErrNoRows
	}
	s, err := a.q.GetSession(r.Context(), hashToken(c.Value))
	if err != nil {
		return db.User{}, db.Session{}, err
	}
	u, err := a.q.GetUser(r.Context(), s.UserID)
	return u, s, err
}

func (a *App) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, s, err := a.sessionUser(r)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				a.writeError(w, r, err)
				return
			}
			if _, err := r.Cookie(hintCookie); err == nil {
				a.setSession(w, "") // stale hint: clear it so the next load skips the call
			}
			writeJSON(w, 401, map[string]any{"error": apiError{Code: "unauthorized", Message: "Sign in to continue."}})
			return
		}
		now := a.now()
		exp, extended := slideExpiry(now, s.ExpiresAt)
		if extended || now.Sub(s.LastSeenAt) > 5*time.Minute {
			if err := a.q.TouchSession(r.Context(), db.TouchSessionParams{ID: s.ID, ExpiresAt: exp}); err != nil {
				a.writeError(w, r, err)
				return
			}
			if extended {
				c, _ := r.Cookie(sessionCookie)
				a.setSession(w, c.Value)
			}
		}
		if r.Method != http.MethodGet && !a.limiter.Allow(hex.EncodeToString(s.ID)) {
			writeJSON(w, 429, map[string]any{"error": apiError{Code: "rate_limited", Message: "Too many changes. Wait a minute and try again."}})
			return
		}
		if r.Method != http.MethodGet && r.URL.Path != "/api/me/test-email" { // sending mail is slow and changes nothing
			defer a.lockUser(u.ID)()
			if u, err = a.q.GetUser(r.Context(), u.ID); err != nil { // as the write before this one left it
				a.writeError(w, r, err)
				return
			}
		}
		ctx := context.WithValue(r.Context(), keyUser, u)
		ctx = context.WithValue(ctx, keySession, s.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *App) startSession(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	token := randomToken()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		ip = strings.TrimSpace(strings.Split(f, ",")[0])
	}
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	err := a.q.CreateSession(r.Context(), db.CreateSessionParams{
		ID: hashToken(token), UserID: userID, ExpiresAt: a.now().Add(sessionTTL), UserAgent: ua, Ip: ip,
	})
	if err != nil {
		return err
	}
	a.setSession(w, token)
	return nil
}

// --- OAuth ---

type oauthState struct {
	Provider string `json:"p"`
	State    string `json:"s"`
	Verifier string `json:"v"`
	TZ       string `json:"tz,omitempty"`
	Link     bool   `json:"l,omitempty"`
	Expires  int64  `json:"e"`
}

type profile struct {
	ID, Email, Name, Avatar string
}

func (a *App) oauthStart(w http.ResponseWriter, r *http.Request) error {
	provider := r.PathValue("provider")
	oc := a.oauth[provider]
	if oc == nil {
		return errNotFound()
	}
	st := oauthState{
		Provider: provider, State: randomToken(), Verifier: oauth2.GenerateVerifier(),
		TZ: r.URL.Query().Get("tz"), Link: r.URL.Query().Get("link") == "1",
		Expires: a.now().Add(10 * time.Minute).Unix(),
	}
	if _, err := time.LoadLocation(st.TZ); err != nil || len(st.TZ) > 64 {
		st.TZ = ""
	}
	payload, _ := json.Marshal(st)
	http.SetCookie(w, a.cookie(oauthCookie, a.sign(payload), 600, "/auth"))
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(st.Verifier)}
	if provider == "google" {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "select_account"))
	}
	http.Redirect(w, r, oc.AuthCodeURL(st.State, opts...), http.StatusFound)
	return nil
}

func (a *App) redirectSignInError(w http.ResponseWriter, r *http.Request, code string) error {
	http.Redirect(w, r, a.cfg.FrontendURL+"/sign-in?error="+url.QueryEscape(code), http.StatusFound)
	return nil
}

func (a *App) oauthCallback(w http.ResponseWriter, r *http.Request) error {
	provider := r.PathValue("provider")
	oc := a.oauth[provider]
	if oc == nil {
		return errNotFound()
	}
	http.SetCookie(w, a.cookie(oauthCookie, "", -1, "/auth"))
	c, err := r.Cookie(oauthCookie)
	if err != nil {
		return a.redirectSignInError(w, r, "oauth_failed")
	}
	payload, valid := a.verify(c.Value)
	var st oauthState
	if !valid || json.Unmarshal(payload, &st) != nil || st.Provider != provider ||
		st.Expires < a.now().Unix() || !hmac.Equal([]byte(st.State), []byte(r.URL.Query().Get("state"))) {
		return a.redirectSignInError(w, r, "oauth_failed")
	}
	if r.URL.Query().Get("error") != "" {
		return a.redirectSignInError(w, r, "oauth_cancelled")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	tok, err := oc.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		a.log.Warn("oauth exchange failed", "provider", provider, "err", err)
		return a.redirectSignInError(w, r, "oauth_failed")
	}
	client := oc.Client(ctx, tok)
	var p profile
	if provider == "google" {
		p, err = googleProfile(client)
	} else {
		p, err = githubProfile(client)
	}
	if err != nil {
		a.log.Warn("oauth profile failed", "provider", provider, "err", err)
		return a.redirectSignInError(w, r, "oauth_failed")
	}
	if !a.cfg.EmailAllowed(p.Email) {
		a.log.Warn("sign-in refused, email not allowed", "provider", provider)
		return a.redirectSignInError(w, r, "not_allowed")
	}

	if st.Link {
		u, _, err := a.sessionUser(r)
		if err == nil {
			if err := a.q.CreateIdentity(r.Context(), db.CreateIdentityParams{
				UserID: u.ID, Provider: provider, ProviderUserID: p.ID, Email: p.Email,
			}); err != nil {
				return err
			}
			http.Redirect(w, r, a.cfg.FrontendURL+"/settings?linked="+provider, http.StatusFound)
			return nil
		}
	}

	userID, err := a.findOrCreateUser(r.Context(), provider, p, st.TZ)
	if err != nil {
		return err
	}
	if err := a.startSession(w, r, userID); err != nil {
		return err
	}
	http.Redirect(w, r, a.cfg.FrontendURL+"/now", http.StatusFound)
	return nil
}

// findOrCreateUser maps provider identities to one user per email.
func (a *App) findOrCreateUser(ctx context.Context, provider string, p profile, tz string) (uuid.UUID, error) {
	var name, avatar *string
	if p.Name != "" {
		name = &p.Name
	}
	if p.Avatar != "" {
		avatar = &p.Avatar
	}
	ident, err := a.q.GetIdentity(ctx, db.GetIdentityParams{Provider: provider, ProviderUserID: p.ID})
	if err == nil {
		_ = a.q.UpdateUserFromProvider(ctx, db.UpdateUserFromProviderParams{ID: ident.UserID, DisplayName: name, AvatarUrl: avatar})
		return ident.UserID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	u, err := a.q.GetUserByEmail(ctx, p.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		if tz == "" {
			tz = "UTC"
		}
		u, err = a.q.CreateUser(ctx, db.CreateUserParams{Email: strings.ToLower(p.Email), DisplayName: name, AvatarUrl: avatar, TimeZone: tz})
	} else if err == nil {
		_ = a.q.UpdateUserFromProvider(ctx, db.UpdateUserFromProviderParams{ID: u.ID, DisplayName: name, AvatarUrl: avatar})
	}
	if err != nil {
		return uuid.Nil, err
	}
	if provider != "" {
		err = a.q.CreateIdentity(ctx, db.CreateIdentityParams{UserID: u.ID, Provider: provider, ProviderUserID: p.ID, Email: p.Email})
	}
	return u.ID, err
}

func getJSON(client *http.Client, u string, v any) error {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("GET %s: %s", u, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

// Provider API URLs. Tests point them at a fake provider.
var (
	googleUserinfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
	githubAPIURL      = "https://api.github.com"
)

func googleProfile(client *http.Client) (profile, error) {
	var g struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := getJSON(client, googleUserinfoURL, &g); err != nil {
		return profile{}, err
	}
	if !g.EmailVerified {
		return profile{}, errors.New("google email not verified")
	}
	return profile{ID: g.Sub, Email: g.Email, Name: g.Name, Avatar: g.Picture}, nil
}

func githubProfile(client *http.Client) (profile, error) {
	var u struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := getJSON(client, githubAPIURL+"/user", &u); err != nil {
		return profile{}, err
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := getJSON(client, githubAPIURL+"/user/emails", &emails); err != nil {
		return profile{}, err
	}
	p := profile{ID: fmt.Sprint(u.ID), Name: u.Name, Avatar: u.AvatarURL}
	if p.Name == "" {
		p.Name = u.Login
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			p.Email = e.Email
		}
	}
	if p.Email == "" {
		return profile{}, errors.New("github account has no primary verified email")
	}
	return p, nil
}

// testLogin exists only when APP_ENV=test, for end-to-end tests.
func (a *App) testLogin(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		TimeZone string `json:"timeZone"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if !a.cfg.EmailAllowed(in.Email) {
		return &apiError{Status: 403, Code: "not_allowed", Message: "This account is not allowed to use Work Ledger."}
	}
	id, err := a.findOrCreateUser(r.Context(), "", profile{Email: in.Email}, in.TimeZone)
	if err != nil {
		return err
	}
	if err := a.startSession(w, r, id); err != nil {
		return err
	}
	return noContent(w)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) error {
	if _, s, err := a.sessionUser(r); err == nil {
		if _, err := a.q.DeleteSession(r.Context(), db.DeleteSessionParams{ID: s.ID, UserID: s.UserID}); err != nil {
			return err
		}
		a.hub.Close(s.UserID)
	}
	a.setSession(w, "")
	return noContent(w)
}

func (a *App) logoutAll(w http.ResponseWriter, r *http.Request) error {
	if err := a.q.DeleteUserSessions(r.Context(), currentUser(r).ID); err != nil {
		return err
	}
	a.hub.Close(currentUser(r).ID)
	a.setSession(w, "")
	return noContent(w)
}

type sessionOut struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"userAgent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
	Current    bool      `json:"current"`
}

func (a *App) listSessions(w http.ResponseWriter, r *http.Request) error {
	rows, err := a.q.ListSessions(r.Context(), currentUser(r).ID)
	if err != nil {
		return err
	}
	cur := currentSession(r)
	out := []sessionOut{}
	for _, s := range rows {
		out = append(out, sessionOut{
			ID: hex.EncodeToString(s.ID), UserAgent: s.UserAgent, IP: s.Ip,
			CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, Current: hmac.Equal(s.ID, cur),
		})
	}
	return ok(w, map[string]any{"items": out})
}

func (a *App) deleteSession(w http.ResponseWriter, r *http.Request) error {
	id, err := hex.DecodeString(r.PathValue("id"))
	if err != nil {
		return errNotFound()
	}
	n, err := a.q.DeleteSession(r.Context(), db.DeleteSessionParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound()
	}
	a.hub.Close(currentUser(r).ID)
	return noContent(w)
}

// --- signed one-click unsubscribe links ---

func (a *App) unsubscribeURL(userID uuid.UUID, kind string) string {
	token := a.sign([]byte(userID.String() + "|" + kind))
	return a.cfg.APIURL + "/api/unsubscribe?t=" + url.QueryEscape(token)
}

func (a *App) unsubscribe(w http.ResponseWriter, r *http.Request) error {
	payload, valid := a.verify(r.URL.Query().Get("t"))
	id, kind, _ := strings.Cut(string(payload), "|")
	uid, err := uuid.Parse(id)
	if !valid || err != nil || (kind != "review" && kind != "digest") {
		return errBadRequest("This link is invalid.")
	}
	if err := a.q.DisableReminder(r.Context(), db.DisableReminderParams{ID: uid, Kind: kind}); err != nil {
		return err
	}
	a.hub.Publish(uid, Event{Type: "changed", Resource: "me", ID: uid.String()})
	http.Redirect(w, r, a.cfg.FrontendURL+"/settings?unsubscribed="+kind, http.StatusFound)
	return nil
}
