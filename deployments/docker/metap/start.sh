#!/bin/sh
# start.sh <podzone|tenant-manager>: makes the signing key of the service on its first start, brings
# its own database up to date, then runs it. tenant-manager also migrates the database of each workspace;
# podzone starts after it, and may change no table itself: MIGRATE_DATABASE_URL may.
set -e
if [ ! -f "$JWKS_KEYS_DIR/signing-kid" ]; then
	mkdir -p "$JWKS_KEYS_DIR"
	dev-tools gen-jwks-key "$JWKS_KEYS_DIR" dev
fi
DATABASE_URL="${MIGRATE_DATABASE_URL:-$DATABASE_URL}" "$1" migrate up
unset MIGRATE_DATABASE_URL
case "$1" in
tenant-manager) tenant-manager migrate-tenants ;;
podzone) podzone import-templates /mockup-templates/* ;;
esac
exec "$1"
