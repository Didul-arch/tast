# Tast

A progress tracker for small groups: projects with sub-projects, custom statuses, list and board views, notes, and an inbox of what changed for you. Product spec: [docs/PRD.md](docs/PRD.md); design: [docs/design.pdf](docs/design.pdf).

- `cmd/`, `internal/`, `migrations/`: Go API (Postgres, Redis); migrations run at startup.
- `web/`: Nuxt app; its server proxies `/api` and `/auth` to the API.
- `deployment/`: Dockerfiles. `compose.yml` runs everything.

## Run

```bash
cp .env.example .env   # one env file for Docker and go run; change the password
docker compose up -d --build
```

Open http://localhost:3000. With `APP_ENV=dev`, sign in without Google via the dev login.

Working on the API or web without rebuilding images:

```bash
docker compose up -d db redis
go run ./cmd/server                                   # API on :8081
cd web && NUXT_API_ORIGIN=http://localhost:8081 pnpm dev
```

Tests: `go test ./...` and `cd web && pnpm typecheck`.

## CI/CD

- `.github/workflows/ci.yml`: Go vet and tests, web typecheck and build, Docker image build, on every push and PR.
- `.github/workflows/deploy.yml`: after CI passes on `main`, SSHes into the VPS, checks out that commit and runs `docker compose up -d --build`. Setup and the secrets it needs are listed at the top of the file.
