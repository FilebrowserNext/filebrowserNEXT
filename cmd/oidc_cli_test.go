package cmd

import (
	"path/filepath"
	"testing"

	"github.com/asdine/storm/v3"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
)

func TestCLIOIDCAndSearchIndexConfig(t *testing.T) {
	t.Parallel()

	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	addConfigFlags(flags)

	err := flags.Parse([]string{
		"--auth.method=oidc",
		"--auth.oidc.issuer=https://idp.example.org/application/o/filebrowser/",
		"--auth.oidc.clientId=fb-client",
		"--auth.oidc.clientSecret=top-secret-value",
		"--auth.oidc.adminGroup=admins",
		"--auth.oidc.allowedGroups=admins,staff",
		"--auth.oidc.autoCreateUser=true",
		"--auth.oidc.displayName=Authentik",
		"--auth.oidc.allowLocalAuth=true",
		"--enableSearchIndex=true",
		"--cacheFolderSizes=true",
	})
	require.NoError(t, err)

	set := &settings.Settings{Key: generateKey()}
	ser := &settings.Server{}

	auther, err := getSettings(flags, set, ser, nil, true)
	require.NoError(t, err)

	require.Equal(t, auth.MethodOIDCAuth, set.AuthMethod)
	require.True(t, ser.EnableSearchIndex)
	require.True(t, ser.CacheFolderSizes)

	oidcAuth, ok := auther.(*auth.OIDCAuth)
	require.True(t, ok)
	require.Equal(t, "https://idp.example.org/application/o/filebrowser/", oidcAuth.IssuerURL)
	require.Equal(t, "fb-client", oidcAuth.ClientID)
	require.Equal(t, "top-secret-value", oidcAuth.ClientSecret)
	require.Equal(t, "admins", oidcAuth.AdminGroup)
	require.Equal(t, []string{"admins", "staff"}, oidcAuth.AllowedGroups)
	require.True(t, oidcAuth.AutoCreateUser)
	require.True(t, oidcAuth.AllowLocalAuth)

	// Redaction must hide clientSecret
	redacted, ok := redactAuther(oidcAuth).(auth.OIDCAuth)
	require.True(t, ok)
	require.Equal(t, "(hidden)", redacted.ClientSecret)

	// Persist and reload from BoltDB
	db, err := storm.Open(filepath.Join(t.TempDir(), "cli.db"))
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	st, err := bolt.NewStorage(db)
	require.NoError(t, err)
	require.NoError(t, st.Settings.Save(set))
	require.NoError(t, st.Settings.SaveServer(ser))
	require.NoError(t, st.Auth.Save(oidcAuth))

	loadedAuther, err := st.Auth.Get(auth.MethodOIDCAuth)
	require.NoError(t, err)
	loadedOIDC, ok := loadedAuther.(*auth.OIDCAuth)
	require.True(t, ok)
	require.Equal(t, "fb-client", loadedOIDC.ClientID)
	require.Equal(t, "top-secret-value", loadedOIDC.ClientSecret)

	// Partial update via config set must preserve untouched OIDC fields
	setFlags := pflag.NewFlagSet("set", pflag.ContinueOnError)
	addConfigFlags(setFlags)
	require.NoError(t, setFlags.Parse([]string{"--auth.oidc.displayName=Keycloak"}))

	updatedAuther, err := getSettings(setFlags, set, ser, loadedOIDC, false)
	require.NoError(t, err)
	updatedOIDC, ok := updatedAuther.(*auth.OIDCAuth)
	require.True(t, ok)
	require.Equal(t, "Keycloak", updatedOIDC.DisplayName)
	require.Equal(t, "top-secret-value", updatedOIDC.ClientSecret)
	require.Equal(t, "https://idp.example.org/application/o/filebrowser/", updatedOIDC.IssuerURL)
}
