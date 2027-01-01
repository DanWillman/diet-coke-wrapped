#!/bin/sh
# Starts the real server on a throwaway database for browser tests.
set -e
cd "$(dirname "$0")/../.."
TMP=$(mktemp -d)
go build -o "$TMP/dcw" ./cmd/dcw
DCW_DATA_DIR="$TMP/data" DCW_PORT="${PORT:-8092}" exec "$TMP/dcw" serve
