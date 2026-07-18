# Deploying to the Raspberry Pi

Production runs on a Raspberry Pi, reached over Tailscale as `raspberrypi`.
`docker-compose.pi.yaml` is the single source of truth for the production
image and environment — everything below just builds/runs/tests against it.

## One-time setup

- Tailscale must be up on both this Mac and the Pi, with MagicDNS resolving
  `raspberrypi`.
- SSH access as `patrick@raspberrypi` (passwordless/key-based, since the
  Makefile shells out to `ssh`/`scp` non-interactively).
- `make pi-context` registers a `pi` Docker context over SSH (run
  automatically by `deploy-pi`; safe to re-run, it's idempotent).

## Day-to-day

| Command | What it does |
|---|---|
| `make deploy-local` | Builds and runs the **exact** Pi image/env on your Mac's own Docker daemon, against a disposable local data dir (`./tmp/donetick-local-test/data`). Use this to test a branch before shipping it. Never touches the Pi. |
| `make logs-local` / `make stop-local` | Tail / stop the local test container. |
| `make deploy-pi` | Backs up the Pi's DB, then builds on the Pi (over the `pi` Docker context) and restarts the container. This is how you ship code. |
| `make migrate-pi` | Backs up the Pi's DB, then restarts the currently-deployed container — use this when you only need to re-run migrations (e.g. a data-only `migrations/*.go` script) without rebuilding the image. |
| `make backup-pi` | Just the backup step: timestamped copy kept on the Pi (`donetick.db.bak-<ts>`) and pulled down to `./backups/pi/`. |
| `make logs-pi` / `make restart-pi` / `make stop-pi` | Tail logs / restart without rebuilding / stop the Pi container. |
| `make seed-pi-data` | One-time: copies your local `./data/donetick.db` to the Pi. Refuses to overwrite an existing Pi DB. |

## Why deploys are safe by default

Every app startup runs GORM `AutoMigrate` plus any pending
`migrations/*.go` scripts against whatever DB is mounted — there's no
separate "run migrations" step to remember. Because that happens
automatically on every container start, `deploy-pi` and `migrate-pi` both
back up the Pi's SQLite DB *first* (`make backup-pi`), then wait for
`/api/v1/health` to come back green before finishing. If a migration ever
goes wrong, the pre-deploy backup is right there — on the Pi
(`donetick.db.bak-<timestamp>`) and locally (`./backups/pi/`) — to restore
from.

## Architecture note

`Dockerfile.dev` builds natively wherever it runs: `deploy-pi` builds on
the Pi's own arm64 hardware (via the SSH `pi` context), `deploy-local`
builds on your Mac's native architecture. npm's optional-dependency
resolution (for `rollup`/`swc`'s platform-specific native binaries) handles
this automatically — nothing in `package.json` should hard-pin a specific
architecture's build (e.g. `@rollup/rollup-linux-x64-gnu` as a plain
dependency), or it'll break whichever host doesn't match that pin.
