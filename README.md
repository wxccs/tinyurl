# TinyURL

A self-hosted URL shortener service built with Go and Vue 3.

## Features

- Generate short URLs with configurable length (default 7 characters)
- Instant redirect via short code
- Optional expiration for short URLs (expired links are deleted on access, plus hourly cleanup)
- Optional local accounts with session cookies, registration toggle, and login-required mode
- Built-in per-IP rate limiting (shorten, login, register, password, email) and database-backed login lockout
- Optional email verification, password reset via SMTP, and self-service password change (invalidates other sessions)
- User language preference captured at registration and used for localized verification/reset emails (31 locales)
- Optional Keycloak OIDC login (Authorization Code flow) alongside local accounts
- Local accounts can be manually linked/unlinked with Keycloak
- Account owners can view/search their links (short code display) and edit the target URL and expiration
- CLI commands to manage users (add/ban/unban/link/unlink/passwd/unlock/list) and banned short URLs
- Support SQLite, MySQL, and PostgreSQL
- Vue 3 + Element Plus frontend with 31 languages
- Single binary with embedded frontend (no separate deployment needed)
- Graceful shutdown
- Docker support with multi-architecture images

## Quick Start

### Binary

Download from [GitHub Releases](https://github.com/wxccs/tinyurl/releases), then:

```bash
./tinyurl
```

Server listens on `http://127.0.0.1:8080` by default (use `--listen-address 0.0.0.0` or `TU_SERVER_HOST=0.0.0.0` to expose it).

### Docker

```bash
docker compose up -d
```

## Configuration

Configuration sources in priority order: CLI flags > environment variables > config file > defaults.

### CLI Flags

```
--config      Config file path (default $HOME/.config/tinyurl/config.yaml)
--log-level   Log level: 0=Panic, 1=Fatal, 2=Error, 3=Warn, 4=Info, 5=Debug, 6=Trace (default 3)
--log-file    Log file path (default empty, logs to stdout only)
```

### Environment Variables

Prefix with `TU_`, replace `.` and `-` with `_`:

| Variable | Default | Description |
|---|---|---|
| `TU_SERVER_HOST` | `127.0.0.1` | Listen host |
| `TU_SERVER_PORT` | `8080` | Listen port |
| `TU_SERVER_PUBLIC_URL` | | Public base URL for email links (e.g. `https://short.example.com`) |
| `TU_DATABASE_TYPE` | `sqlite` | Database type: sqlite, mysql, postgres |
| `TU_DATABASE_HOST` | | Database host (mysql/postgres) |
| `TU_DATABASE_PORT` | `3306`/`5432` | Database port (auto-defaults by type) |
| `TU_DATABASE_USER` | | Database user (mysql/postgres) |
| `TU_DATABASE_PASSWORD` | | Database password (mysql/postgres) |
| `TU_DATABASE_DBNAME` | `tinyurl` | Database name (mysql/postgres) |
| `TU_DATABASE_PATH` | `data/tinyurl.db` | Database file path (sqlite) |
| `TU_SHORTURL_LENGTH` | `7` | Short code length (minimum 7) |
| `TU_SHORTURL_NODE_ID` | `0` | Node ID for distributed deployment (0-15) |
| `TU_SHORTURL_MAX_EXPIRE_HOURS` | `0` | Maximum allowed expiration in hours (0 = unlimited) |
| `TU_AUTH_REQUIRE_LOGIN_FOR_SHORTEN` | `false` | Require login to create short URLs |
| `TU_AUTH_ALLOW_REGISTRATION` | `true` | Allow self-registration on the web UI |
| `TU_AUTH_REQUIRE_EMAIL_VERIFICATION` | `false` | Require verified email before local login |
| `TU_AUTH_SESSION_TTL_HOURS` | `168` | Session lifetime in hours |
| `TU_AUTH_MAX_LOGIN_ATTEMPTS` | `5` | Failed logins before lockout (0 disables) |
| `TU_AUTH_LOCKOUT_DURATION_MINUTES` | `15` | Account lockout duration in minutes |
| `TU_AUTH_EMAIL_VERIFICATION_TTL_HOURS` | `24` | Email verification token TTL in hours |
| `TU_AUTH_PASSWORD_RESET_TTL_MINUTES` | `60` | Password reset token TTL in minutes |
| `TU_AUTH_KEYCLOAK_ENABLED` | `false` | Enable Keycloak OIDC login |
| `TU_AUTH_KEYCLOAK_ISSUER` | | Keycloak realm issuer URL, e.g. `https://kc.example.com/realms/tinyurl` |
| `TU_AUTH_KEYCLOAK_CLIENT_ID` | | Keycloak client ID |
| `TU_AUTH_KEYCLOAK_CLIENT_SECRET` | | Keycloak client secret |
| `TU_AUTH_KEYCLOAK_REDIRECT_URL` | | Optional explicit callback URL (default derived from request host) |
| `TU_AUTH_KEYCLOAK_SCOPES` | `openid profile email` | OIDC scopes |
| `TU_SMTP_HOST` | | SMTP host (email features disabled when host/from empty) |
| `TU_SMTP_PORT` | `587` | SMTP port |
| `TU_SMTP_USERNAME` | | SMTP username |
| `TU_SMTP_PASSWORD` | | SMTP password |
| `TU_SMTP_FROM` | | Sender address, e.g. `TinyURL <no-reply@example.com>` |
| `TU_SMTP_IMPLICIT_TLS` | `false` | Use implicit TLS (usually port 465) |
| `TU_RATE_LIMIT_ENABLED` | `true` | Enable built-in rate limiting |
| `TU_RATE_LIMIT_WINDOW_SECONDS` | `60` | Rate limit window seconds |
| `TU_RATE_LIMIT_SHORTEN_PER_MINUTE` | `60` | Shorten limit per IP per window |
| `TU_RATE_LIMIT_LOGIN_PER_MINUTE` | `10` | Login limit per IP per window |
| `TU_RATE_LIMIT_REGISTER_PER_MINUTE` | `10` | Registration limit per IP per window |
| `TU_RATE_LIMIT_PASSWORD_PER_MINUTE` | `5` | Password forgot/reset/change limit per IP per window |
| `TU_RATE_LIMIT_EMAIL_PER_MINUTE` | `5` | Email verify/resend limit per IP per window |
| `TU_PAGE_TITLE` | `TinyURL - Short URL Generator` | Page title |
| `TU_BEIAN_MIIT` | | MIIT filing number |
| `TU_BEIAN_MPS` | | MPS filing number |

### Config File

Create `config.yaml` in one of the search paths (`~/.config/tinyurl/`, `/etc/tinyurl/`, `./`):

```yaml
server:
  host: 0.0.0.0
  port: 8080
  public_url: ""           # optional, e.g. https://short.example.com
  trusted_proxies: []      # optional reverse proxy IPs/CIDRs for client IP rate limiting

database:
  type: sqlite
  path: data/tinyurl.db

shorturl:
  length: 7
  node_id: 0
  max_expire_hours: 0

auth:
  require_login_for_shorten: false
  allow_registration: true
  require_email_verification: false
  session_ttl_hours: 168
  max_login_attempts: 5
  lockout_duration_minutes: 15
  email_verification_ttl_hours: 24
  password_reset_ttl_minutes: 60
  keycloak:
    enabled: false
    issuer: ""
    client_id: ""
    client_secret: ""
    redirect_url: ""
    scopes: "openid profile email"

smtp:
  host: ""
  port: 587
  username: ""
  password: ""
  from: ""
  implicit_tls: false

rate_limit:
  enabled: true
  window_seconds: 60
  shorten_per_minute: 60
  login_per_minute: 10
  register_per_minute: 10
  password_per_minute: 5
  email_per_minute: 5
```

### CLI Commands

```bash
# Users
tinyurl user add <username> [--password <password>]
tinyurl user ban <username>      # also invalidates sessions and disables the user's links
tinyurl user unban <username>
tinyurl user link <username> <keycloak-subject>
tinyurl user unlink <username>
tinyurl user passwd <username> [--password <password>]  # reset local password, clear lockout, invalidate sessions
tinyurl user unlock <username>                          # clear failed attempts/lockout
tinyurl user list

# Short URLs
tinyurl delete <code>
tinyurl url ban <code>
tinyurl url unban <code>
tinyurl url owner <code> <username|->   # change owner; "-" clears ownership
```

## API

### Shorten URL

```
POST /api/shorten
Content-Type: application/json

{"url": "https://example.com/very/long/url", "expires_in": 3600}
```

`expires_in` (seconds) or `expires_at` (RFC3339) are optional; omit both for a link that never expires.
If `auth.require_login_for_shorten` is enabled, a valid session cookie is required.

Response:

```json
{
  "code": 0,
  "msg": "success",
  "data": {"short_code": "Ab3x9Kp", "short_url": "http://localhost:8080/Ab3x9Kp", "original_url": "https://example.com/very/long/url", "expires_at": "2026-01-01T00:00:00Z"}
}
```

### Redirect

```
GET /:code
```

Returns `302` redirect to the original URL. Expired links are deleted and return `410`; banned links return `403`. Sensitive endpoints return `429` with `Retry-After` when rate-limited or locked out.

### Public Config

```
GET /api/config
```

Returns page title, filing information, and auth flags (`require_login`, `allow_registration`, `require_email_verification`, `email_enabled`, `keycloak_enabled`).

### Authentication

```
POST /api/auth/register   {"username": "...", "password": "...", "email": "...", "language": "en"}
POST /api/auth/login      {"username": "...", "password": "..."}
POST /api/auth/logout
GET  /api/auth/me
POST /api/auth/email/verify        {"token": "..."}
POST /api/auth/email/resend        {"email": "..."}  # optional when signed in
POST /api/auth/password/forgot     {"email": "..."}
POST /api/auth/password/reset      {"token": "...", "new_password": "..."}
POST /api/auth/password/change     {"current_password": "...", "new_password": "..."}  # requires login
PUT  /api/auth/preferences         {"language": "en"}  # requires login
GET  /api/auth/keycloak/login     # redirects to Keycloak (302)
GET  /api/auth/keycloak/callback  # OIDC callback
GET  /api/auth/keycloak/link      # logged-in user: redirects to Keycloak to bind account (302)
GET  /api/auth/keycloak/pending   # pending bind username for same-name confirmation
POST /api/auth/keycloak/bind      {"password": "..."}  # confirm binding with local password
POST /api/auth/keycloak/unlink    # unlink Keycloak from a local-password account
```

Sessions use an HttpOnly `tinyurl_session` cookie. If a Keycloak login returns a username that matches an existing unlinked local account, the user must confirm with that local account's password before binding; conflicts with an already-linked Keycloak subject or account are rejected.

Registration accepts an optional `email` (required when `auth.require_email_verification=true`) and `language` preference. Verification and password-reset emails are sent through SMTP in the account's preferred language and contain single-use hashed tokens. Local login locks the account for `auth.lockout_duration_minutes` after `auth.max_login_attempts` failed attempts and returns `429` with `Retry-After`. See the GitHub Wiki for full API and configuration documentation.

### User Short Links

```
GET /api/urls
PUT /api/urls/:code       {"original_url": "...", "expires_at": "2026-01-01T00:00:00Z"}
```

Both endpoints require login. `expires_at: ""` or `expires_in: 0` clears the expiration; `expires_at: null` leaves it unchanged.

## Build from Source

### Prerequisites

- Go 1.27+ (1.27.5+ recommended)
- Node.js 22+

### Steps

```bash
# Build frontend
cd web && npm ci && npm run build && cd ..

# Build binary
go build -trimpath -o tinyurl .

# With version info
go build -trimpath \
  -ldflags="-X 'github.com/wxccs/tinyurl/global.Version=$(git describe --tags)' \
    -X 'github.com/wxccs/tinyurl/global.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)' \
    -X 'github.com/wxccs/tinyurl/global.GitCommit=$(git rev-parse HEAD)'" \
  -o tinyurl .
```

## Docker

### docker-compose.yaml

Default uses SQLite with a named volume. Uncomment the MySQL/PostgreSQL environment variables to switch databases:

```yaml
services:
  tinyurl:
    image: ghcr.io/wxccs/tinyurl:latest
    ports:
      - "8080:8080"
    volumes:
      - tinyurl-data:/app/data
    environment:
      - TU_DATABASE_TYPE=sqlite
      - TU_DATABASE_PATH=/app/data/tinyurl.db
      # MySQL:
      # - TU_DATABASE_TYPE=mysql
      # - TU_DATABASE_HOST=mysql
      # - TU_DATABASE_PORT=3306
      # - TU_DATABASE_USER=tinyurl
      # - TU_DATABASE_PASSWORD=changeme
      # - TU_DATABASE_DBNAME=tinyurl
      # PostgreSQL:
      # - TU_DATABASE_TYPE=postgres
      # - TU_DATABASE_HOST=postgres
      # - TU_DATABASE_PORT=5432
      # - TU_DATABASE_USER=tinyurl
      # - TU_DATABASE_PASSWORD=changeme
      # - TU_DATABASE_DBNAME=tinyurl
    restart: unless-stopped

volumes:
  tinyurl-data:
```

### Multi-arch Build

```bash
docker buildx build --platform linux/amd64,linux/arm64 \
  --build-arg VERSION=v0.1.0 \
  -t ghcr.io/wxccs/tinyurl:v0.1.0 \
  --push .
```

## License

[MIT](LICENSE)
