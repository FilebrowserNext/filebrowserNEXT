# Authentication

There are three possible authentication methods. Each one of them has its own capabilities and specification. Adding another authentication method is described in [Building File Browser](contributing.md#authentication-provider).

## JSON Auth (default)

We call it JSON Authentication but it is just the default authentication method and the one that is provided by default if you don't make any changes. It is set by default, but if you've made changes before you can revert to using JSON auth:

```sh
filebrowser config set --auth.method=json
```

This method can also be protected by a **self-hosted captcha** during login and signup, based on [ALTCHA](https://altcha.org/) (MIT license). It is **disabled by default**.

```sh
filebrowser config set --auth.method=json --altcha
```

- The browser solves a small SHA-256 proof of work in a background worker. There is no image puzzle to read and nothing to transcribe, which keeps the form accessible.
- Challenges are created and verified by File Browser Next itself. The widget and its worker are served from your instance, so no third-party service is contacted and no cookie is set.
- Each solution is valid once and only until the challenge expires (10 minutes). A signing secret is generated automatically when the captcha is enabled; `config cat` hides it.

!!! warning "HTTPS required"
    The widget relies on the browser cryptography API (`crypto.subtle`), which browsers only provide in a **secure context**: a page served over HTTPS, or opened on `localhost` / `127.0.0.1`. On plain HTTP, for example `http://192.168.1.10:8080` on a local network, the widget shows *"Secure context (HTTPS) required"*, no challenge can be solved and **every login is refused**.

    Enable the captcha only on instances exposed to the internet behind HTTPS (directly or through a reverse proxy). On a private instance reached over HTTP it brings nothing, since bots cannot reach it: leave it disabled. If you enabled it by mistake, run `filebrowser config set --altcha=false` while the server is stopped.

**When to enable it**

| Instance | Access | Captcha |
|---|---|---|
| Public, exposed to the internet | HTTPS (domain, reverse proxy) | Recommended |
| Private, local network only | HTTP by IP address | Leave disabled (it would block logins) |
| Local test | `http://localhost` | Works, useful to try it out |

The setting is stored in the database, so `filebrowser config set` must run while the server is stopped. With Docker, stop the container and run the command in a temporary container that reuses its volumes:

```sh
docker stop filebrowser
docker run --rm --volumes-from filebrowser --entrypoint filebrowser \
  ghcr.io/filebrowsernext/filebrowsernext:latest config set --altcha --config /config/settings.json
docker start filebrowser
```

The difficulty can be tuned with `--altcha.complexity` (default `100000`, minimum `1000`). Higher values take longer to solve: the default takes well under a second on a current device.

```sh
filebrowser config set --altcha.complexity 200000
```

To disable the captcha again:

```sh
filebrowser config set --altcha=false
```

### Migrating from Google reCAPTCHA

Google reCAPTCHA support has been removed. It loaded a Google script on every login page, which the Content-Security-Policy of File Browser Next blocks. The `--recaptcha.*` flags are still accepted for compatibility, but they print a deprecation notice and have no effect. If your database still holds reCAPTCHA settings, the server logs a warning at startup. Run `filebrowser config set --altcha` to switch to the self-hosted captcha; this also removes the old settings.

## Multi-factor authentication

File Browser Next supports two optional second factors for every account:

- **TOTP**: a six-digit code from a compatible authenticator application;
- **Passkeys**: a WebAuthn credential stored by a browser, device, security key, or password manager.

After a password has been accepted, an account with at least one configured factor must complete TOTP or passkey verification before a session token is issued. Both factors can be enabled on the same account so that people may choose either method at login.

### Configure passkeys

Passkeys require a stable, HTTPS public origin. Configure the relying-party ID and every public origin that is allowed to use the passkeys. Do not use an internal address or a wildcard.

```sh
filebrowser config set \
  --webAuthnRPID files.example.org \
  --webAuthnOrigins https://files.example.org
```

The relying-party ID is the public hostname without scheme or port. Each origin includes its scheme and, when applicable, port. If a reverse proxy terminates TLS, use the browser-visible HTTPS address, not the proxy's internal upstream address.

The passkey controls remain unavailable until both values are configured. Changing either value makes previously registered passkeys unavailable for the old origin, so plan origin changes carefully.

### Enroll and use a factor

1. Sign in normally and open **Settings → Profile**.
2. Enter the current password under **Multi-factor authentication**.
3. For TOTP, select **Set up authenticator app**, scan the displayed QR code or copy its setup URI into an authenticator application, then confirm its six-digit code.
4. For a passkey, select **Add a passkey** and complete the browser or security-key prompt.

At the next sign-in, the application asks for an available factor after the password. Removing the final factor restores password-only sign-in. Keep a separate recovery path under your own administration before requiring MFA for critical accounts.

### Security properties

TOTP secrets and WebAuthn credential records are encrypted before they are stored in the database, using key material derived from the instance key. Back up the database and instance configuration together: changing the instance key without migrating these records prevents their decryption. Authentication ceremonies expire after five minutes, passkeys require user verification, and login attempts share the existing rate limit.

## Proxy Header

If you have a reverse proxy you want to use to login your users, you do it via our `proxy` authentication method. To configure this method, your proxy must send an HTTP header containing the username of the logged in user:

```sh
filebrowser config set --auth.method=proxy --auth.header=X-My-Header
```

Where `X-My-Header` is the HTTP header provided by your proxy with the username.

> [!WARNING]
> 
> File Browser will blindly trust the provided header. If the proxy can be bypassed, an attacker could simply attach the header and get admin access. Please ensure that File Browser is not accessible from untrusted networks, and that the proxy is correctly configured to strip/overwrite the header from client requests.

## Hook Authentication

The Hook Authentication method in FileBrowser allows developers to delegate user authentication to an external script or program. Instead of validating credentials internally, FileBrowser sends the username and password to a custom command defined by the administrator. This command receives the credentials through environment variables and returns key‑value pairs indicating whether the user should be authenticated, blocked, or passed through.

The hook’s output controls user permissions, scope, locale, and other attributes, making it a powerful and extensible authentication mechanism.

> [!WARNING]
>
> The submitted username and password are attacker-controlled and are handed to your hook command as the `USERNAME` and `PASSWORD` environment variables. File Browser runs the command directly, without a shell, so the values themselves are inert. However, your script must treat them as untrusted: always quote them (`"$USERNAME"`, `"$PASSWORD"`) and never pass them unquoted to a shell, `eval`, `bash -c`, command substitution, or backticks. A hook script that shell-evaluates these values turns any login request into remote code execution.

For example, the following code delegates filebrowser authentication to a PowerShell script on Windows. You can configure any command (for example, a script in Python, Node.js, etc.).

```sh
filebrowser config set --auth.method=hook --auth.command="powershell.exe -File C:\route\to\your\script\auth.ps1"
```

This is the code for the auth.ps1 script

```sh
param()

# Get FileBrowser credentials from environment variables
$username = $env:USERNAME
$password = $env:PASSWORD

# Users dictionary (for testing purposes only)
$users = @{
    "admin" = "kideW48v7-SdE*"
    "test"  = "2sDd3-etrytñK"
}

# Check if the user exists in the dictionary and verify the password
if ($users.ContainsKey($username) -and $users[$username] -eq $password) {

    # Successful authentication
    Write-Output "hook.action=auth"        # Hook action (in this case, "auth", is required for successful authentication)

    Write-Output "user.perm.admin=true"    # Set admin role (all permissions)
    #You can also define specific permissions like this:
    Write-Output "user.perm.execute=true"
    Write-Output "user.perm.create=true"
    Write-Output "user.perm.rename=true"
    Write-Output "user.perm.modify=true"
    Write-Output "user.perm.delete=true"
    Write-Output "user.perm.share=true"
    Write-Output "user.perm.download=true"

    Write-Output "user.locale=es"          # Set language
    Write-Output "user.viewMode=list"      # Set view mode
    Write-Output "user.scope=/"            # Set FileBrowser scope
    Write-Output "user.singleClick=true"   # Set single click user configuration
    Write-Output "user.hideDotfiles=false" # Set hide dot files user configuration

    #Set other configuration
} else {
    # Block authentication
    Write-Output "hook.action=block"
}
```

### Hook Output Format

A hook authentication script must output a series of key–value pairs, one per line, using the format:

```
key=value
```

FileBrowser reads these lines and applies the corresponding authentication action and user configuration.

#### Required Fields

The hook must output one of the following actions:

| Key    | Description |
|--------|------------ |
| hook.action=auth | Authenticates the user. FileBrowser will create or update the user if needed. |
| hook.action=block | Rejects authentication. The login attempt fails. |
| hook.action=pass | Delegates authentication to FileBrowser’s internal password validation. |

For most custom authentication flows, auth or block are used.

Example of a successful authentication:

```sh
hook.action=auth
```

#### Optional User Fields

When `hook.action=auth` is returned, the hook may also define additional user attributes. These fields override FileBrowser defaults and allow full customization of the authenticated user.

1. Permissions
```
user.perm.admin=true
user.perm.execute=true
user.perm.create=true
user.perm.rename=true
user.perm.modify=true
user.perm.delete=true
user.perm.share=true
user.perm.download=true
```
> Setting user.perm.admin=true automatically enables all permissions.

2. User Interface and Behavior
```
user.locale=es
user.viewMode=list
user.singleClick=true
user.hideDotfiles=false
```

3. User Scope
```
user.scope=/
```

## No Authentication

We also provide a no authentication mechanism for users that want to use File Browser privately such in a home network. By setting this authentication method, the user with **id 1** will be used as the default users. Creating more users won't have any effect.

```sh
filebrowser config set --auth.method=noauth
```

## API Tokens

Long-lived API tokens allow automation scripts and WebDAV clients to authenticate without sharing a session JWT or account password.

- **Create from the web UI**: open **Settings → Profile → API Tokens**. Choose a name, one or more scopes (`read`, `write`, `admin` for administrators only), and an optional expiration in days (`0` means no expiration). The plaintext token (`fbn_...`) is displayed **only once**.
- **Use with the REST API**: pass `Authorization: Bearer fbn_...`.
  - `read`: allows `GET`, `HEAD`, `OPTIONS` (and `PROPFIND` on WebDAV).
  - `write`: allows read and write operations.
  - `admin`: required for administrator endpoints (in addition to the user's `admin` permission).
- **Security rules**: only the SHA-256 hash is stored in BoltDB. API tokens cannot create, list, or revoke other API tokens (a regular session JWT is required). Deleting a user or revoking a token invalidates it immediately.

### Manage API Tokens from the CLI

Stop the server before running CLI commands against the BoltDB database:

```sh
# List tokens for a user
filebrowser tokens ls -u alice

# Create a token (default scopes: read,write)
filebrowser tokens create -u alice -n "WebDAV laptop" --scopes read,write --expires-in-days 90

# Revoke a token by ID
filebrowser tokens rm <token-id>
```

## WebDAV

File Browser Next exposes a native WebDAV endpoint at `/dav/` so you can mount your scoped directory directly from Linux, macOS, Windows, iOS, or Android clients.

- **Endpoint**: `https://files.example.org/dav/`
- **Authentication**:
  - `Authorization: Bearer fbn_...` (API token), or
  - HTTP Basic Auth with your username and an API token as the password (**required** for accounts with TOTP or passkeys enabled), or
  - HTTP Basic Auth with your username and password (only for JSON auth accounts without MFA).
- **Authorization**: every operation enforces the user's filesystem scope, permissions (`create`, `modify`, `delete`, `rename`, `download`), access rules, and API token scopes. Hidden files and rule-denied paths are excluded from `PROPFIND` listings.
- **Rate limiting**: failed authentication attempts are limited to 10 per IP per 5-minute window (`HTTP 429`). Successful requests do not count against this limit.
- **Note**: use HTTPS when exposing WebDAV outside a trusted local network.

## OpenID Connect (OIDC / SSO)

File Browser Next supports OpenID Connect (`--auth.method=oidc`) with Authentik, Authelia, Keycloak, and any standard OIDC provider.

- **Default state**: disabled (opt-in via `config init` or `config set`).
- **Security**: uses Authorization Code flow with PKCE (`S256`), `HttpOnly` `SameSite=Lax` state cookie, ID token `nonce` verification, and single-use exchange tickets (`POST /api/auth/oidc/exchange`) so session JWTs never appear in URLs or logs.
- **Callback URL**: register `https://<your-domain><baseURL>/api/auth/oidc/callback` in your identity provider and set `--auth.oidc.redirectUrl` explicitly when running behind a reverse proxy.
- **Prerequisites**: HTTPS is recommended whenever exposed outside a trusted local network.

```sh
filebrowser config set \
  --auth.method=oidc \
  --auth.oidc.issuer="https://auth.example.org/application/o/filebrowser/" \
  --auth.oidc.clientId="filebrowser-next" \
  --auth.oidc.clientSecret="your-client-secret" \
  --auth.oidc.redirectUrl="https://files.example.org/api/auth/oidc/callback" \
  --auth.oidc.displayName="Authentik" \
  --auth.oidc.adminGroup="filebrowser-admins" \
  --auth.oidc.allowedGroups="filebrowser-admins,filebrowser-users" \
  --auth.oidc.autoCreateUser=true \
  --auth.oidc.allowLocalAuth=false
```

- `clientSecret` is automatically redacted as `(hidden)` in `filebrowser config cat` output.
- When `--auth.oidc.autoCreateUser=true`, new accounts are created with a locked random password and `Execute` disabled.
- When `--auth.oidc.adminGroup` is set, admin privileges are synchronized on each login based on group membership.

## Real-Time Search Index & Cached Folder Sizes

Both features are opt-in (disabled by default) so existing instances and large NFS/SMB mounts are unaffected:

- `--enableSearchIndex` (`FB_ENABLE_SEARCH_INDEX=true`): maintains an in-memory index updated incrementally via `fsnotify` for fast `/api/search` queries while enforcing user scopes, access rules, and `hideDotfiles`.
- `--cacheFolderSizes` (`FB_CACHE_FOLDER_SIZES=true`): computes and caches recursive directory sizes in memory and displays them in directory listings and search results. Note that cached folder sizes reflect the on-disk recursive size of each directory.
