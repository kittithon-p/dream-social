# Dream Social

[ภาษาไทย](README.th.md)

Dream Social is a social media manager you host yourself. Write a post once, adapt it for each platform, have it approved, schedule it, and publish it from a web dashboard or through an AI assistant that supports MCP. It works for any number of brands, businesses, creators or teams.

> **Status: in development.** Posting works end to end with a built-in mock platform. The adapters for real platforms are tested against simulated servers only and have never been used with a real account, and publishing to real platforms is switched off by default. Don't rely on it for live accounts yet. [PROGRESS.md](PROGRESS.md) has the details (in Thai).

## What it does

| Area | Features | State |
|---|---|---|
| Posts | One caption with per-platform versions, media library, link tracking (UTM), first comment, live preview, drafts, templates and campaigns | Works with mock accounts |
| Planning | Calendar with drag and drop, queue, posting times, minimum gaps, daily limits, quiet hours, holidays, next free slot, emergency stop | Works |
| Teams | Workspaces, unlimited brands, 9 built-in roles plus custom ones, several approval levels, activity log | Works |
| Security | Two-factor sign-in, encrypted credentials, API keys with limited scopes, isolation between brands and workspaces | Works |
| Platforms | Facebook, Instagram, Threads, X, TikTok, YouTube, LinkedIn Pages, Pinterest, LINE Official Account, Google Business, Bluesky, Mastodon | Bluesky works with a real account (text, pictures, video, first comment, schedule, delete, metrics). The others are written but have not been used with real accounts yet |
| AI assistants | MCP server with OAuth for ChatGPT, Claude and others: 45 tools | Works locally, not yet tried with the real assistants |
| Websites and sheets | Posts follow articles from Ghost, WordPress or RSS; drafts from Google Sheets | Tested with simulated services only |
| AI writing | Captions and more from your own AI provider, with a fact check and a budget per brand | Tested with simulated providers only |
| Automation | Rules that react to articles, dates, webhooks and results | Works with mock accounts |
| Analytics | Overview, top posts, best times, comparison, export to CSV, Excel and PDF | Not yet seen with real numbers; collection is off by default |

The interface is available in English, Thai, Simplified Chinese, Spanish, Brazilian Portuguese, French, German, Japanese, Korean, Indonesian, Vietnamese, Arabic, Hindi and Russian. All except English and Thai were translated by AI and have not been checked by a fluent speaker yet. [Corrections are welcome](docs/TRANSLATING.md).

Before a picture or video leaves your server, location, camera data and other hidden metadata are removed, without changing the picture itself. A few rare video formats may keep some; [the security notes](docs/SECURITY.md) say which. Optional video conversion (`VIDEO_TRANSCODING`, see `.env.example`) makes files fit what the platforms accept.

## Try it on your computer

You need Go 1.27.5 or newer, Node.js 22.12 or newer, and Docker.

```bash
git clone https://github.com/kittithon-p/dream-social.git && cd dream-social
cp .env.example .env
# Edit .env: ENCRYPTION_KEYS=v1:<output of: openssl rand -base64 32>,
# BOOTSTRAP_EMAIL and BOOTSTRAP_PASSWORD (at least 12 characters) for your first sign-in.
make dev-up                 # PostgreSQL, Redis and Mailpit (http://localhost:8025) in Docker
make migrate-up
make bootstrap              # creates your account and workspace
make run-api                # terminal 1, :8080
make run-worker             # terminal 2
make run-scheduler          # terminal 3
cd apps/web && npm install && npm run dev    # terminal 4, http://localhost:3000
```

**A port is taken, or you run a second copy?** Change it in `.env` before `make dev-up`:

| Service | Settings (usual port) |
|---|---|
| PostgreSQL | `DEV_POSTGRES_PORT` (5432), and the port in `DATABASE_URL` |
| Redis | `DEV_REDIS_PORT` (6379), and the port in `REDIS_URL` |
| Mailpit | `DEV_SMTP_PORT` (1025) and `SMTP_PORT`; `DEV_MAIL_UI_PORT` (8025) |
| API | `HTTP_ADDR=:8080` |
| Worker, scheduler, MCP | `WORKER_HTTP_ADDR` (8081), `SCHEDULER_HTTP_ADDR` (8082), `MCP_ADDR` (8083) |
| Web | `API_ORIGIN=http://localhost:<API port> npm run dev -- -p <port>`, and `APP_URL=http://localhost:<port>` |

A second copy on the same machine also needs its own name, or it takes over the first one's containers and data: add `COMPOSE_PROJECT_NAME=dream-social-2` to `.env`.

Sign in, create a brand, then add a **mock account** under Social Accounts to try the whole flow without posting anywhere. `make seed-test-users` adds test users for each role, on localhost only; one editor is limited to your first brand (a test brand is created if the workspace has none).

## Run it on a server

**[Install it step by step](docs/INSTALL.md)**: a script checks your server, asks for what it needs, installs everything with HTTPS and sets up daily backups. [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) has the technical details; [docs/OPERATOR_SECURITY.md](docs/OPERATOR_SECURITY.md) covers keys, backups, restore and reporting. Images and videos need S3-compatible storage there. The complete stack has been started in production mode on one computer, but not yet on a real server.

To publish for real you need your own developer app or credentials on each platform ([how to get them](docs/CONNECT_PLATFORMS.md)). You enter the app keys in the web app under Social Accounts and can then connect as many accounts per platform as you like; Bluesky, Mastodon and LINE need no app. Most platforms only accept a public https address. Some, such as Meta and TikTok, review the app first. [docs/SOCIAL_API_MATRIX.md](docs/SOCIAL_API_MATRIX.md) lists what each platform allows and requires. Posting also has to be allowed twice: `ALLOW_REAL_PUBLISHING=true` for the server, and live mode for each account.

## Development

```bash
make test        # Go tests with the race detector, against a temporary PostgreSQL
make lint        # go vet and golangci-lint
make web-check   # ESLint, TypeScript, Vitest and the Next.js build
```

The backend is Go with PostgreSQL, Redis and Asynq; the dashboard is Next.js. Start with [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [api/openapi.yaml](api/openapi.yaml). Most documents are in Thai. See [CONTRIBUTING.md](CONTRIBUTING.md) to take part and [SECURITY.md](SECURITY.md) to report a vulnerability.

## Licence

[PolyForm Shield 1.0.0](LICENSE.md). In short:

- **Allowed:** use, change and share Dream Social, also in a business, for example to promote your own shop.
- **Not allowed:** offer it, changed or not, as a product or service that competes with it, for example a post-scheduling service for others. That also applies when the service is free.

The licence text decides; this summary does not replace it. Because of that limit Dream Social is source-available rather than open source.
