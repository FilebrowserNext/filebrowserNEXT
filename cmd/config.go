package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/filebrowser/filebrowser/v2/auth"
	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/settings"
)

func init() {
	rootCmd.AddCommand(configCmd)
}

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Configuration management utility",
	Long:  `Configuration management utility.`,
	Args:  cobra.NoArgs,
}

func addConfigFlags(flags *pflag.FlagSet) {
	addServerFlags(flags)
	addUserFlags(flags)

	flags.BoolP("signup", "s", false, "allow users to signup")
	flags.Bool("hideLoginButton", false, "hide login button from public pages")
	flags.Bool("createUserDir", false, "generate user's home directory automatically")
	flags.Uint("minimumPasswordLength", settings.DefaultMinimumPasswordLength, "minimum password length for new users")
	flags.String("shell", "", "shell command to which other commands should be appended")

	// NB: these are string so they can be presented as octal in the help text
	// as that's the conventional representation for modes in Unix.
	flags.String("fileMode", fmt.Sprintf("%O", settings.DefaultFileMode), "mode bits that new files are created with")
	flags.String("dirMode", fmt.Sprintf("%O", settings.DefaultDirMode), "mode bits that new directories are created with")

	flags.String("auth.method", string(auth.MethodJSONAuth), "authentication type (json, proxy, hook, oidc, noauth)")
	flags.String("auth.header", "", "HTTP header for auth.method=proxy")
	flags.String("auth.command", "", "command for auth.method=hook")
	flags.String("auth.logoutPage", "", "url of custom logout page")

	flags.String("auth.oidc.issuer", "", "OIDC issuer URL for auth.method=oidc")
	flags.String("auth.oidc.clientId", "", "OIDC client ID for auth.method=oidc")
	flags.String("auth.oidc.clientSecret", "", "OIDC client secret for auth.method=oidc")
	flags.String("auth.oidc.redirectUrl", "", "OIDC callback redirect URL (defaults to <origin><baseURL>/api/auth/oidc/callback)")
	flags.StringSlice("auth.oidc.scopes", []string{"openid", "profile", "email"}, "OIDC scopes to request")
	flags.String("auth.oidc.usernameClaim", auth.DefaultOIDCUsernameClaim, "OIDC claim used as username")
	flags.String("auth.oidc.groupsClaim", auth.DefaultOIDCGroupsClaim, "OIDC claim containing user groups")
	flags.String("auth.oidc.adminGroup", "", "OIDC group name that grants admin privileges")
	flags.StringSlice("auth.oidc.allowedGroups", nil, "OIDC groups allowed to sign in (empty allows all)")
	flags.Bool("auth.oidc.autoCreateUser", false, "automatically provision File Browser Next accounts on first OIDC login")
	flags.String("auth.oidc.displayName", auth.DefaultOIDCDisplayName, "label displayed on the SSO login button")
	flags.Bool("auth.oidc.allowLocalAuth", false, "allow local username/password login alongside OIDC")

	flags.Bool("altcha", false, "enable the self-hosted ALTCHA proof-of-work captcha on login and signup (auth.method=json)")
	flags.Int("altcha.complexity", auth.DefaultAltchaComplexity, "upper bound of the ALTCHA proof-of-work counter (higher is slower to solve)")

	// Google reCAPTCHA support was removed; the flags are kept so existing
	// scripts keep running and get a clear deprecation notice.
	const recaptchaRemoved = "Google reCAPTCHA support was removed, use --altcha instead"
	flags.String("recaptcha.host", "", "deprecated, ignored")
	flags.String("recaptcha.key", "", "deprecated, ignored")
	flags.String("recaptcha.secret", "", "deprecated, ignored")
	for _, name := range []string{"recaptcha.host", "recaptcha.key", "recaptcha.secret"} {
		if err := flags.MarkDeprecated(name, recaptchaRemoved); err != nil {
			panic(err)
		}
	}

	flags.String("branding.name", "", "replace 'File Browser Next' by this name")
	flags.String("branding.theme", "", "set the theme")
	flags.String("branding.color", "", "set the theme color")
	flags.String("branding.files", "", "path to directory with images and custom styles")
	flags.Bool("branding.disableExternal", false, "disable external links such as GitHub links")
	flags.Bool("branding.disableUsedPercentage", false, "disable used disk percentage graph")

	flags.Uint64("tus.chunkSize", settings.DefaultTusChunkSize, "the tus chunk size")
	flags.Uint16("tus.retryCount", settings.DefaultTusRetryCount, "the tus retry count")
}

