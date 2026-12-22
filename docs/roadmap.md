# Roadmap

This page tracks the status of upcoming features in File Browser Next. Each milestone is delivered as an independent, opt-in release so existing installations stay simple and compatible.

## Overview

| Lot | Feature | Status | Target / Release |
| --- | --- | --- | --- |
| 1 | Scoped long-lived API tokens (`read`, `write`, `admin`, UI & CLI) | Done | `v3.0.7-next` |
| 2 | Native WebDAV (`/dav/`, Bearer & Basic Auth, `--baseURL` support) | Done | `v3.0.7-next` |
| 3 | OIDC / SSO authentication (`auth/oidc.go`, group mapping, optional auto-provisioning) | Planned | Next |
| 4 | Real-time indexed search (`fsnotify`, in-memory index) & cached folder sizes | Planned | Next |
| 5 | Multiple root sources with per-user / per-group / per-path access rules | Planned | Next |
| 6 | LDAP authentication, advanced shares (download limits, account-scoped shares), optional video thumbnails | Planned | Later |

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

## Planned

### Lot 3 — OIDC Authentication
- New `auth.Auther` provider using `github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2`.
- Compatible with Authentik, Authelia, Keycloak, and other OpenID Connect providers.
- Optional automatic account provisioning and configurable admin group mapping.

### Lot 4 — Fast Search & Folder Sizes
- Lightweight in-memory index maintained incrementally with `fsnotify` (already a dependency, no SQLite required).
- Toggleable flag for very large or slow network mounts (NFS/SMB).
- Cached directory sizes in listings and search results.

### Lot 5 — Multiple Sources
- Support multiple named root directories mounted as virtual roots per user/group.
- Backward-compatible with existing single-root `User.Scope` configurations.

### Lot 6 — LDAP, Advanced Shares & Optional Media
- LDAP authentication via `github.com/go-ldap/ldap/v3`.
- Download count limits and user-restricted shares.
- Optional video/document thumbnails when host binaries (e.g. `ffmpeg`) are available, without bloating the default image.
