# CMS Linux Release Bundle

## Contents
- `bin/cms-server`
- `bin/cms-builder`
- `config/config.docker.yaml`
- `config/builder.docker.yaml`
- `config/.env.docker.example`
- `frontend/` (Next.js source)
- `themes/`
- `scripts/start-server.sh`
- `scripts/start-builder.sh`
- `scripts/start-frontend.sh`
- `docs/deployment-docker-server-builder.md`

## Quick Start
1. Copy `config/.env.docker.example` to `.env.docker` and adjust values.
2. Export env vars from `.env.docker`.
3. Start server: `./scripts/start-server.sh`
4. Start builder: `./scripts/start-builder.sh`
5. Start frontend: `./scripts/start-frontend.sh`

For Docker deployment, see `docs/deployment-docker-server-builder.md`.
