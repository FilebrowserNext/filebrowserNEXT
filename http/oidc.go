package fbhttp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
)

const (
	oidcStateCookieName = "fb_oidc_state"
	oidcStateTTL        = 5 * time.Minute
	oidcTicketTTL       = 60 * time.Second
	oidcMaxPending      = 1024
)

type oidcTransaction struct {
	Nonce       string
	Verifier    string
	Redirect    string
	RedirectURL string
	ExpiresAt   time.Time
}

type oidcTicket struct {
	UserID    uint
	ExpiresAt time.Time
}

type oidcRuntime struct {
	mu           sync.Mutex
	providerURL  string
	provider     *oidc.Provider
	transactions map[string]oidcTransaction
	tickets      map[string]oidcTicket
}

func newOIDCRuntime() *oidcRuntime {
	return &oidcRuntime{
		transactions: make(map[string]oidcTransaction),
		tickets:      make(map[string]oidcTicket),
	}
}

func (rt *oidcRuntime) getProvider(ctx context.Context, issuerURL string) (*oidc.Provider, error) {
	rt.mu.Lock()
	if rt.provider != nil && rt.providerURL == issuerURL {
		p := rt.provider
		rt.mu.Unlock()
		return p, nil
	}
	rt.mu.Unlock()

	p, err := oidc.NewProvider(ctx, issuerURL)
	if err != nil {
		return nil, err
	}

	rt.mu.Lock()
	rt.providerURL = issuerURL
	rt.provider = p
	rt.mu.Unlock()

	return p, nil
}

func (rt *oidcRuntime) putTransaction(state string, tx oidcTransaction) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	now := time.Now()
	for k, v := range rt.transactions {
		if now.After(v.ExpiresAt) {
			delete(rt.transactions, k)
		}
	}
	if len(rt.transactions) >= oidcMaxPending {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range rt.transactions {
			if oldestKey == "" || v.ExpiresAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.ExpiresAt
			}
		}
		if oldestKey != "" {
			delete(rt.transactions, oldestKey)
		}
	}
	rt.transactions[state] = tx
}

func (rt *oidcRuntime) takeTransaction(state string) (oidcTransaction, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	tx, ok := rt.transactions[state]
	if !ok {
		return oidcTransaction{}, false
	}
	delete(rt.transactions, state)
	if time.Now().After(tx.ExpiresAt) {
		return oidcTransaction{}, false
	}
	return tx, true
}

func (rt *oidcRuntime) putTicket(code string, ticket oidcTicket) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	now := time.Now()
	for k, v := range rt.tickets {
		if now.After(v.ExpiresAt) {
			delete(rt.tickets, k)
		}
	}
	if len(rt.tickets) >= oidcMaxPending {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range rt.tickets {
			if oldestKey == "" || v.ExpiresAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.ExpiresAt
			}
		}
		if oldestKey != "" {
			delete(rt.tickets, oldestKey)
		}
	}
	rt.tickets[code] = ticket
}

func (rt *oidcRuntime) takeTicket(code string) (oidcTicket, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	t, ok := rt.tickets[code]
	if !ok {
		return oidcTicket{}, false
	}
	delete(rt.tickets, code)
	if time.Now().After(t.ExpiresAt) {
		return oidcTicket{}, false
	}
	return t, true
}

func randomOIDCToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func sanitizeOIDCRedirect(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\r\n\\") {
		return "/files/"
	}
	return raw
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func resolveOIDCRedirectURL(r *http.Request, baseURL string, configured string) string {
	if strings.TrimSpace(configured) != "" {
		return strings.TrimSpace(configured)
	}
	scheme := "http"
	if requestIsHTTPS(r) {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" || strings.ContainsAny(host, "/\\ \t\r\n@") {
		host = r.Host
	}
	return scheme + "://" + host + baseURL + "/api/auth/oidc/callback"
}

func oidcAuther(d *data) (*fbAuth.OIDCAuth, error) {
	if d.settings.AuthMethod != fbAuth.MethodOIDCAuth {
		return nil, nil
	}
	auther, err := d.store.Auth.Get(fbAuth.MethodOIDCAuth)
	if err != nil {
		return nil, err
	}
	oidcAuth, ok := auther.(*fbAuth.OIDCAuth)
	if !ok {
		return nil, nil
	}
	return oidcAuth, nil
}

