# Tasks

## 1. SockJS envelope and STOMP engine

- [x] 1.1 Add `tenant/sockjs.go`: a `net.Conn` over the WebSocket whose `Read` unwraps `a[…]`, skips `h` and joins the
      frames of one array, and whose `Write` buffers until the NUL, drops the engine's lone `\n` heartbeat and sends one
      `a[…]` message per frame; add the `o` and `h` frames, serialise the writes that come from two goroutines, and ignore
      the read deadline while keeping the write deadline. Verified by the protocol tests in 4.1, which send several frames
      in one message, a frame split across two messages, an `h` from the client, and an idle session.
- [x] 1.2 Wire `github.com/go-stomp/stomp/v3/server/client` as the STOMP engine with a `Config` that accepts every
      connection, negotiates no heartbeats and logs through the package `logger`; promote `github.com/go-stomp/stomp/v3`
      and `github.com/fasthttp/websocket` to direct dependencies without running `go mod tidy`.

## 2. Change events

- [x] 2.1 Add `tenant/events.go` with the event type and the snapshot diff: tenants keyed by lower-cased `externalId`,
      falling back to `name` when it is empty; `MODIFIED` for a tenant that appeared or whose `name`, `domainName` or
      `namespace` changed; nothing for an unchanged or a removed tenant. Verified with table-driven tests, including a
      reload with identical content and a case-only `externalId` difference.
- [x] 2.2 Publish the diff from the store's reload, after the snapshot swap, to the hub the store owns. Verified with the
      end-to-end tests, and with a unit test that an unchanged reload produces no events.

## 3. Session, hub and endpoint

- [x] 3.1 Add the hub: per-session bounded queue (64), a fan-out that never blocks the reload, removal on any read or write
      error, and closing a subscriber whose queue overflows. Verified with stub subscribers for the fan-out and for the
      eviction of a slow one while the other keeps receiving.
- [x] 3.2 Add the session loop: upgrade with `github.com/fasthttp/websocket`, write `o`, hand the socket to the engine,
      dispatch `SubscribeOp`/`UnsubscribeOp`/`DisconnectedOp`, send the snapshot through the same queue so it cannot be
      overtaken by an event, write `h` every 25 s, and close the socket on eviction or shutdown. Verified with a real
      socket in the tests of 4.1.
- [x] 3.3 Register `/api/v4/tenant-manager/watch` and `/api/v4/tenant-manager/watch/*` in `lib/runner.go` next to the read
      routes, answer `400` without the upgrade headers, and close every session when the service context ends.

## 4. End-to-end verification against the consumer's client

- [x] 4.1 Add `github.com/netcracker/qubership-core-lib-go-stomp-websocket/v3` and `github.com/gorilla/websocket` as test
      dependencies; assert through that client - with the `/<n>/<session>/websocket` suffix the consumers append - the
      `SUBSCRIBED` snapshot and then a `MODIFIED` event after a reload. Alongside it, raw-protocol tests assert `o`,
      `CONNECTED`, the `subscription` header, `RECEIPT` on `DISCONNECT`, no frame after an unchanged reload, two frames in
      one message, a frame split across two messages, an `h` from the client, and an idle session outliving its declared
      heart-beat.
- [x] 4.2 Extend `core-legacy-api/docs/07-tenant-manager-read-api.md` with a change-stream section (endpoint, the
      subscribe exchange, `MODIFIED` only, the no-deletion rule, the slow-subscriber policy) and mention the stream in the
      README.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-watch` once the review is satisfied.

## Review fixes

- [x] 5.1 Remove the swag annotation from `Watch`, which produced no Swagger entry because an upgrade has no response to
      document; the handler keeps a plain comment
