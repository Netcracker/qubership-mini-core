# Proposal

## Why

Consumers do not only read tenants, they subscribe to the tenant change stream: their clients open a WebSocket on
`/api/v4/tenant-manager/watch`, subscribe to `/channels/tenants` and keep a local map of tenants up to date from the
events they receive. A deployment that replaces tenant-manager with `qubership-mini-core` answers the reads but leaves
that stream unanswered, so those clients retry the connection forever and never learn about a change.

## What Changes

- Serve the change stream on `GET /api/v4/tenant-manager/watch`, accepting any path below it, because the clients append
  their own `<server>/<session>/websocket` suffix to the URL they are given.
- Speak what the clients speak: a WebSocket carrying SockJS framing, with the STOMP subset they use - `CONNECT`,
  `SUBSCRIBE`, `UNSUBSCRIBE`, `DISCONNECT` and `RECEIPT`.
- On `SUBSCRIBE /channels/tenants`, push the full tenant list once as a `SUBSCRIBED` event; afterwards push a `MODIFIED`
  event for a tenant that appears in the tenants file or whose values change. `CREATED` is never sent, because the MaaS
  client drops it.
- Carry the same tenant representation as the read API: the five fields, always present, never null.
- Emit nothing for a reload that leaves the tenants unchanged, and announce nothing when an entry disappears from the
  file: tenants are not deleted, so a removal is visible only in the next `SUBSCRIBED` snapshot.
- Add the client library the consumers use as a test dependency, so the endpoint is verified against the real client and
  not against our own reading of the protocol.

Not included: tenant deletion events, the tenant writes, any identifier or administrator data the read API does not
serve, and fallback transports for a client that cannot open a WebSocket (both consumers use the WebSocket transport).

## Capabilities

### New Capabilities

- `tenant-manager-watch`: the tenant change stream - its endpoint and transports, the session and subscription exchange,
  the events it emits on a tenant file reload, and how subscribers are served and dropped.

### Modified Capabilities

- none.

## Impact

- `core-legacy-api/core-legacy-api-service`: new code in the `tenant` package (SockJS/STOMP codec, subscriber registry,
  snapshot diff), route registration and lifecycle in `lib/runner.go`, two new dependencies
  (`github.com/fasthttp/websocket` for the server, the consumer's STOMP client plus `github.com/gorilla/websocket` for the
  tests).
- Consumers of the stream: unchanged; they connect to the path they already use.
- No chart change: the endpoint lives on the same port as the read API.