func getAuthMethod(flags *pflag.FlagSet, defaults ...interface{}) (settings.AuthMethod, map[string]interface{}, error) {
	methodStr, err := flags.GetString("auth.method")
	if err != nil {
		return "", nil, err
	}
	method := settings.AuthMethod(methodStr)

	var defaultAuther map[string]interface{}
	if len(defaults) > 0 {
		if hasAuth := defaults[0]; hasAuth != true {
			for _, arg := range defaults {
				switch def := arg.(type) {
				case *settings.Settings:
					method = def.AuthMethod
				case auth.Auther:
					ms, err := json.Marshal(def)
					if err != nil {
						return "", nil, err
					}
					err = json.Unmarshal(ms, &defaultAuther)
					if err != nil {
						return "", nil, err
					}
				}
			}
		}
	}

	return method, defaultAuther, nil
}

func getProxyAuth(flags *pflag.FlagSet, defaultAuther map[string]interface{}) (auth.Auther, error) {
	header, err := flags.GetString("auth.header")
	if err != nil {
		return nil, err
	}

	if header == "" && defaultAuther != nil {
		header = defaultAuther["header"].(string)
	}

	if header == "" {
		return nil, errors.New("you must set the flag 'auth.header' for method 'proxy'")
	}

	return &auth.ProxyAuth{Header: header}, nil
}

func getNoAuth() auth.Auther {
	return &auth.NoAuth{}
}

func getJSONAuth(flags *pflag.FlagSet, defaultAuther map[string]interface{}) (auth.Auther, error) {
	existing := storedAltcha(defaultAuther)

	enabled, err := flags.GetBool("altcha")
	if err != nil {
		return nil, err
	}
	if !flags.Changed("altcha") {
		enabled = existing.Enabled()
	}
	if !enabled {
		return &auth.JSONAuth{}, nil
	}

	complexity, err := flags.GetInt("altcha.complexity")
	if err != nil {
		return nil, err
	}
	if !flags.Changed("altcha.complexity") && existing.Complexity > 0 {
		complexity = existing.Complexity
	}
	if complexity < auth.MinAltchaComplexity {
		return nil, fmt.Errorf("altcha.complexity must be at least %d", auth.MinAltchaComplexity)
	}

	secret := existing.Secret
	if secret == "" {
		if secret, err = auth.NewAltchaSecret(); err != nil {
			return nil, err
		}
	}

	return &auth.JSONAuth{Altcha: &auth.Altcha{Secret: secret, Complexity: complexity}}, nil
}

// storedAltcha extracts the ALTCHA settings of the currently stored auther so
// that "config set" keeps the secret and complexity unless told otherwise.
func storedAltcha(defaultAuther map[string]interface{}) auth.Altcha {
	var stored auth.Altcha
	raw, ok := defaultAuther["altcha"].(map[string]interface{})
	if !ok {
		return stored
	}
	if secret, ok := raw["secret"].(string); ok {
		stored.Secret = secret
	}
	if complexity, ok := raw["complexity"].(float64); ok {
		stored.Complexity = int(complexity)
	}
	return stored
}

func getHookAuth(flags *pflag.FlagSet, defaultAuther map[string]interface{}) (auth.Auther, error) {
	command, err := flags.GetString("auth.command")
	if err != nil {
		return nil, err
	}
	if command == "" {
		command = defaultAuther["command"].(string)
	}

	if command == "" {
		return nil, errors.New("you must set the flag 'auth.command' for method 'hook'")
	}

	return &auth.HookAuth{Command: command}, nil
}

