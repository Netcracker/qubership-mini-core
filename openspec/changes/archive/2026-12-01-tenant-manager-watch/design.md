# Design

## Context

See `proposal.md` - Why. What shapes the approach, read from the consumers' code and the client library they use:

- Both consumer families connect with `qubership-core-lib-go-stomp-websocket`, which rewrites the configured URL
  `…/api/v4/tenant-manager/watch` into `…/api/v4/tenant-manager/watch/<0..998>/<16 chars>/websocket` before dialing. The
  server therefore matches a prefix, not a path.
- That library speaks SockJS, not plain STOMP: server frames are prefixed (`o`, `h`, `a[…]`, `c[…]`), client messages are
  a bare JSON array of STOMP frame strings. It reads with `data[0] == 'a'` and strips three bytes, so nothing else works.
- It sends `CONNECT` with `accept-version:1.2,1.1,1.0` and `heart-beat:10000,10000`, then reads one message without
  checking it. It routes incoming `MESSAGE` frames by the `subscription` header, dropping any frame whose id it does not
  know.
- `Disconnect()` sends `DISCONNECT` with `receipt:<uuid>` and blocks until a `RECEIPT` carrying `receipt-id` arrives.
- Its frame parser keeps only the last line of the body, so a message body must be one line of JSON.
- The tenant payload the consumers decode is the same five fields the read API serves.

## Goals / Non-Goals

**Goals:**

- A subscriber gets the current tenant list once, then every `MODIFIED` event that follows from a tenants file change, over
  the protocol its client already speaks.
- One protocol implementation, verified against the consumer's own client library.
- No new moving parts: no external broker, no persistence, no chart change.

**Non-Goals:**

- `DELETED` events, and therefore any promise about a tenant that disappears from the file.
- SockJS fallback transports (`xhr`, `xhr_streaming`, `eventsource`, `jsonp`): both consumers use the WebSocket transport.
- Back-pressure contracts, replay of missed events, or delivery guarantees beyond "sent to every open subscription".
- Any identifier or administrator data the read API does not serve.

## Decisions

### D1. Write the SockJS envelope, reuse the STOMP engine

The transport half is ours: `o`, `h`, `a[…]` in one direction and a JSON array of frames in the other. The STOMP half is
`github.com/go-stomp/stomp/v3/server/client`, which is the server's per-connection engine: it takes the `net.Conn` we give
it, parses frames, negotiates `CONNECT`→`CONNECTED`, answers receipts, sends `ERROR` and allocates message ids.

The two halves meet in a `net.Conn` adapter (~75 lines): `Read` unwraps `a[…]`, skips `h` and joins an array of frames;
`Write` buffers until the NUL, drops the engine's lone `\n` heartbeat and emits one `a[…]` message per frame.

Two behaviours of the engine had to be neutralised, both found by running it:

- it writes STOMP heartbeats whenever the client declares one, and a `\n` prefix would make the client drop the next
  frame;
- it derives a read deadline from the heartbeat the client declares, and these clients declare `heart-beat:10000,10000`
  and never send one, so an idle stream would be closed after ~20 s.

`sockjsConn` drops the lone `\n` and ignores the read deadline; SockJS liveness is our own `h` frame every 25 s, which
also keeps intermediaries with an idle timeout from closing a silent watch.

Alternatives rejected:

- writing the STOMP subset by hand - ~70 lines of codec and a five-command switch we would own and test forever;
- `github.com/igm/sockjs-go/v3` - its WebSocket transport upgrades through gorilla and needs an `http.Hijacker` that the
  Fiber adaptor does not provide; its `sockjs.Session` is a message interface, so go-stomp would still need a second
  adapter;
- `github.com/eminaktas/sockjs-stomp-go-server` - covers both layers, but one author, no release, no importers;
- plain STOMP over WebSocket - these clients cannot read it.

### D2. Transport on Fiber's fasthttp context

The upgrade uses `github.com/fasthttp/websocket` directly on `c.Context()`; that is the same library
`gofiber/contrib/websocket` wraps, so we take one dependency instead of two. Two routes are registered, because Fiber
matches the bare path separately from its children: `/api/v4/tenant-manager/watch` and
`/api/v4/tenant-manager/watch/*`. A request without the upgrade headers answers `400`.

### D3. One reader and one writer per session

The reader parses client frames and mutates the session's subscriptions; the writer owns the socket and drains a queue.
Nothing else writes to the connection, which keeps frame boundaries intact. Subscriptions are kept per session as
`id → destination`, and events are fanned out by the registry into each session's queue.

The queue is bounded (64 events). A subscriber that falls behind is closed rather than slowing the reload or the other
subscribers: the hub closes its socket, the client reconnects and receives a fresh snapshot. No SockJS close frame is
sent, because the consumers' client does nothing with `c[…]`.

The snapshot for a new subscription travels through the same queue, so it cannot be overtaken by a broadcast that
happens between `SUBSCRIBE` and the snapshot.

