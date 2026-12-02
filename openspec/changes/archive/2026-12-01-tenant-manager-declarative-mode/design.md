# Design: The declarative tenant flag

## Context

The tenant-manager API in `core-legacy-api` is the replacement for the `tenant-manager` microservice, which exists only
on environments deployed in declarative tenant mode. Everywhere else the original `tenant-manager` and
`site-management` services run, and they own `/api/v4/tenant-manager`, the `tenant-manager` Service name and every route
carrying it. A replacement that always runs cannot coexist with them.

## Decisions

### D1. One flag, read once, at startup

`lib/runner.go` reads the flag immediately before the tenant block:

```go
declarativeTenantEnabled := configloader.GetKoanf().Bool("declarative.tenant.enabled")
```

`configloader`'s environment source maps `DECLARATIVE_TENANT_ENABLED` to `declarative.tenant.enabled` (lowercased,
`_` replaced by `.`), and `Bool` returns `false` for an absent key, so the default needs no extra code. Reading it once
and passing the result down keeps a single decision for the whole startup; handlers and packages do not read the
environment themselves, so they cannot disagree with it.

Rejected: reading the variable inside the tenant package, per endpoint or per request. It costs a lookup per call and
turns one deployment decision into several independently evaluated ones.

### D2. Gate registration, not the handlers

With the flag off, `lib/runner.go` skips the store, the watcher and `registerTenantEndpoints` entirely, so no tenant
route exists on the Fiber app. The paths then answer 404 through the server's not-found handler.

Rejected: registering the handlers and answering `503`/`404` from inside them. The paths must be indistinguishable from a
build that never had the feature, and the legacy service is what answers them on those environments. A registered route
also shows up in logs, probes and "route not found" diagnostics as if the API existed.

### D3. The chart renders nothing tenant-related when the flag is off

The same value guards every tenant object, because the clash is not only on the paths:

| Object | Why it must disappear |
|--------|------------------------|
| `Service/tenant-manager` (`templates/service.yaml`) | the legacy release creates the same name |
| `templates/servicestub.yaml` (satellite `ExternalName`) | it points at a baseline API that does not exist in legacy mode |
| `templates/routeconfiguration-mesh.yaml` | routes for a path this service no longer serves |
| `templates/httproute.yaml` | the same, for Istio |

The tenants ConfigMap is deployer-owned and mounted `optional: true`, so it needs no guard; with the flag off nothing
reads it.

### D4. Default `false`

Declarative tenant mode is opt-in per environment. A `true` default would publish this API and take the `tenant-manager`
Service name on every existing deployment, including those that still run the original services.

### D5. No unit test for the gate

The gate lives in `lib/runner.go`, in the middle of the startup wiring, and its effect is that certain calls do not
happen. Testing that means extracting the wiring into a testable function that only exists for the test, which the owner
of this repository rejects. The flag is verified where it is observable: rendering the chart with both values and
checking which objects appear, and `go build`/`go vet`/the existing tests for the code path that still compiles.

## Risks

- A deployment that turns the flag on but does not remove the legacy services gets two `tenant-manager` Services and two
  owners of the same routes. Nothing in this chart can detect that; the flag is flipped as part of the mode switch.
- A deployment that turns the flag off keeps the tenant code compiled but unreachable, which is the intended legacy
  behaviour and needs no cleanup.