func getOIDCAuth(flags *pflag.FlagSet, defaultAuther map[string]interface{}) (auth.Auther, error) {
	oidcAuth := &auth.OIDCAuth{}
	if defaultAuther != nil {
		if raw, err := json.Marshal(defaultAuther); err == nil {
			_ = json.Unmarshal(raw, oidcAuth)
		}
	}

	if v, err := flags.GetString("auth.oidc.issuer"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.issuer") || oidcAuth.IssuerURL == "" {
		oidcAuth.IssuerURL = v
	}

	if v, err := flags.GetString("auth.oidc.clientId"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.clientId") || oidcAuth.ClientID == "" {
		oidcAuth.ClientID = v
	}

	if v, err := flags.GetString("auth.oidc.clientSecret"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.clientSecret") || oidcAuth.ClientSecret == "" {
		oidcAuth.ClientSecret = v
	}

	if v, err := flags.GetString("auth.oidc.redirectUrl"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.redirectUrl") {
		oidcAuth.RedirectURL = v
	}

	if v, err := flags.GetStringSlice("auth.oidc.scopes"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.scopes") || len(oidcAuth.Scopes) == 0 {
		oidcAuth.Scopes = v
	}

	if v, err := flags.GetString("auth.oidc.usernameClaim"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.usernameClaim") || oidcAuth.UsernameClaim == "" {
		oidcAuth.UsernameClaim = v
	}

	if v, err := flags.GetString("auth.oidc.groupsClaim"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.groupsClaim") || oidcAuth.GroupsClaim == "" {
		oidcAuth.GroupsClaim = v
	}

	if v, err := flags.GetString("auth.oidc.adminGroup"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.adminGroup") {
		oidcAuth.AdminGroup = v
	}

	if v, err := flags.GetStringSlice("auth.oidc.allowedGroups"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.allowedGroups") {
		oidcAuth.AllowedGroups = v
	}

	if v, err := flags.GetBool("auth.oidc.autoCreateUser"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.autoCreateUser") {
		oidcAuth.AutoCreateUser = v
	}

	if v, err := flags.GetString("auth.oidc.displayName"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.displayName") || oidcAuth.DisplayName == "" {
		oidcAuth.DisplayName = v
	}

	if v, err := flags.GetBool("auth.oidc.allowLocalAuth"); err != nil {
		return nil, err
	} else if flags.Changed("auth.oidc.allowLocalAuth") {
		oidcAuth.AllowLocalAuth = v
	}

	if err := oidcAuth.Validate(); err != nil {
		return nil, err
	}

	return oidcAuth, nil
}

func getAuthentication(flags *pflag.FlagSet, defaults ...interface{}) (settings.AuthMethod, auth.Auther, error) {
	method, defaultAuther, err := getAuthMethod(flags, defaults...)
	if err != nil {
		return "", nil, err
	}

	var auther auth.Auther
	switch method {
	case auth.MethodProxyAuth:
		auther, err = getProxyAuth(flags, defaultAuther)
	case auth.MethodNoAuth:
		auther = getNoAuth()
	case auth.MethodJSONAuth:
		auther, err = getJSONAuth(flags, defaultAuther)
	case auth.MethodHookAuth:
		auther, err = getHookAuth(flags, defaultAuther)
	case auth.MethodOIDCAuth:
		auther, err = getOIDCAuth(flags, defaultAuther)
	default:
		return "", nil, fberrors.ErrInvalidAuthMethod
	}

	if err != nil {
		return "", nil, err
	}

	return method, auther, nil
}

