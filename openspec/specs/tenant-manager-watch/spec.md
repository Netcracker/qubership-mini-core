# tenant-manager-watch Specification

## Purpose

Keeps the tenant view of every connected consumer current, by streaming the tenants file to the clients that subscribe to
the tenant change stream instead of making them poll.

## Requirements

### Requirement: Watch endpoint

The service SHALL answer `GET /api/v4/tenant-manager/watch` and any path below it other than `/info` with a WebSocket
upgrade, because the clients append their own `<server>/<session>/websocket` suffix to the URL they are configured with.
A request to those paths that does not ask for an upgrade SHALL answer `400`.

#### Scenario: Client opens the stream

- **WHEN** a client requests `/api/v4/tenant-manager/watch/<server>/<session>/websocket` with the WebSocket upgrade
  headers
- **THEN** the connection is upgraded and the session starts

#### Scenario: Plain request

- **WHEN** the path is requested without the upgrade headers
- **THEN** the response is `400` and no session is created

#### Scenario: Cross-origin upgrade

- **WHEN** a client requests the stream with the upgrade headers and an `Origin` that is not the host it dials
- **THEN** the connection is upgraded and the session starts, because tenant-manager does not check `Origin` either

### Requirement: SockJS info request

`GET /api/v4/tenant-manager/watch/info` SHALL answer `200` with `{"websocket":true}` without the upgrade headers, as
tenant-manager does. A full SockJS client such as Spring's `SockJsClient` sends this request before it opens the
WebSocket and gives up on the connection when it fails.

#### Scenario: Info requested

- **WHEN** `/api/v4/tenant-manager/watch/info` is requested without the upgrade headers
- **THEN** the response is `200` with `{"websocket":true}` and no session is created

### Requirement: SockJS framing

Server messages SHALL be sent as SockJS frames: `o` when the session opens, `a["<stomp frame>"]` for every STOMP frame,
and `h` as a heartbeat while the session is idle. Client messages SHALL be read as a JSON array of STOMP frame strings.

#### Scenario: Frame received

- **WHEN** the server writes a STOMP frame
- **THEN** the client receives it inside an `a[...]` frame whose element is the frame as JSON text

#### Scenario: Session opened

- **WHEN** the WebSocket upgrade completes
- **THEN** the client first receives `o`

#### Scenario: Idle session

- **WHEN** no frame has been sent for the heartbeat period
- **THEN** the server sends `h` and the session stays open

### Requirement: STOMP session and subscriptions

A session SHALL accept `CONNECT` and answer `CONNECTED`, accept `SUBSCRIBE` for `/channels/tenants`, ignore a
`SUBSCRIBE` for any other destination, stop sending events to a subscription after `UNSUBSCRIBE` for it, and answer
`DISCONNECT` with `RECEIPT` echoing the `receipt` header, so the client's disconnect call returns. A frame that carries
`receipt` SHALL be answered with a matching `RECEIPT`, and a frame the server cannot handle SHALL be answered with
`ERROR`.

#### Scenario: Connect

- **WHEN** the client sends `CONNECT`
- **THEN** the server answers `CONNECTED` with the STOMP version and heart-beat headers

#### Scenario: Subscribe

- **WHEN** the client sends `SUBSCRIBE` with destination `/channels/tenants` and an id
- **THEN** every later event reaches it in a `MESSAGE` frame whose `subscription` header equals that id

#### Scenario: Subscribe to another destination

- **WHEN** the client sends `SUBSCRIBE` with a destination other than `/channels/tenants`
- **THEN** that subscription receives no `SUBSCRIBED` snapshot and no tenant events

#### Scenario: Disconnect

- **WHEN** the client sends `DISCONNECT` with a `receipt` header
- **THEN** the server answers `RECEIPT` with the same value in `receipt-id` and closes the session

#### Scenario: Unsupported frame

- **WHEN** the client sends a command the server does not implement
- **THEN** the server answers `ERROR` and closes the session

### Requirement: Snapshot on subscribe

A new subscription to `/channels/tenants` SHALL receive, before any event, a `SUBSCRIBED` message carrying every tenant
of the current snapshot with the tenant metadata fields `externalId`, `name`, `namespace` and `status`, always present
and never null.

#### Scenario: Two tenants loaded

- **WHEN** a client subscribes while the tenants file holds two tenants
- **THEN** it receives one `SUBSCRIBED` message whose tenants are those two, in file order

#### Scenario: Empty snapshot

- **WHEN** a client subscribes while no tenant is loaded
- **THEN** it receives one `SUBSCRIBED` message with an empty tenant list

### Requirement: Change events

On a reload that changes the tenants, the service SHALL send a `MODIFIED` event carrying the tenant for every tenant that
appears for the first time and for every tenant whose name or namespace changed. `CREATED` SHALL NOT be sent, because
the MaaS client ignores it. A reload that leaves the tenants unchanged SHALL send nothing, and a tenant that disappears
from the file SHALL NOT produce an event.

#### Scenario: Tenant added

- **WHEN** an entry is added to the tenants file and the service reloads it
- **THEN** every subscriber receives one `MODIFIED` event carrying that tenant

#### Scenario: Tenant changed

- **WHEN** a tenant's name or namespace changes in the file
- **THEN** every subscriber receives one `MODIFIED` event carrying the tenant with its new values

#### Scenario: Content unchanged

- **WHEN** the file is rewritten with the same tenants
- **THEN** no event is sent

#### Scenario: Tenant removed

- **WHEN** an entry is removed from the file
- **THEN** no event is sent, and the next subscriber snapshot no longer lists it

### Requirement: Tenant identity in change events

A tenant SHALL be identified in the change stream by its served `externalId` (the entry's `tenantId`), compared
ignoring case. An entry without a `tenantId` SHALL NOT produce an event: the file is expected to set it, and two such
entries could not be told apart. The entry SHALL still be listed by the read API.

#### Scenario: Same tenantId, other letter case

- **WHEN** an entry reappears with its `tenantId` in another letter case and no other change
- **THEN** no event is sent

#### Scenario: Entry without a tenantId

- **WHEN** an entry appears or changes in the file without a `tenantId`
- **THEN** no event is sent, and the entry is still listed by the read API with an empty `externalId`

### Requirement: Subscriber isolation

Every active subscription on `/channels/tenants` SHALL receive every event. A subscriber that cannot keep up SHALL be
disconnected rather than slowing the others or blocking the reload.

#### Scenario: Two subscribers

- **WHEN** two clients subscribe and a tenant is added
- **THEN** both receive the `MODIFIED` event

#### Scenario: Slow subscriber

- **WHEN** a subscriber's pending events exceed the queue the service keeps for it
- **THEN** that subscriber's session is closed and the other subscribers keep receiving events
