# Roadmap

This page tracks the status of upcoming features in File Browser Next. Each milestone is delivered as an independent, opt-in release so existing installations stay simple and compatible.

## Overview

| Lot | Feature | Status | Target / Release |
| --- | --- | --- | --- |
| 1 | Scoped long-lived API tokens (`read`, `write`, `admin`, UI & CLI) | Done | `v3.0.7-next` |
| 2 | Native WebDAV (`/dav/`, Bearer & Basic Auth, `--baseURL` support) | Done | `v3.0.7-next` |
| 3 | OIDC / SSO authentication (`auth/oidc.go`, group mapping, optional auto-provisioning) | Done | `v3.0.8-next` |
| 4 | Real-time indexed search (`fsnotify`, in-memory index) & cached folder sizes | Done | `v3.0.8-next` |
| 5 | Multiple root sources with per-user / per-path access rules (user groups not included) | Done | `v3.0.9-next` |
| 6 | LDAP authentication, advanced shares (download limits, account-scoped shares, public upload links), office suite integration (Euro-Office / Collabora Online via WOPI), optional video thumbnails | Planned | Next |

## Completed

### Lot 1 — Scoped Long-Lived API Tokens (`v3.0.7-next`)
- SHA-256 hashed storage in BoltDB (`apiTokenRecord`), constant-time verification.
- Scopes: `read`, `write`, `admin` (administrators only).
- Web UI management in **Settings → Profile → API Tokens** (translated in all 33 languages).
- CLI commands: `filebrowser tokens ls|create|rm`.
- Hardened: API tokens cannot call `/api/renew`, `/api/tokens`, or `/api/mfa/*` mutations; cascaded cleanup on user deletion.

### Lot 2 — Native WebDAV (`v3.0.7-next`)
- Mounted on `/dav/` using `golang.org/x/net/webdav`.
- Authentication via `Authorization: Bearer fbn_...` or HTTP Basic Auth (API token required on MFA-enabled accounts).
- Full scope, permission, and recursive rule enforcement (`DELETE`/`MOVE`).
- Per-user lock isolation, failed-auth rate limiting (`HTTP 429`), and reverse-proxy subpath support (`--baseURL`).

### Lot 3 — OIDC / SSO Authentication (`v3.0.8-next`)
- OpenID Connect provider (`auth/oidc.go`, `http/oidc.go`) using `github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2`.
- PKCE (S256), `state` cookie verification, `nonce` verification, single-use exchange tickets (JWT never placed in URLs), and open-redirect protection.
- Compatible with Authentik, Authelia, Keycloak, and standard OpenID Connect identity providers.
- Optional automatic account provisioning (`--auth.oidc.autoCreateUser`), group-based access restriction (`--auth.oidc.allowedGroups`), admin group mapping (`--auth.oidc.adminGroup`), and optional local fallback login (`--auth.oidc.allowLocalAuth`).

### Lot 4 — Real-Time Indexed Search & Cached Folder Sizes (`v3.0.8-next`)
- In-memory file index (`search/index.go`) updated incrementally with `fsnotify`, respecting user scopes, access rules, and `HideDotfiles`.
- Opt-in server & CLI flags: `--enableSearchIndex` (`FB_ENABLE_SEARCH_INDEX`) and `--cacheFolderSizes` (`FB_CACHE_FOLDER_SIZES`), keeping slow network mounts (NFS/SMB) unaffected unless enabled.
- Cached recursive folder sizes returned in directory listings (`/api/resources`) and search results (`/api/search`), displayed in the web UI.

### Lot 5 — [Multiple Sources](sources.md) (`v3.0.9-next`)
- Named directories shown as top-level folders, declared with `filebrowser sources` and granted per user, optionally read-only.
- Access rules apply per path; existing single-scope configurations are unchanged.
- Works with WebDAV (`/dav/`), uploads, search and shares. Users with sources are searched on disk, without folder sizes.

## Planned

### Lot 6 — LDAP, Advanced Shares, Office Integration & Optional Media
- **LDAP authentication** via `github.com/go-ldap/ldap/v3` (CLI & web config, optional group mapping).
- **Advanced shares**: download count limits, account-restricted shares, and dedicated public upload drop links.
- **Office document editing & preview**: open **WOPI** protocol integration supporting **Euro-Office** and **Collabora Online** (opt-in, configurable server URL & JWT/token signing).
- **Optional media previews**: video thumbnails and metadata when host binaries (e.g. `ffmpeg`) are available, without bloating the default image.
