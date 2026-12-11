#!/bin/sh
# Pull the latest API image on the server and restart what changed.
# Usage: DEPLOY_HOST=root@your-server ./deploy.sh
set -eu
: "${DEPLOY_HOST:?set DEPLOY_HOST, e.g. root@203.0.113.10}"
DIR=${DEPLOY_DIR:-/opt/ledger}
scp docker-compose.yml Caddyfile backup.sh "$DEPLOY_HOST:$DIR/"
ssh "$DEPLOY_HOST" "cd $DIR && docker compose pull && docker compose up -d && docker image prune -f"
