<p align="center">
  <img src="./frontend/public/img/logo.svg" width="120" height="120" alt="File Browser Next Logo"/>
</p>

<h1 align="center">File Browser Next</h1>

<p align="center">
  <b>A modern, secure, next-generation web-based file manager.</b>
</p>

<p align="center">
  <a href="https://filebrowsernext.github.io/filebrowserNEXT/"><img src="https://img.shields.io/badge/Documentation-GitHub_Pages-blue" alt="Documentation"/></a>
  <a href="https://github.com/FilebrowserNext/filebrowserNEXT/releases/latest"><img src="https://img.shields.io/badge/Release-v3.0.9--next-brightgreen" alt="Latest Release"/></a>
  <a href="https://github.com/orgs/FilebrowserNext/packages/container/package/filebrowsernext"><img src="https://img.shields.io/badge/Docker-GHCR-blue?logo=docker&logoColor=white" alt="Docker GHCR"/></a>
  <a href="https://github.com/FilebrowserNext/get"><img src="https://img.shields.io/badge/Install-get.sh-blueviolet" alt="Installer Script"/></a>
  <a href="https://github.com/FilebrowserNext/homebrew-tap"><img src="https://img.shields.io/badge/Homebrew-Tap-orange?logo=homebrew&logoColor=white" alt="Homebrew Tap"/></a>
  <a href="#security-resolutions"><img src="https://img.shields.io/badge/Security-Hardened-success" alt="Security Hardened"/></a>
  <a href="#modern-ui--experience"><img src="https://img.shields.io/badge/UI-Modernized-indigo" alt="UI Modernized"/></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Anti--Capitalist_1.4-red.svg" alt="License"/></a>
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/FilebrowserNext/.github/main/profile/demo.gif" width="700" alt="File Browser Next Live Demo" style="border-radius: 10px; box-shadow: 0 12px 30px rgba(0,0,0,0.25);" />
</p>

---

**File Browser Next** is an actively maintained, modernized continuation of the original File Browser project. It provides a sleek file managing interface within a specified directory, allowing you to upload, delete, preview, and edit your files from any browser on desktop or mobile.

