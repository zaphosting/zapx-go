# zapx-go

Go client library for the [ZapX](https://zap-hosting.com) customer API (`/api/v1`) of ZAP-Hosting.

It has two layers:

| Package | What it is |
|---|---|
| [`zapx`](./zapx) | Hand-written, typed client for the most used resources: account, catalog, orders, async operations, vServers, snapshots, SSH keys, firewall. Handles authentication, error codes, retries (temporary 5xx; at the rate limit of 120 requests per minute it waits up to 5 minutes), polling and idempotent orders. |
| [`api`](./api) | Low-level client for **every** endpoint of the API, generated from [`openapi/openapi.json`](./openapi/openapi.json) with [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen). Use it for endpoints the `zapx` package does not cover yet. |

The [zapx CLI](https://github.com/zaphosting/zapx-cli) and the [Terraform provider](https://github.com/zaphosting/terraform-provider-zapx) are built on this library.

## Install

```sh
go get github.com/zaphosting/zapx-go
```

Requires Go 1.26 or newer.

## Authentication

Create an API token in the ZapX dashboard under **Settings → API Access**. Tokens start with `zapx_` and carry permissions per product type or service (e.g. `vserver.view`, `vserver.power.start`) plus account permissions such as `orders.view` / `orders.create`. API access needs an active ZapX Pass (any tier).

```go
client := zapx.NewClient(
	zapx.WithToken(os.Getenv("ZAPX_TOKEN")),
)
```

## Examples

### List vServers

```go
servers, err := client.VServers.List(ctx)
if err != nil {
	log.Fatal(err)
}
for _, s := range servers {
	fmt.Println(s.ID, s.Name, s.Status)
}
```

### Order a vServer and wait until it is running

```go
templates, _ := client.Catalog.VServerTemplates(ctx) // pick a template id
req := zapx.VServerOrder("vps-4gb", zapx.BillingCycleMonthly, "de-egh", templateID, "web-1", "web-1")

// Declares zapx.ImmediateStartDeclaration (right of withdrawal): the service
// starts right away. Most paid orders are refused without it.
req.RequestImmediateStart = true

preview, err := client.Orders.Preview(ctx, req) // price and blockers, nothing is charged
if err != nil || !preview.Allowed {
	log.Fatal(err, preview.BlockingReasons)
}

// Charges the account's default payment method. A retry with the same
// idempotency key returns the first order instead of creating a second one.
server, order, err := client.VServers.CreateFromOrder(ctx, req, "my-unique-key")
```

`CreateFromOrder` = `Orders.Create` + `Orders.WaitForResource` + `VServers.WaitUntilReady`. Use the single steps if you need to resume after a crash: the order id and idempotency key are in the returned `OrderResult`.

### Async operations

Power actions, reinstall, rescue and snapshot calls return an `*Operation`. Wait for it:

```go
op, err := client.VServers.Restart(ctx, id)
if err == nil {
	_, err = client.Jobs.Wait(ctx, op) // *OperationError if the operation failed
}
```

A reinstall keeps the firewall (rules, IP sets, policies). Set `ResetFirewall` to start without any rules, which allows all traffic:

```go
op, err := client.VServers.Reinstall(ctx, id, zapx.ReinstallOptions{TemplateID: "...", ResetFirewall: false})
```

### Cancel

There is no immediate deletion of a vServer through the API. `Cancel` ends it at the end of the paid term; `RevokeCancellation` withdraws that until then.

```go
billing, err := client.VServers.Cancel(ctx, id, &zapx.CancelOptions{Feedback: "project finished"})
fmt.Println("ends at", *billing.Cancellation.EffectiveAt)
```

### Errors

```go
_, err := client.VServers.Get(ctx, "unknown")
if zapx.IsNotFound(err) { ... }
if e, ok := zapx.AsError(err); ok {
	fmt.Println(e.StatusCode, e.Code, e.Message, e.BlockingReasons())
}
```

### Endpoints outside the typed layer

```go
raw, err := api.NewClientWithResponses(client.Endpoint(), api.WithHTTPClient(client.Doer()))
resp, err := raw.GetVserversByIdTrafficWithResponse(ctx, id, nil)
```

`Doer()` adds the token, User-Agent and retry handling of the high-level client.

## Coverage of the typed layer

| Area | Calls |
|---|---|
| Account | `Me`, `Services` |
| Catalog | `Products`, `Plans`, `Regions`, `VServerTemplates` |
| Orders | `Preview`, `Create` (idempotent), `Get`, `List`, `ListAll`, `WaitForResource` |
| Operations | `Jobs.Get`, `Jobs.Wait` |
| vServers | `List`, `Get`, `GetByIDOrName`, `Config`, `Rename`, `Start`, `Stop`, `Restart`, `Reinstall`, `EnableRescue`, `DisableRescue`, `Billing`, `Cancel`, `RevokeCancellation`, `WaitForStatus`, `WaitUntilSettled`, `WaitUntilReady`, `CreateFromOrder` |
| Snapshots | `List`, `ListWithSlots`, `Create`, `Rollback`, `Delete` |
| SSH keys | `List`, `Get`, `Create`, `Update`, `Delete`, `ListAssigned`, `Assign`, `Unassign`, `WaitUntilApplied` (until an assigned key is on the server) |
| Firewall | `Get`, `SetOptions`, `AddRule`, `UpdateRule`, `DeleteRule`, `MoveRule`, IP sets |

Notes from the API:

- The order product slug of vServers is `vps`; the product kind and token permissions are called `vserver`.
- Snapshots and backups need free backup slots, which come with a ZapX Pass (without one the limit is 0).
- A reinstall deletes the snapshots of the server.
- `PlanSlug` of a vServer is nil when its price is no longer sold or its resources differ from the plan.
- Firewall rule positions are the `pos` values returned by `Firewall.Get`.

## Development

```sh
make test          # unit tests (no network)
make update-spec   # download the current openapi.json from production
make generate      # regenerate api/api.gen.go
make integration   # read-only tests against the API, needs ZAPX_TOKEN
```

The CI fails when `api/api.gen.go` does not match the committed spec.

## Help

GitHub issues are disabled for this repository. For bugs, questions and feature requests, contact the ZAP-Hosting support: https://zap-hosting.com/support (after login). Never share API tokens. Security vulnerabilities can be reported privately via "Report a vulnerability" in the Security tab of this repository.

## License

MIT, see [LICENSE](./LICENSE). Copyright (c) 2026 ZAP-Hosting GmbH.
