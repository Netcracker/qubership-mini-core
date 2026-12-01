# Tasks

## 1. Frame codec

- [ ] 1.1 Add `tenant/sockjs.go` with the SockJS envelope: decode a client payload (JSON array of frame strings), encode
      server frames as `a[…]`, and the `o`, `h` and `c[…]` frames; verify with table-driven tests covering escapes, an
      empty array, a malformed payload and a close frame.
- [ ] 1.2 Add `tenant/stomp.go` with the STOMP subset the clients use: parse `CONNECT`, `SUBSCRIBE`, `UNSUBSCRIBE`,
      `DISCONNECT` and any frame's `receipt`, and render `CONNECTED`, `MESSAGE`, `RECEIPT` and `ERROR`; verify with tests
      that a rendered `MESSAGE` carries `subscription`, `destination` and a single-line body, and that an unknown command
      renders `ERROR`.

## 2. Change events

- [ ] 2.1 Add `tenant/events.go` with the watch event type and the snapshot diff: tenants keyed by `externalId`, falling
      back to `name` when it is empty, `CREATED` for a new key, `MODIFIED` when `name`, `domainName` or `namespace`
      changed, nothing for an unchanged tenant or a removed one; verify with table-driven tests for each case, including
      a reload with identical content producing no events.
- [ ] 2.2 Publish the diff from the store's reload, after the snapshot swap, to a subscriber registry the store owns; verify with
      a test that a reload publishes exactly the expected events to a registered fake subscriber, and that a reload with
      identical content publishes none.

## 3. Session, registry and endpoint

- [ ] 3.1 Add the subscriber registry: per-session bounded queue (64), a fan-out that never blocks the reload, removal on
      any read or write error, and eviction of a subscriber whose queue overflows; verify with tests for two subscribers
      receiving the same event, and for a stalled subscriber being evicted while the other keeps receiving.
- [ ] 3.2 Add the session loop: upgrade the connection with `github.com/fasthttp/websocket`, write `o`, read and dispatch
      frames, keep subscriptions per session id, answer `CONNECT`, `SUBSCRIBE`, `UNSUBSCRIBE`, `DISCONNECT` and
      `receipt`, send `h` every 25 s, and close with `c[3000,…]` on eviction or shutdown; verify with a test that drives
      the session through a real socket and asserts each reply.
- [ ] 3.3 Register `/api/v4/tenant-manager/watch` and `/api/v4/tenant-manager/watch/*` in `lib/runner.go`, answer `400`
      without the upgrade headers, start the registry with the service and close all sessions on shutdown; verify with a
      request without upgrade headers that gets `400`, and with a session that receives the close frame during shutdown.

## 4. End-to-end verification against the consumer's client

- [ ] 4.1 Add `github.com/netcracker/qubership-core-lib-go-stomp-websocket/v3` and `github.com/gorilla/websocket` as test
      dependencies and write an integration test that connects exactly as a consumer does - client library, random
      `/<n>/<session>/websocket` suffix - and asserts the `SUBSCRIBED` snapshot, then a `CREATED` and a `MODIFIED` event
      after rewriting the tenants file, and no event after rewriting it with the same content.
- [ ] 4.2 Extend `core-legacy-api/docs/07-tenant-manager-read-api.md` with a change-stream section (endpoint, the
      subscribe exchange, the event types, the no-deletion rule) and mention the stream in the README; verify every
      statement against the integration test from 4.1 and keep the page's existing samples untouched.

## Workflow follow-up

- Archive the change with `openspec archive tenant-manager-watch` once the review is satisfied.