**Official Documentation & Live Showcase:** [filebrowsernext.github.io/filebrowserNEXT](https://filebrowsernext.github.io/filebrowserNEXT/)

---

## Security Resolutions

File Browser Next specifically resolves the critical security architecture issues previously documented in upstream File Browser:

### 1. Session & JWT Revocation ([#5216](https://github.com/filebrowser/filebrowser/issues/5216) — Resolved)
- **Persistent Server-Side Revocation Store**: Implemented a dedicated BoltDB-backed revocation store with in-memory fast-lookup caching and automatic expired token cleanup.
- **Dedicated Logout Endpoint (`POST /api/logout`)**: Calling logout instantly revokes the JWT server-side via its cryptographic `jti` and clears client authentication cookies.
- **Targeted Session Invalidation**: Every user account tracks an `UpdatedAt` timestamp. Only security-sensitive changes (password, permissions, username, scope, rules) invalidate existing sessions. Cosmetic preference updates (language, view mode, theme) no longer disconnect the user.
- **Single-Use Token Renewal**: When renewing an active session token, the previous token (`jti`) is immediately revoked, preventing token replay attacks.
- **Strict Error Handling**: Tokens referencing deleted users or invalid states now properly return `401 Unauthorized` instead of internal server errors.

### 2. Command Runner & Execution Hardening ([#5199](https://github.com/filebrowser/filebrowser/issues/5199) — Resolved)
- **Strict Working Directory Confinement**: Execution working directories are strictly confined within the user's isolated scope using canonical path traversal checks (`filepath.Rel`). Commands can never escape their designated filesystem boundary.
- **Shell Metacharacter Sanitization**: Non-admin executions strictly prohibit shell injection primitives (`;`, `&`, `|`, `` ` ``, `$`, `\n`, `>`, `<`) via `runner.HasDangerousShellMetachars()`.
- **Safe Direct Binary Execution**: Non-admin commands execute binaries directly without passing strings through an unconstrained shell interpreter.

### 3. Authentication Usability Bugs (Resolved)
- **Case-Insensitive Login**: Username lookup at login is now case-insensitive. Typing `Admin` or `ADMIN` correctly authenticates as `admin`, matching the behavior users expect.
- **No Spurious Logouts on Preference Save**: In the original codebase, saving any user preference (language, view mode, etc.) updated `UpdatedAt` and silently invalidated the active session, forcing a re-login. This is now fixed.

### 4. Brute Force Protection with Reverse-Proxy Awareness (New)
- **Login Rate Limiting**: `POST /api/login` is limited to 10 attempts per IP per 5-minute window. Exceeding the limit returns `HTTP 429 Too Many Requests`. Legitimate users connecting normally are never affected.
- **Share Password Rate Limiting**: Password attempts on protected public shares are limited to 10 per IP per share per 5-minute window.
- **Secure Proxy-Aware IP Detection**: The real client IP is resolved correctly whether the app is exposed directly or placed behind a reverse proxy (Cloudflare, Caddy, Nginx, Pangolin, etc.). Proxy headers (`CF-Connecting-IP`, `X-Real-IP`, `X-Forwarded-For`) are trusted **only when the direct TCP connection comes from a private or loopback address** (i.e. from a local proxy). When the app is accessed directly from the internet, these headers are ignored entirely — a public client cannot forge a fake IP to bypass rate limiting.

### 5. Hardened HTTP Security Headers (New)
All API and page responses now include the following headers in addition to `Content-Security-Policy`:
- `X-Frame-Options: DENY` — prevents clickjacking by blocking the app from being embedded in an `<iframe>` on a third-party page.
- `X-Content-Type-Options: nosniff` — prevents browsers from MIME-sniffing responses away from the declared content type.
- `Referrer-Policy: strict-origin-when-cross-origin` — limits referrer information sent to third-party sites.
- `Permissions-Policy: camera=(), microphone=(), geolocation=()` — explicitly disables browser APIs that a file manager has no need for.

### 6. Multi-Factor & Passwordless Authentication (New in v3.0.1)
- **Time-Based One-Time Passwords (TOTP)**: Built-in 2FA support compatible with Google Authenticator, Bitwarden, Aegis, and 1Password (RFC 6238). TOTP secrets are encrypted at rest with authenticated AES-GCM.
- **WebAuthn / FIDO2 Passkeys**: Phishing-resistant, passwordless authentication using biometric sensors (Touch ID, Face ID, Windows Hello) and hardware security keys (YubiKey). Enforces explicit relying-party origin bindings and user verification.

### 7. Self-Hosted ALTCHA Captcha (New in v3.0.2)
- **Privacy-First Bot Protection**: Login and self-registration can be protected by [ALTCHA](https://altcha.org/), an open-source (MIT) proof-of-work captcha. The browser solves a small SHA-256 challenge in a background worker: no image puzzle, no tracking, no cookie.
- **Fully Self-Hosted**: Challenges are created and verified by the server itself, and the widget is served from your instance. No request ever leaves for a third-party service, and the default Content-Security-Policy stays intact.
- **Replay-Proof**: Each solution is HMAC-signed, valid only once and expires after 10 minutes.
- **Replaces Google reCAPTCHA**: Enable it with `filebrowser config set --altcha` (difficulty via `--altcha.complexity`). See the [authentication guide](docs/authentication.md) for details and migration.

> **Disabled by default, HTTPS only.** The captcha is off until you enable it. It needs a secure context: the instance must be served over **HTTPS** (or opened on `localhost`). Over plain HTTP, for example `http://192.168.x.x:8080` on a local network, browsers block the cryptography the widget relies on, it shows *"Secure context (HTTPS) required"* and **nobody can log in**. Enable it only on instances exposed to the internet behind HTTPS; on a private instance reached over HTTP it brings nothing, so leave it disabled.

### 8. Scoped API Tokens & Native WebDAV
- **Long-Lived API Tokens**: Create scoped (`read`, `write`, `admin`) `fbn_` tokens from **Settings → Profile → API Tokens** or the CLI (`filebrowser tokens ls|create|rm`). Only the SHA-256 hash is stored in BoltDB; tokens cannot create or revoke other tokens.
- **Native WebDAV (`/dav/`)**: Mount your directory directly from desktop or mobile clients using Bearer or Basic Auth. Accounts with MFA enabled must use an API token instead of their password. Scope, permissions, access rules, and failed-auth rate limiting are enforced on every request. See the [authentication guide](docs/authentication.md) for details.

### 9. OpenID Connect (OIDC / SSO) & Real-Time Indexed Search
- **OIDC / SSO Authentication (`--auth.method=oidc`)**: Compatible with Authentik, Authelia, Keycloak, and standard OpenID Connect providers using PKCE (`S256`), `HttpOnly` state cookies, `nonce` verification, single-use exchange tickets, optional auto-provisioning, and admin/allowed group mapping. Disabled by default (opt-in); HTTPS recommended outside trusted local networks. See the [authentication guide](docs/authentication.md).
- **Real-Time Indexed Search & Cached Folder Sizes**: Opt-in `--enableSearchIndex` (`FB_ENABLE_SEARCH_INDEX`) maintains an incremental `fsnotify` in-memory search index respecting user scopes and access rules; `--cacheFolderSizes` (`FB_CACHE_FOLDER_SIZES`) caches recursive folder sizes in directory listings and search results. Both are disabled by default so large NFS/SMB mounts are unaffected. See the [deployment guide](docs/deployment.md).

### 10. Multiple Sources (New in v3.0.9)
- **Extra folders, same file manager**: Show directories from anywhere on the server (media library, archive disk, NAS mount) at the top of a user's files, optionally read-only.
- **Declared by the operator only**: `filebrowser sources add Media /srv/media`, then grant it in the user settings or with `filebrowser users update alice --sources Media`.
- **Same protections**: Access rules apply per path, sharing the top of your files never includes a source, and it works over WebDAV. Existing installations are unchanged until a source is declared. See [Multiple sources](docs/sources.md).

---


## Modern UI & Experience

File Browser Next features a complete visual redesign:
- **Modern Design System**: Refreshed color tokens featuring an elegant indigo/slate theme, soft multi-layer box shadows, and 8px/12px/16px rounded borders.
- **Glassmorphic Elements**: Modern blur backdrops (`backdrop-filter: blur(16px)`) on top navigation bars, action bars, modals, and file selection docks.
- **Redesigned Login Page**: Card layout with ambient mesh gradients, improved form controls, and responsive styling.
- **New Logo & Identity**: A sleek vector emblem with vibrant indigo-to-cyan gradients.
- **Responsive File Views**: Polished grid cards, clean list rows, smooth hover elevations, and modern multi-selection pill docks.

---

## Getting Started

### Quick Install (Linux & macOS)

Run the automated install script:

```bash
curl -fsSL https://raw.githubusercontent.com/FilebrowserNext/get/main/get.sh | bash
```

Once installed, start the server:

```bash
filebrowser -r /path/to/your/files
```

Access the web interface at `http://127.0.0.1:8080`.

### Quick Install (Windows)

Run PowerShell:

```powershell
iwr -useb https://raw.githubusercontent.com/FilebrowserNext/get/main/get.ps1 | iex
```

The installer verifies the download against the `checksums.txt` published with the release. Run as Administrator to install system-wide in `C:\Program Files\File Browser Next\`; as a standard user it installs in `%LOCALAPPDATA%\Programs\File Browser Next\`.

Once installed, launch from any terminal:

```powershell
filebrowser -r C:\path\to\your\files
```

### Homebrew (macOS & Linux)

```bash
brew install FilebrowserNext/tap/filebrowser
```

*(If using `brew tap`, run `brew trust filebrowsernext/tap` first).*

### Running with Docker

File Browser Next runs as an ultra-lightweight standalone container (approx. 26 MB) with native multi-architecture support (`linux/amd64` and `linux/arm64` for Raspberry Pi, Apple Silicon, and ARM servers). Docker automatically pulls the correct image for your host architecture.

#### Set permission for the vault

```bash
$ sudo chown 1000:1000 /path/to/your/files /path/to/database
```

#### Docker Compose (Recommended)

```yaml
services:
  filebrowser:
    image: ghcr.io/filebrowsernext/filebrowsernext:latest
    container_name: filebrowser
    restart: unless-stopped
    ports:
      - "8080:80"
    volumes:
      - /path/to/your/files:/srv
      - /path/to/database:/database
```

Start the service:
```bash
docker compose up -d
```

#### Docker Run (Single Command)

```bash
docker run -d \
  --name filebrowser \
  --restart unless-stopped \
  -p 8080:80 \
  -v /path/to/your/files:/srv \
  -v /path/to/database:/database \
  ghcr.io/filebrowsernext/filebrowsernext:latest

```

#### Administrator password

The administrator password will be set automatically.
```bash
docker logs filebrowser 2>&1 | grep password
```

### Running in the Background

#### Linux & macOS (Nohup)

```bash
nohup filebrowser -r /path/to/your/files > filebrowser.log 2>&1 &
```
Stop with: `pkill filebrowser`

#### Linux Service (Systemd)

```bash
sudo tee /etc/systemd/system/filebrowser.service > /dev/null <<EOF
[Unit]
Description=File Browser Next
After=network.target

[Service]
ExecStart=/usr/local/bin/filebrowser -r /path/to/your/files
Restart=on-failure
User=nobody

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload && sudo systemctl enable --now filebrowser
```

#### Windows (PowerShell)

```powershell
Start-Process filebrowser -ArgumentList "-r C:\path\to\your\files" -WindowStyle Hidden
```
Stop with: `Stop-Process -Name filebrowser`


### Building from Source

**Requirements:**
- Go 1.23+
- Node.js 20+ & pnpm

```bash
# 1. Build the Frontend
cd frontend
pnpm install
pnpm run build
cd ..

# 2. Build the Go Binary (embeds frontend)
go build -o filebrowser .
```

---

## Documentation

- General documentation on installation and configuration can be found in the [`docs`](docs) directory.
- Upcoming features and milestone status are tracked in the [Roadmap](docs/roadmap.md).
- For development guidelines, see [CONTRIBUTING.md](CONTRIBUTING.md).

---

## Contributors

Thank you to everyone who contributes to File Browser Next.

<table>
  <tbody>
    <tr>
      <td align="center" valign="top" width="140">
        <a href="https://github.com/AnARCHIS12">
          <img src="docs/static/contributors/anarchis12.png" width="80" height="80" alt="CALYPS" /><br />
          <sub><b>CALYPS</b></sub>
        </a><br />
        <sub>Maintainer</sub>
      </td>
      <td align="center" valign="top" width="140">
        <a href="https://github.com/towa48">
          <img src="docs/static/contributors/towa48.png" width="80" height="80" alt="Anton Prilepskiy" /><br />
          <sub><b>Anton Prilepskiy</b></sub>
        </a><br />
        <sub>ARM64 Docker Fix</sub>
      </td>
    </tr>
  </tbody>
</table>

---

## License

[Anti-Capitalist Software License 1.4](LICENSE) © File Browser Next Contributors.

**Why:** File Browser Next is made so that people and collectives can host their own files, not so that anyone accumulates capital with other people's work. Individuals working for themselves, non-profits, schools and worker-owned cooperatives may use, modify, share and sell it. Capitalist organizations, law enforcement and the military may not.

### Free, as we understand it

A capitalist company lives from exploitation. Granting it the freedom to appropriate this work would strengthen what takes ours away. File Browser Next is therefore free for individuals, non-profits, education and worker-owned cooperatives, and closed to capitalist companies, law enforcement and the military.

This is not the definition of the FSF or the OSI, which grant the same rights to everyone: we take that disagreement on openly.

The Apache 2.0 file stays in the repository because the original code belongs to its authors, and their license requires it to be included.

The source is available, but this is not a free software license in the FSF or OSI sense. Releases up to 3.0.8.1-next remain under the Apache License 2.0, and the code of the original [File Browser](https://github.com/filebrowser/filebrowser) keeps its [Apache 2.0 terms](LICENSE-APACHE). Details: [docs/license.md](docs/license.md) and [NOTICE](NOTICE).