### D4. Events come from the snapshot diff inside the store's reload

`Store.reload` is the only place a snapshot is replaced, and only the watcher loop calls it after startup, so reloads
never overlap and no lock is needed. It computes the diff between the snapshot being replaced and the new one before
publishing: tenants keyed by `externalId`, falling back to `name` when the file has none. A key present only in the new
snapshot is `CREATED`; a key in both whose `name`, `domainName` or `namespace` differs is `MODIFIED`; a key only in the
old snapshot produces nothing.

Events are published after the snapshot swap, so a subscriber reading the stream always has a snapshot at least as new as
the event it receives.

Alternatives rejected: diffing outside the store in the broadcaster (it would need its own copy of the previous
tenants, and could publish events for a snapshot that was never served); keying by position in the file (an inserted
entry would mark every later tenant as modified).

### D5. No `DELETED` events

By agreement the tenants are not deleted, so the stream never announces a removal and the file is the only source of
truth for what exists. A consumer that reconnects gets the truth; one that stays connected keeps a stale tenant until it
does. This is a deliberate trade: implementing deletion events would mean deciding what a deletion *is* for a stream whose
only writer is an operator editing a ConfigMap.

### D6. Wire details, fixed by the clients

| Direction | Frame |
| --- | --- |
| server, on upgrade | `o` |
| client | `["CONNECT\naccept-version:…\nheart-beat:…\n\n\u0000"]` |
| server | `a["CONNECTED\nversion:1.2\nserver:stompd/…\nheart-beat:…\n\n\u0000"]` |
| client | `["SUBSCRIBE\nid:<uuid>\ndestination:/channels/tenants\n\n\u0000"]` |
| server | `a["MESSAGE\nsubscription:<uuid>\nmessage-id:<n>\ndestination:/channels/tenants\n\n{\"type\":\"SUBSCRIBED\",\"tenants\":[…]}\u0000"]` |
| client | `["DISCONNECT\nreceipt:<uuid>\n\n\u0000"]` |
| server | `a["RECEIPT\nreceipt-id:<uuid>\n\n\u0000"]` |
| server, every 25 s | `h` |

The frame text is a JSON string, so its newlines travel as `\n` escapes and the NUL terminator as `\u0000`; the client
turns them back. The event body is `json.Marshal` output - one line, no indentation - because the client's parser keeps
only the last line of a body. Heart-beat negotiation is `0,0`, so neither side is obliged to send heartbeats, but the
session still writes `h` every 25 s as a SockJS keep-alive for idle connections through intermediaries.

### D7. Lifecycle

The registry lives with the store in `tenant`, is created when the store is created, and closes on shutdown from the
store's watcher loop: every session's socket is closed, so clients reconnect to another replica or a restarted pod.
Sessions are also removed from the registry on any read or write error, so a dead connection cannot accumulate in the
fan-out.

### D8. Verification against the real client

The tests use `github.com/netcracker/qubership-core-lib-go-stomp-websocket/v3` with a `gorilla/websocket` dialer - the
same pair the consumers use - against a real Fiber app on a random port. That is the only way to prove the framing,
because it exercises the URL rewrite, the SockJS prefix handling, the `subscription` routing and the `DISCONNECT`
receipt that a hand-written STOMP test client would silently get wrong. The library and its dialer are test-only
dependencies.

Alongside it: unit tests for the frame codec (both directions, escapes, heartbeat, close), for the diff (create, modify,
unchanged, removal), and for the fan-out (two subscribers, eviction of a slow one).

## Risks / Trade-offs

- [A tenant removed from the file stays in a connected consumer's view.] -> Accepted by agreement; a reconnect corrects it.
- [Each replica emits from its own reload.] -> The file is the same everywhere, so the events are the same; a subscriber
  sees the stream of the replica it is connected to, and a pod that misses a change only diverges until the client
  reconnects.
- [A slow subscriber is dropped rather than served slowly.] -> The queue is bounded on purpose; the client reconnects and
  gets a snapshot, which is cheaper than an unbounded buffer per subscriber.
- [The one-line body requirement is easy to break with pretty JSON.] -> The body is produced by `json.Marshal` only, and a
  codec test asserts there is no newline in the body.
- [Test coupling to a client library version.] -> Pinned by `go.mod`; if a consumer upgrades, the test tells us the wire
  format moved.
- [No fallback transport.] -> If a deployment's network blocks WebSocket upgrades, the stream is unavailable; that would be
  a new requirement, not a silent degradation.

## Migration Plan

- Deploy; consumers that were retrying connect on their next attempt and receive a `SUBSCRIBED` snapshot.
- Rollback removes the endpoint and consumers fall back to retrying, which is their behaviour today.

## Open Questions

- Whether the queue size (64) suits the production deployment; it is a constant, and the only value likely to need
  tuning.
- Whether any consumer needs to be told about a tenant leaving the file after all; that would add a `DELETED` event and a
  requirement to decide how a removal is detected.
