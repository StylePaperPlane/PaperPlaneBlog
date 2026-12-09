# PaperPlane Blog

PaperPlane Blog uses React/Vite, the PaperPlane-Core2 Go blog backend, a Rust music service, and PostgreSQL. The project was originally based on Memory Blog.

## Preview

Examples that have been deployed: 
http://blog.paperplane.codes/



![PaperPlane Blog preview 1](./1.png)

![PaperPlane Blog preview 2](./2.png)

![PaperPlane Blog preview 3](./3.png)

![PaperPlane Blog preview 4](./4.png)

## Project Structure

- `PaperPlane-Blog`: frontend application.
- `PaperPlane-Core2`: Go blog API, authentication, settings and image management; see [architecture and setup](../PaperPlane-Core2/README.md).
- `PaperPlane-Media`: Rust music ingestion, PPM2 segment authorization and risk controls; see [module and operations guide](../PaperPlane-Media/README.md).
- `docker-compose.deploy.yml`: example full-stack Docker Compose deployment.

## Local Development

1. Copy environment examples if you need local overrides:

```bash
cp PaperPlane-Blog/.env.example PaperPlane-Blog/.env
cp PaperPlane-Core2/.env.example PaperPlane-Core2/.env.local
```

2. Start PostgreSQL and the backend, then run the frontend:

```bash
cd PaperPlane-Core2
# Export the values from your private environment file first.
go run ./cmd/server
```

```bash
cd PaperPlane-Blog
npm ci
npm run dev
```

Use Node 24.22.0 and the Go version pinned in go.mod. From the repository root, `node scripts/check.mjs --docker` covers Go format, vet, race and integration tests, a stripped static Go release build, frontend and Rust checks, and Chromium, Firefox and WebKit playback against disposable PostgreSQL. Use `node scripts/check.mjs --scope=go --docker` for Go checks.

## Existing Database

Go requires the existing PostgreSQL schema. When using the root Compose file, the bind mounts point to `data/pgdata` and `data/upload-dir` for PostgreSQL and uploads. For an existing local checkout with data under `PaperPlane-Core`, stop its Compose stack and move the existing `pgdata` and `upload-dir` directories into `data/` before starting the updated stack. Integration tests use the dedicated disposable `core2_check` database.