func printSettings(ser *settings.Server, set *settings.Settings, auther auth.Auther) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	fmt.Fprintf(w, "Sign up:\t%t\n", set.Signup)
	fmt.Fprintf(w, "Hide Login Button:\t%t\n", set.HideLoginButton)
	fmt.Fprintf(w, "Create User Dir:\t%t\n", set.CreateUserDir)
	fmt.Fprintf(w, "Logout Page:\t%s\n", set.LogoutPage)
	fmt.Fprintf(w, "Minimum Password Length:\t%d\n", set.MinimumPasswordLength)
	fmt.Fprintf(w, "Auth Method:\t%s\n", set.AuthMethod)
	if jsonAuth, ok := auther.(*auth.JSONAuth); ok {
		fmt.Fprintf(w, "ALTCHA Captcha:\t%t\n", jsonAuth.Altcha.Enabled())
		if jsonAuth.Altcha.Enabled() {
			fmt.Fprintf(w, "ALTCHA Complexity:\t%d\n", jsonAuth.Altcha.Complexity)
		}
	}
	if oidcAuth, ok := auther.(*auth.OIDCAuth); ok {
		fmt.Fprintf(w, "OIDC Issuer:\t%s\n", oidcAuth.IssuerURL)
		fmt.Fprintf(w, "OIDC Client ID:\t%s\n", oidcAuth.ClientID)
		fmt.Fprintf(w, "OIDC Display Name:\t%s\n", oidcAuth.EffectiveDisplayName())
		fmt.Fprintf(w, "OIDC Auto-Create User:\t%t\n", oidcAuth.AutoCreateUser)
		fmt.Fprintf(w, "OIDC Admin Group:\t%s\n", oidcAuth.AdminGroup)
		fmt.Fprintf(w, "OIDC Allowed Groups:\t%s\n", strings.Join(oidcAuth.AllowedGroups, ", "))
		fmt.Fprintf(w, "OIDC Allow Local Auth:\t%t\n", oidcAuth.AllowLocalAuth)
	}
	fmt.Fprintf(w, "Shell:\t%s\t\n", strings.Join(set.Shell, " "))

	fmt.Fprintln(w, "\nBranding:")
	fmt.Fprintf(w, "\tName:\t%s\n", set.Branding.Name)
	fmt.Fprintf(w, "\tFiles override:\t%s\n", set.Branding.Files)
	fmt.Fprintf(w, "\tDisable external links:\t%t\n", set.Branding.DisableExternal)
	fmt.Fprintf(w, "\tDisable used disk percentage graph:\t%t\n", set.Branding.DisableUsedPercentage)
	fmt.Fprintf(w, "\tColor:\t%s\n", set.Branding.Color)
	fmt.Fprintf(w, "\tTheme:\t%s\n", set.Branding.Theme)

	fmt.Fprintln(w, "\nServer:")
	fmt.Fprintf(w, "\tLog:\t%s\n", ser.Log)
	fmt.Fprintf(w, "\tPort:\t%s\n", ser.Port)
	fmt.Fprintf(w, "\tBase URL:\t%s\n", ser.BaseURL)
	fmt.Fprintf(w, "\tRoot:\t%s\n", ser.Root)
	fmt.Fprintf(w, "\tSocket:\t%s\n", ser.Socket)
	fmt.Fprintf(w, "\tAddress:\t%s\n", ser.Address)
	fmt.Fprintf(w, "\tTLS Cert:\t%s\n", ser.TLSCert)
	fmt.Fprintf(w, "\tTLS Key:\t%s\n", ser.TLSKey)
	fmt.Fprintf(w, "\tToken Expiration Time:\t%s\n", ser.TokenExpirationTime)
	fmt.Fprintf(w, "\tWebAuthn RP ID:\t%s\n", ser.WebAuthnRPID)
	fmt.Fprintf(w, "\tWebAuthn Origins:\t%s\n", strings.Join(ser.WebAuthnOrigins, ", "))
	fmt.Fprintf(w, "\tExec Enabled:\t%t\n", ser.EnableExec)
	fmt.Fprintf(w, "\tThumbnails Enabled:\t%t\n", ser.EnableThumbnails)
	fmt.Fprintf(w, "\tResize Preview:\t%t\n", ser.ResizePreview)
	fmt.Fprintf(w, "\tType Detection by Header:\t%t\n", ser.TypeDetectionByHeader)
	fmt.Fprintf(w, "\tFollow External Symlinks:\t%t\n", ser.FollowExternalSymlinks)
	fmt.Fprintf(w, "\tSearch Index Enabled:\t%t\n", ser.EnableSearchIndex)
	fmt.Fprintf(w, "\tCache Folder Sizes:\t%t\n", ser.CacheFolderSizes)

	fmt.Fprintln(w, "\nTUS:")
	fmt.Fprintf(w, "\tChunk size:\t%d\n", set.Tus.ChunkSize)
	fmt.Fprintf(w, "\tRetry count:\t%d\n", set.Tus.RetryCount)

	fmt.Fprintln(w, "\nDefaults:")
	fmt.Fprintf(w, "\tScope:\t%s\n", set.Defaults.Scope)
	fmt.Fprintf(w, "\tDateFormat:\t%t\n", set.Defaults.DateFormat)
	fmt.Fprintf(w, "\tHideDotfiles:\t%t\n", set.Defaults.HideDotfiles)
	fmt.Fprintf(w, "\tLocale:\t%s\n", set.Defaults.Locale)
	fmt.Fprintf(w, "\tView mode:\t%s\n", set.Defaults.ViewMode)
	fmt.Fprintf(w, "\tSingle Click:\t%t\n", set.Defaults.SingleClick)
	fmt.Fprintf(w, "\tRedirect after Copy/Move:\t%t\n", set.Defaults.RedirectAfterCopyMove)
	fmt.Fprintf(w, "\tFile Creation Mode:\t%O\n", set.FileMode)
	fmt.Fprintf(w, "\tDirectory Creation Mode:\t%O\n", set.DirMode)
	fmt.Fprintf(w, "\tCommands:\t%s\n", strings.Join(set.Defaults.Commands, " "))
	fmt.Fprintf(w, "\tAce editor syntax highlighting theme:\t%s\n", set.Defaults.AceEditorTheme)

	fmt.Fprintf(w, "\tSorting:\n")
	fmt.Fprintf(w, "\t\tBy:\t%s\n", set.Defaults.Sorting.By)
	fmt.Fprintf(w, "\t\tAsc:\t%t\n", set.Defaults.Sorting.Asc)

	fmt.Fprintf(w, "\tPermissions:\n")
	fmt.Fprintf(w, "\t\tAdmin:\t%t\n", set.Defaults.Perm.Admin)
	fmt.Fprintf(w, "\t\tExecute:\t%t\n", set.Defaults.Perm.Execute)
	fmt.Fprintf(w, "\t\tCreate:\t%t\n", set.Defaults.Perm.Create)
	fmt.Fprintf(w, "\t\tRename:\t%t\n", set.Defaults.Perm.Rename)
	fmt.Fprintf(w, "\t\tModify:\t%t\n", set.Defaults.Perm.Modify)
	fmt.Fprintf(w, "\t\tDelete:\t%t\n", set.Defaults.Perm.Delete)
	fmt.Fprintf(w, "\t\tShare:\t%t\n", set.Defaults.Perm.Share)
	fmt.Fprintf(w, "\t\tDownload:\t%t\n", set.Defaults.Perm.Download)

	w.Flush()

	b, err := json.MarshalIndent(redactAuther(auther), "", "  ")
	if err != nil {
		return err
	}
	fmt.Printf("\nAuther configuration (raw):\n\n%s\n\n", string(b))
	return nil
}

