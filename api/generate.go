// Package api is the low-level client for the ZapX customer API, generated
// from openapi/openapi.json with oapi-codegen. Every endpoint of the API is
// available here; function names follow the HTTP method and path, e.g.
// GetVserversById for GET /api/v1/vservers/{id}.
//
// Most users want the typed high-level package github.com/zaphosting/zapx-go/zapx.
// Both can share authentication and retries:
//
//	c := zapx.NewClient(zapx.WithToken(token))
//	raw, err := api.NewClientWithResponses(c.Endpoint(), api.WithHTTPClient(c.Doer()))
//
// Regenerate after updating the spec with `make generate`.
package api

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml ../openapi/openapi.json
