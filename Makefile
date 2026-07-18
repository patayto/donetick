BINARY := donetick
FRONTEND_DIR := ../donetick-frontend
DEV_DATA_DIR := ./tmp/donetick-dev
DEV_PORT := 2022

PI_SSH := patrick@raspberrypi
PI_HOST := raspberrypi
PI_PORT := 2021
PI_DATA_DIR := /home/patrick/donetick/data
LOCAL_TEST_DATA_DIR := ./tmp/donetick-local-test/data
LOCAL_TEST_PORT := 2021
BACKUP_DIR := ./backups/pi

.PHONY: build run dev prod local local-backend local-frontend \
        pi-context deploy-pi migrate-pi backup-pi logs-pi restart-pi stop-pi seed-pi-data \
        deploy-local logs-local stop-local wait-healthy

build:
	go build -o $(BINARY) .

run: build
	DT_ENV=selfhosted ./$(BINARY)

prod:
	docker compose -f docker-compose.dev.yaml up --build

source:
	docker compose up

# Tab 1: make local-backend   (builds binary, snapshots prod DB, runs backend)
# Tab 2: make local-frontend  (runs Vite dev server with HMR)
# Data in $(DEV_DATA_DIR) is discarded when the backend tab exits.

local-backend:
	@mkdir -p $(DEV_DATA_DIR)/uploads ; \
	echo "Building dev binary..." && go build -o $(DEV_DATA_DIR)/$(BINARY) . ; \
	if [ -f ./data/donetick.db ]; then \
	  cp ./data/donetick.db $(DEV_DATA_DIR)/donetick.db && echo "Snapshotted prod DB → $(DEV_DATA_DIR)/donetick.db" ; \
	else \
	  echo "No prod DB found — starting with empty DB" ; \
	fi ; \
	trap 'echo "Cleaning up $(DEV_DATA_DIR)..."; rm -rf $(DEV_DATA_DIR)' EXIT ; \
	DT_ENV=selfhosted \
	DT_SQLITE_PATH=$(DEV_DATA_DIR)/donetick.db \
	DT_STORAGE_BASE_PATH=$(DEV_DATA_DIR)/uploads \
	DT_SERVER_PORT=$(DEV_PORT) \
	DT_SERVER_SERVE_FRONTEND=false \
	$(DEV_DATA_DIR)/$(BINARY)

local-frontend:
	cd $(FRONTEND_DIR) && VITE_APP_API_URL=http://localhost:$(DEV_PORT) npm run dev

# ── Raspberry Pi (production, reached over Tailscale) ───────────────────────
#
# docker-compose.pi.yaml is the single source of truth for the production
# image and environment. deploy-local runs that *exact* same file (plus a
# small override for the data path) on your Mac's own Docker daemon, so
# there's no separate "dev" compose file that can quietly drift out of sync
# with what actually ships to the Pi.

# Register a Docker SSH context pointing at the Pi (idempotent).
pi-context:
	docker context create pi --docker "host=ssh://$(PI_SSH)" 2>/dev/null || true

# Back up the Pi's SQLite DB (timestamped) before touching production data.
# Keeps one copy on the Pi and pulls a second copy down locally.
backup-pi:
	@mkdir -p $(BACKUP_DIR)
	@ts=$$(date +%Y%m%d-%H%M%S) ; \
	if ssh $(PI_SSH) "test -f $(PI_DATA_DIR)/donetick.db"; then \
	  ssh $(PI_SSH) "cp $(PI_DATA_DIR)/donetick.db $(PI_DATA_DIR)/donetick.db.bak-$$ts" && \
	  scp $(PI_SSH):$(PI_DATA_DIR)/donetick.db $(BACKUP_DIR)/donetick-$$ts.db && \
	  echo "Backed up Pi DB -> $(PI_DATA_DIR)/donetick.db.bak-$$ts (Pi) and $(BACKUP_DIR)/donetick-$$ts.db (local)" ; \
	else \
	  echo "No DB on Pi yet -- nothing to back up (first deploy)." ; \
	fi

# Build on the Pi and (re)start the container. Always backs up first: every
# startup runs GORM AutoMigrate plus any pending migrations/*.go scripts
# against the live production DB, so a pre-migration backup always exists.
deploy-pi: pi-context backup-pi
	docker --context pi compose -f docker-compose.pi.yaml up --build -d
	@$(MAKE) wait-healthy HEALTH_URL=http://$(PI_HOST):$(PI_PORT)/api/v1/health

# Re-trigger migrations against the currently-deployed image without
# rebuilding (e.g. after shipping a data-only migrations/*.go change).
# Backs up first, same as deploy-pi.
migrate-pi: backup-pi restart-pi
	@$(MAKE) wait-healthy HEALTH_URL=http://$(PI_HOST):$(PI_PORT)/api/v1/health

# Tail Pi container logs.
logs-pi:
	docker --context pi compose -f docker-compose.pi.yaml logs -f

# Restart the Pi container without rebuilding.
restart-pi:
	docker --context pi compose -f docker-compose.pi.yaml restart

# Stop and remove the Pi container.
stop-pi:
	docker --context pi compose -f docker-compose.pi.yaml down

# One-time: seed the Pi's data dir from your local DB. Refuses to overwrite
# an existing Pi DB.
seed-pi-data:
	ssh $(PI_SSH) "mkdir -p $(PI_DATA_DIR)/uploads"
	@if ssh $(PI_SSH) "test -f $(PI_DATA_DIR)/donetick.db"; then \
	  echo "Pi DB already exists -- skipping. Delete it first if you want to overwrite." ; \
	else \
	  scp ./data/donetick.db $(PI_SSH):$(PI_DATA_DIR)/donetick.db && echo "DB seeded." ; \
	fi

# ── Local (Mac) test of the Pi-parity image ─────────────────────────────────
#
# Same image, same env vars as deploy-pi, run on your Mac's local Docker
# daemon against a disposable local data dir. Safe to throw away, never
# touches the Pi.

deploy-local:
	@mkdir -p $(LOCAL_TEST_DATA_DIR)
	docker compose -f docker-compose.pi.yaml -f docker-compose.local-test.yaml up --build -d
	@$(MAKE) wait-healthy HEALTH_URL=http://localhost:$(LOCAL_TEST_PORT)/api/v1/health

logs-local:
	docker compose -f docker-compose.pi.yaml -f docker-compose.local-test.yaml logs -f

stop-local:
	docker compose -f docker-compose.pi.yaml -f docker-compose.local-test.yaml down

wait-healthy:
	@echo "Waiting for $(HEALTH_URL) ..." ; \
	for i in $$(seq 1 30); do \
	  curl -sf $(HEALTH_URL) >/dev/null 2>&1 && { echo "Healthy." ; exit 0 ; } ; \
	  sleep 2 ; \
	done ; \
	echo "Did not become healthy within 60s -- check logs (make logs-pi / make logs-local)." ; exit 1
