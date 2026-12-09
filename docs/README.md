# PaperPlane Blog

PaperPlane Blog uses React/Vite, a Go blog backend, a Rust music service, and the existing PostgreSQL database. Originally based on Memory Blog. The Go implementation is validated locally; production currently retains Java until the documented coordinated switch.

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
- `PaperPlane-Core`: original Java source and existing data directories, retained as a reference; no runtime fallback from Go.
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

Use Node 24.22.0 and the Go version pinned in go.mod. From the repository root, `node scripts/check.mjs --docker` also covers Go format/vet/race/integration tests and a stripped static release build, alongside frontend, Rust, Java reference tests and Chromium/Firefox/WebKit playback checks against disposable PostgreSQL. `node scripts/check.mjs --scope=go --docker` checks only Go and its switch configuration tool. See [Go/frontend cutover](../PaperPlane-Core2/docs/cutover.md) to preserve the exact running Rust deployment.

## Existing Database

Go requires the existing schema and data. Startup does not create tables, accounts or starter content, migrate passwords, or rewrite data. Integration fixtures are restricted to a disposable core2_check database. Old Java API routes and JWTs are not accepted; deploy the corresponding frontend and sign in again when switching.
