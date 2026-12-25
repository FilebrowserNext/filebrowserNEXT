package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/users"
)

// MethodOIDCAuth is used to identify OpenID Connect authentication.
const MethodOIDCAuth settings.AuthMethod = "oidc"

const (
	DefaultOIDCUsernameClaim = "preferred_username"
	DefaultOIDCGroupsClaim   = "groups"
	DefaultOIDCDisplayName   = "SSO"
)

// OIDCAuth is an OpenID Connect implementation of an auther.
type OIDCAuth struct {
	IssuerURL      string   `json:"issuerUrl"`
	ClientID       string   `json:"clientId"`
	ClientSecret   string   `json:"clientSecret"`
	RedirectURL    string   `json:"redirectUrl"`
	Scopes         []string `json:"scopes"`
	UsernameClaim  string   `json:"usernameClaim"`
	GroupsClaim    string   `json:"groupsClaim"`
	AdminGroup     string   `json:"adminGroup"`
	AllowedGroups  []string `json:"allowedGroups"`
	AutoCreateUser bool     `json:"autoCreateUser"`
	DisplayName    string   `json:"displayName"`
	AllowLocalAuth bool     `json:"allowLocalAuth"`
}

// Validate checks that required OIDC configuration fields are valid.
func (a OIDCAuth) Validate() error {
	if strings.TrimSpace(a.IssuerURL) == "" {
		return errors.New("you must set 'auth.oidc.issuer' for method 'oidc'")
	}
	u, err := url.Parse(a.IssuerURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid OIDC issuer URL: %q", a.IssuerURL)
	}
	if strings.TrimSpace(a.ClientID) == "" {
		return errors.New("you must set 'auth.oidc.clientId' for method 'oidc'")
	}
	if strings.TrimSpace(a.RedirectURL) != "" {
		ru, err := url.Parse(a.RedirectURL)
		if err != nil || (ru.Scheme != "http" && ru.Scheme != "https") || ru.Host == "" {
			return fmt.Errorf("invalid OIDC redirect URL: %q", a.RedirectURL)
		}
	}
	return nil
}

// EffectiveScopes returns the OAuth2/OIDC scopes to request, always including "openid".
func (a OIDCAuth) EffectiveScopes() []string {
	var scopes []string
	if len(a.Scopes) == 0 {
		scopes = []string{"openid", "profile", "email"}
	} else {
		for _, s := range a.Scopes {
			s = strings.TrimSpace(s)
			if s != "" && !slices.Contains(scopes, s) {
				scopes = append(scopes, s)
			}
		}
	}
	if !slices.Contains(scopes, "openid") {
		scopes = append([]string{"openid"}, scopes...)
	}
	return scopes
}

// EffectiveDisplayName returns the label shown on the login button.
func (a OIDCAuth) EffectiveDisplayName() string {
	if strings.TrimSpace(a.DisplayName) != "" {
		return strings.TrimSpace(a.DisplayName)
	}
	return DefaultOIDCDisplayName
}

// Auth handles POST /api/login requests when OIDC is enabled.
// If AllowLocalAuth is enabled, local username/password authentication is allowed
// alongside OIDC; otherwise password login is rejected.
func (a OIDCAuth) Auth(r *http.Request, usr users.Store, setting *settings.Settings, srv *settings.Server) (*users.User, error) {
	if a.AllowLocalAuth {
		return JSONAuth{}.Auth(r, usr, setting, srv)
	}
	return nil, os.ErrPermission
}

// LoginPage returns true so the frontend renders the SSO sign-in button.
func (a OIDCAuth) LoginPage() bool {
	return true
}

// ExtractIdentity extracts the username and group list from OIDC ID token / UserInfo claims.
func (a OIDCAuth) ExtractIdentity(claims map[string]any) (string, []string, error) {
	usernameClaim := strings.TrimSpace(a.UsernameClaim)
	if usernameClaim == "" {
		usernameClaim = DefaultOIDCUsernameClaim
	}

	username := claimString(claims, usernameClaim)
	if username == "" {
		username = claimString(claims, "email")
	}
	if username == "" {
		username = claimString(claims, "sub")
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return "", nil, errors.New("OIDC claims do not contain a usable username")
	}
	if username == "." || username == ".." || strings.ContainsAny(username, "/\\\x00") || strings.Contains(username, "..") {
		return "", nil, fmt.Errorf("invalid OIDC username claim: %q", username)
	}

	groupsClaim := strings.TrimSpace(a.GroupsClaim)
	if groupsClaim == "" {
		groupsClaim = DefaultOIDCGroupsClaim
	}
	groups := claimStringSlice(claims, groupsClaim)

	return username, groups, nil
}

// ResolveUser validates group membership and loads (or provisions/updates) the File Browser user.
func (a OIDCAuth) ResolveUser(usr users.Store, setting *settings.Settings, srv *settings.Server, username string, groups []string) (*users.User, error) {
	if len(a.AllowedGroups) > 0 {
		allowed := false
		for _, g := range a.AllowedGroups {
			g = strings.TrimSpace(g)
			if g != "" && slices.Contains(groups, g) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, os.ErrPermission
		}
	}

	hasAdminMapping := strings.TrimSpace(a.AdminGroup) != ""
	isAdmin := hasAdminMapping && slices.Contains(groups, strings.TrimSpace(a.AdminGroup))

	user, err := usr.Get(srv.Root, srv.FollowExternalSymlinks, username)
	if errors.Is(err, fberrors.ErrNotExist) {
		if !a.AutoCreateUser {
			return nil, os.ErrPermission
		}
		return a.createUser(usr, setting, srv, username, isAdmin)
	}
	if err != nil {
		return nil, err
	}

	if hasAdminMapping && user.Perm.Admin != isAdmin {
		user.Perm.Admin = isAdmin
		if err := usr.Update(user, "Perm"); err != nil {
			return nil, err
		}
	}

	return user, nil
}

func (a OIDCAuth) createUser(usr users.Store, setting *settings.Settings, srv *settings.Server, username string, isAdmin bool) (*users.User, error) {
	const randomPasswordLength = settings.DefaultMinimumPasswordLength + 10
	pwd, err := users.RandomPwd(randomPasswordLength)
	if err != nil {
		return nil, err
	}

	hashedRandomPassword, err := users.ValidateAndHashPwd(pwd, setting.MinimumPasswordLength)
	if err != nil {
		return nil, err
	}

	user := &users.User{
		Username:     username,
		Password:     hashedRandomPassword,
		LockPassword: true,
	}
	setting.Defaults.Apply(user)
	user.Perm.Admin = isAdmin
	user.Perm.Execute = false
	user.Commands = []string{}

	derivedScope, err := setting.CreateUserHome(user, srv.Root, false)
	if err != nil {
		return nil, err
	}

	if err = usr.SaveProvisioned(user, derivedScope); err != nil {
		return nil, err
	}

	return user, nil
}

func claimString(claims map[string]any, key string) string {
	val, ok := claims[key]
	if !ok || val == nil {
		return ""
	}
	s, ok := val.(string)
	if !ok {
		return ""
	}
	return s
}

func claimStringSlice(claims map[string]any, key string) []string {
	val, ok := claims[key]
	if !ok || val == nil {
		return nil
	}
	switch v := val.(type) {
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	case string:
		var out []string
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
		return out
	default:
		return nil
	}
}