func oidcErrorRedirect(w http.ResponseWriter, r *http.Request, baseURL, code string) (int, error) {
	target := baseURL + "/login?oidc_error=" + url.QueryEscape(code)
	http.Redirect(w, r, target, http.StatusFound)
	return 0, nil
}

func oidcLoginHandler(rt *oidcRuntime) handleFunc {
	return func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		oidcAuth, err := oidcAuther(d)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		if oidcAuth == nil {
			return http.StatusNotFound, nil
		}
		if err := oidcAuth.Validate(); err != nil {
			return http.StatusInternalServerError, err
		}

		provider, err := rt.getProvider(r.Context(), oidcAuth.IssuerURL)
		if err != nil {
			log.Printf("OIDC discovery failed for %s: %v", oidcAuth.IssuerURL, err)
			return oidcErrorRedirect(w, r, d.server.BaseURL, "provider_unavailable")
		}

		state, err := randomOIDCToken(32)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		nonce, err := randomOIDCToken(32)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		verifier := oauth2.GenerateVerifier()

		redirectURL := resolveOIDCRedirectURL(r, d.server.BaseURL, oidcAuth.RedirectURL)
		safeRedirect := sanitizeOIDCRedirect(r.URL.Query().Get("redirect"))

		rt.putTransaction(state, oidcTransaction{
			Nonce:       nonce,
			Verifier:    verifier,
			Redirect:    safeRedirect,
			RedirectURL: redirectURL,
			ExpiresAt:   time.Now().Add(oidcStateTTL),
		})

		http.SetCookie(w, &http.Cookie{
			Name:     oidcStateCookieName,
			Value:    state,
			Path:     "/",
			MaxAge:   int(oidcStateTTL.Seconds()),
			HttpOnly: true,
			Secure:   requestIsHTTPS(r),
			SameSite: http.SameSiteLaxMode,
		})

		oauthCfg := oauth2.Config{
			ClientID:     oidcAuth.ClientID,
			ClientSecret: oidcAuth.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  redirectURL,
			Scopes:       oidcAuth.EffectiveScopes(),
		}

		authURL := oauthCfg.AuthCodeURL(
			state,
			oidc.Nonce(nonce),
			oauth2.S256ChallengeOption(verifier),
		)

		http.Redirect(w, r, authURL, http.StatusFound)
		return 0, nil
	}
}