// redactAuther hides sensitive secrets from printed configurations.
func redactAuther(auther auth.Auther) interface{} {
	switch a := auther.(type) {
	case *auth.JSONAuth:
		if !a.Altcha.Enabled() {
			return auther
		}
		shown := *a
		captcha := *a.Altcha
		captcha.Secret = "(hidden)"
		shown.Altcha = &captcha
		return shown
	case *auth.OIDCAuth:
		shown := *a
		if shown.ClientSecret != "" {
			shown.ClientSecret = "(hidden)"
		}
		return shown
	default:
		return auther
	}
}

func getSettings(flags *pflag.FlagSet, set *settings.Settings, ser *settings.Server, auther auth.Auther, all bool) (auth.Auther, error) {
	errs := []error{}
	hasAuth := false

	visit := func(flag *pflag.Flag) {
		var err error

		switch flag.Name {
		// Server flags from [addServerFlags]
		case "address":
			ser.Address, err = flags.GetString(flag.Name)
		case "log":
			ser.Log, err = flags.GetString(flag.Name)
		case "port":
			ser.Port, err = flags.GetString(flag.Name)
		case "cert":
			ser.TLSCert, err = flags.GetString(flag.Name)
		case "key":
			ser.TLSKey, err = flags.GetString(flag.Name)
		case "root":
			ser.Root, err = flags.GetString(flag.Name)
		case "socket":
			ser.Socket, err = flags.GetString(flag.Name)
		case "baseURL":
			ser.BaseURL, err = flags.GetString(flag.Name)
		case "tokenExpirationTime":
			ser.TokenExpirationTime, err = flags.GetString(flag.Name)
		case "webAuthnRPID":
			ser.WebAuthnRPID, err = flags.GetString(flag.Name)
		case "webAuthnOrigins":
			ser.WebAuthnOrigins, err = flags.GetStringSlice(flag.Name)
		case "disableThumbnails":
			ser.EnableThumbnails, err = flags.GetBool(flag.Name)
			ser.EnableThumbnails = !ser.EnableThumbnails
		case "disablePreviewResize":
			ser.ResizePreview, err = flags.GetBool(flag.Name)
			ser.ResizePreview = !ser.ResizePreview
		case "disableExec":
			ser.EnableExec, err = flags.GetBool(flag.Name)
			ser.EnableExec = !ser.EnableExec
		case "disableTypeDetectionByHeader":
			ser.TypeDetectionByHeader, err = flags.GetBool(flag.Name)
			ser.TypeDetectionByHeader = !ser.TypeDetectionByHeader
		case "disableImageResolutionCalc":
			ser.ImageResolutionCal, err = flags.GetBool(flag.Name)
			ser.ImageResolutionCal = !ser.ImageResolutionCal
		case "followExternalSymlinks":
			ser.FollowExternalSymlinks, err = flags.GetBool(flag.Name)
		case "enableSearchIndex":
			ser.EnableSearchIndex, err = flags.GetBool(flag.Name)
		case "cacheFolderSizes":
			ser.CacheFolderSizes, err = flags.GetBool(flag.Name)

		// Settings flags from [addConfigFlags]
		case "signup":
			set.Signup, err = flags.GetBool(flag.Name)
		case "hideLoginButton":
			set.HideLoginButton, err = flags.GetBool(flag.Name)
		case "createUserDir":
			set.CreateUserDir, err = flags.GetBool(flag.Name)
		case "minimumPasswordLength":
			set.MinimumPasswordLength, err = flags.GetUint(flag.Name)
		case "shell":
			var shell string
			shell, err = flags.GetString(flag.Name)
			if err == nil {
				set.Shell = convertCmdStrToCmdArray(shell)
			}
		case "fileMode":
			set.FileMode, err = getAndParseFileMode(flags, flag.Name)
		case "dirMode":
			set.DirMode, err = getAndParseFileMode(flags, flag.Name)
		case "auth.method":
			hasAuth = true
		case "auth.logoutPage":
			set.LogoutPage, err = flags.GetString(flag.Name)
		case "branding.name":
			set.Branding.Name, err = flags.GetString(flag.Name)
		case "branding.theme":
			set.Branding.Theme, err = flags.GetString(flag.Name)
		case "branding.color":
			set.Branding.Color, err = flags.GetString(flag.Name)
		case "branding.files":
			set.Branding.Files, err = flags.GetString(flag.Name)
		case "branding.disableExternal":
			set.Branding.DisableExternal, err = flags.GetBool(flag.Name)
		case "branding.disableUsedPercentage":
			set.Branding.DisableUsedPercentage, err = flags.GetBool(flag.Name)
		case "tus.chunkSize":
			set.Tus.ChunkSize, err = flags.GetUint64(flag.Name)
		case "tus.retryCount":
			set.Tus.RetryCount, err = flags.GetUint16(flag.Name)
		}

		if err != nil {
			errs = append(errs, err)
		}
	}

	if all {
		flags.VisitAll(visit)
	} else {
		flags.Visit(visit)
	}

	err := errors.Join(errs...)
	if err != nil {
		return nil, err
	}

	err = getUserDefaults(flags, &set.Defaults, all)
	if err != nil {
		return nil, err
	}

	if all {
		set.AuthMethod, auther, err = getAuthentication(flags)
		if err != nil {
			return nil, err
		}
	} else {
		set.AuthMethod, auther, err = getAuthentication(flags, hasAuth, set, auther)
		if err != nil {
			return nil, err
		}
	}

	return auther, nil
}
