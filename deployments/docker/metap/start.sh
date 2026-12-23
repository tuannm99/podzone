#!/bin/sh
# start.sh <podzone|tenant-manager>: makes the signing key of the service on its first start, brings
# its own database up to date, then runs it.
set -e
if [ ! -f "$JWKS_KEYS_DIR/signing-kid" ]; then
	mkdir -p "$JWKS_KEYS_DIR"
	dev-tools gen-jwks-key "$JWKS_KEYS_DIR" dev
fi
"$1" migrate up
exec "$1"