func oidcCallbackHandler(rt *oidcRuntime) handleFunc {
	return func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if !loginLimiter.allow(clientIP(r)) {
			return http.StatusTooManyRequests, nil
		}

		oidcAuth, err := oidcAuther(d)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		if oidcAuth == nil {
			return http.StatusNotFound, nil
		}

		// Always clear the state cookie on callback.
		http.SetCookie(w, &http.Cookie{
			Name:     oidcStateCookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   requestIsHTTPS(r),
			SameSite: http.SameSiteLaxMode,
		})

		if r.URL.Query().Get("error") != "" {
			return oidcErrorRedirect(w, r, d.server.BaseURL, "provider_denied")
		}

		state := r.URL.Query().Get("state")
		code := r.URL.Query().Get("code")
		cookie, err := r.Cookie(oidcStateCookieName)
		if err != nil || state == "" || code == "" ||
			subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 {
			return oidcErrorRedirect(w, r, d.server.BaseURL, "invalid_state")
		}

		tx, ok := rt.takeTransaction(state)
		if !ok {
			return oidcErrorRedirect(w, r, d.server.BaseURL, "invalid_state")
		}

		provider, err := rt.getProvider(r.Context(), oidcAuth.IssuerURL)
		if err != nil {
			log.Printf("OIDC discovery failed during callback: %v", err)
			return oidcErrorRedirect(w, r, d.server.BaseURL, "provider_unavailable")
		}

		oauthCfg := oauth2.Config{
			ClientID:     oidcAuth.ClientID,
			ClientSecret: oidcAuth.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  tx.RedirectURL,
			Scopes:       oidcAuth.EffectiveScopes(),
		}

		oauthToken, err := oauthCfg.Exchange(r.Context(), code, oauth2.VerifierOption(tx.Verifier))
		if err != nil {
			log.Printf("OIDC token exchange failed: %v", err)
			return oidcErrorRedirect(w, r, d.server.BaseURL, "exchange_failed")
		}

		rawIDToken, ok := oauthToken.Extra("id_token").(string)
		if !ok || rawIDToken == "" {
			return oidcErrorRedirect(w, r, d.server.BaseURL, "missing_id_token")
		}

		verifier := provider.Verifier(&oidc.Config{ClientID: oidcAuth.ClientID})
		idToken, err := verifier.Verify(r.Context(), rawIDToken)
		if err != nil {
			log.Printf("OIDC ID token verification failed: %v", err)
			return oidcErrorRedirect(w, r, d.server.BaseURL, "invalid_token")
		}

		if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(tx.Nonce)) != 1 {
			return oidcErrorRedirect(w, r, d.server.BaseURL, "invalid_nonce")
		}

		claims := map[string]any{}
		if err := idToken.Claims(&claims); err != nil {
			return oidcErrorRedirect(w, r, d.server.BaseURL, "invalid_token")
		}

		// Supplement claims from UserInfo if username or groups are missing in the ID token.
		username, groups, identityErr := oidcAuth.ExtractIdentity(claims)
		if identityErr != nil || (len(groups) == 0 && (oidcAuth.AdminGroup != "" || len(oidcAuth.AllowedGroups) > 0)) {
			if userInfo, uiErr := provider.UserInfo(r.Context(), oauth2.StaticTokenSource(oauthToken)); uiErr == nil {
				uiClaims := map[string]any{}
				if uiErr = userInfo.Claims(&uiClaims); uiErr == nil {
					for k, v := range uiClaims {
						if _, exists := claims[k]; !exists {
							claims[k] = v
						}
					}
					username, groups, identityErr = oidcAuth.ExtractIdentity(claims)
				}
			}
		}
		if identityErr != nil {
			log.Printf("OIDC identity extraction failed: %v", identityErr)
			return oidcErrorRedirect(w, r, d.server.BaseURL, "missing_username")
		}

		user, err := oidcAuth.ResolveUser(d.store.Users, d.settings, d.server, username, groups)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				return oidcErrorRedirect(w, r, d.server.BaseURL, "access_denied")
			}
			log.Printf("OIDC user resolution failed: %v", err)
			return oidcErrorRedirect(w, r, d.server.BaseURL, "internal_error")
		}

		ticketCode, err := randomOIDCToken(32)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		rt.putTicket(ticketCode, oidcTicket{
			UserID:    user.ID,
			ExpiresAt: time.Now().Add(oidcTicketTTL),
		})

		q := url.Values{}
		q.Set("oidc_code", ticketCode)
		if tx.Redirect != "" && tx.Redirect != "/files/" {
			q.Set("redirect", tx.Redirect)
		}
		http.Redirect(w, r, d.server.BaseURL+"/login?"+q.Encode(), http.StatusFound)
		return 0, nil
	}
}

type oidcExchangeBody struct {
	Code string `json:"code"`
}

func oidcExchangeHandler(rt *oidcRuntime, tokenExpireTime time.Duration) handleFunc {
	return func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if !loginLimiter.allow(clientIP(r)) {
			return http.StatusTooManyRequests, nil
		}
		if r.Body == nil {
			return http.StatusBadRequest, nil
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodySize)

		oidcAuth, err := oidcAuther(d)
		if err != nil {
			return http.StatusInternalServerError, err
		}
		if oidcAuth == nil {
			return http.StatusNotFound, nil
		}

		var body oidcExchangeBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Code) == "" {
			return http.StatusBadRequest, nil
		}

		ticket, ok := rt.takeTicket(strings.TrimSpace(body.Code))
		if !ok {
			return http.StatusForbidden, nil
		}

		user, err := d.store.Users.Get(d.server.Root, d.server.FollowExternalSymlinks, ticket.UserID)
		if err != nil {
			return http.StatusForbidden, nil
		}

		return printToken(w, r, d, user, tokenExpireTime)
	}
}
