#!/usr/bin/env sh
# Downloads the current OpenAPI description of the ZapX customer API.
set -eu
ENDPOINT="${ZAPX_ENDPOINT:-https://zap-hosting.com}"
curl -fsSL "$ENDPOINT/api/v1/openapi.json" -o openapi/openapi.json.tmp
mv openapi/openapi.json.tmp openapi/openapi.json
echo "openapi/openapi.json updated from $ENDPOINT"
