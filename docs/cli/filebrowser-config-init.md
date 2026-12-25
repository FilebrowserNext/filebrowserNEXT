# filebrowser config init

Initialize a new database

## Synopsis

Initialize a new database to use with File Browser Next. All of
this options can be changed in the future with the command
'filebrowser config set'. The user related flags apply
to the defaults when creating new users and you don't
override the options.

```
filebrowser config init [flags]
```

## Options

```
      --aceEditorTheme string             ace editor's syntax highlighting theme for users
  -a, --address string                    address to listen on (default "127.0.0.1")
      --altcha                            enable the self-hosted ALTCHA proof-of-work captcha on login and signup (auth.method=json)
      --altcha.complexity int             upper bound of the ALTCHA proof-of-work counter (higher is slower to solve) (default 100000)
      --auth.command string               command for auth.method=hook
      --auth.header string                HTTP header for auth.method=proxy
      --auth.logoutPage string            url of custom logout page
      --auth.method string                authentication type (json, proxy, hook, oidc, noauth) (default "json")
      --auth.oidc.adminGroup string       OIDC group name that grants admin privileges
      --auth.oidc.allowLocalAuth          allow local username/password login alongside OIDC
      --auth.oidc.allowedGroups strings   OIDC groups allowed to sign in (empty allows all)
      --auth.oidc.autoCreateUser          automatically provision File Browser Next accounts on first OIDC login
      --auth.oidc.clientId string         OIDC client ID for auth.method=oidc
      --auth.oidc.clientSecret string     OIDC client secret for auth.method=oidc
      --auth.oidc.displayName string      label displayed on the SSO login button (default "SSO")
      --auth.oidc.groupsClaim string      OIDC claim containing user groups (default "groups")
      --auth.oidc.issuer string           OIDC issuer URL for auth.method=oidc
      --auth.oidc.redirectUrl string      OIDC callback redirect URL (defaults to <origin><baseURL>/api/auth/oidc/callback)
      --auth.oidc.scopes strings          OIDC scopes to request (default [openid,profile,email])
      --auth.oidc.usernameClaim string    OIDC claim used as username (default "preferred_username")
  -b, --baseURL string                    base url
      --branding.color string             set the theme color
      --branding.disableExternal          disable external links such as GitHub links
      --branding.disableUsedPercentage    disable used disk percentage graph
      --branding.files string             path to directory with images and custom styles
      --branding.name string              replace 'File Browser Next' by this name
      --branding.theme string             set the theme
      --cacheFolderSizes                  enable cached recursive folder sizes in listings and search results
  -t, --cert string                       tls certificate
      --commands strings                  a list of the commands a user can execute
      --createUserDir                     generate user's home directory automatically
      --dateFormat                        use date format (true for absolute time, false for relative)
      --dirMode string                    mode bits that new directories are created with (default "0o750")
      --disableExec                       disables Command Runner feature (default true)
      --disableImageResolutionCalc        disables image resolution calculation by reading image files
      --disablePreviewResize              disable resize of image previews
      --disableThumbnails                 disable image thumbnails
      --disableTypeDetectionByHeader      disables type detection by reading file headers
      --enableSearchIndex                 enable real-time in-memory search index (fsnotify)
      --fileMode string                   mode bits that new files are created with (default "0o640")
      --followExternalSymlinks            follow symlinks whose target is outside the user scope (unsafe)
  -h, --help                              help for init
      --hideDotfiles                      hide dotfiles in file listings
      --hideLoginButton                   hide login button from public pages
  -k, --key string                        tls key
      --locale string                     locale for users (default "en")
      --lockPassword                      lock password
  -l, --log string                        log output (default "stdout")
      --minimumPasswordLength uint        minimum password length for new users (default 12)
      --perm.admin                        admin perm for users
      --perm.create                       create perm for users (default true)
      --perm.delete                       delete perm for users (default true)
      --perm.download                     download perm for users (default true)
      --perm.execute                      execute perm for users (default true)
      --perm.modify                       modify perm for users (default true)
      --perm.rename                       rename perm for users (default true)
      --perm.share                        share perm for users (default true)
  -p, --port string                       port to listen on (default "8080")
      --redirectAfterCopyMove             redirect to destination after copy/move
  -r, --root string                       root to prepend to relative paths (default ".")
      --scope string                      scope for users (default ".")
      --shell string                      shell command to which other commands should be appended
  -s, --signup                            allow users to signup
      --singleClick                       use single clicks only
      --socket string                     socket to listen to (cannot be used with address, port, cert nor key flags)
      --sorting.asc                       sorting by ascending order
      --sorting.by string                 sorting mode (name, size or modified) (default "name")
      --tokenExpirationTime string        user session timeout (default "2h")
      --tus.chunkSize uint                the tus chunk size (default 10485760)
      --tus.retryCount uint16             the tus retry count (default 5)
      --viewMode string                   view mode for users (default "list")
      --webAuthnOrigins strings           allowed passkey origins, for example https://files.example.org
      --webAuthnRPID string               passkey relying party ID, for example files.example.org
```

## Options inherited from parent commands

```
  -c, --config string     config file path
  -d, --database string   database path (default "./filebrowser.db")
```

## See Also

* [filebrowser config](filebrowser-config.md)	 - Configuration management utility

