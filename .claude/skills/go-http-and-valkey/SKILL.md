---
name: go-http-and-valkey
description: Use when changing a Go HTTP handler, route, `api` client, peer error message, list cache or 304 answer, outbound transport, or anything that reads or writes Valkey (keys, streams, ACL users) in `services/`, `internal/api` or `internal/x-ware`.
---

# Go: HTTP and Valkey

A new or changed route also needs its requirement and capability: `auth-and-sessions`.

## Refusals and messages

- An expected 4xx (a refusal, a bad body) is an answer, not a failure: send it with `SendResponse`, since `LogAndSendResponse` logs `[ERROR]` for any non-nil error whatever the status. Exporter handlers decode bodies through `GetSpec`/`GetSpecFor` (`utils/shared/extract.go`), the one place mapping body errors to 413, 422 and 400, never `ParseRequestBody` directly.
- A refused `api` call's `resp.Message`, and the client error built from it, reads `HTTP 409: {json}`. Every path relaying a peer's 4xx body goes through `FailedStatusMessage`, which cuts it at `PeerErrorMessageLimit` and drops control characters, the closing newline included. Anything auth shows a person (a response, an `AuthRequest`'s `status.reason`) carries the exporter's own words through `shared.ExporterMessage` (a failed run's `failf` does it for every error); its test has the fake send a message and checks the full text. An exporter refusal auth relays to a person keeps its status and gets a refusal code only when status and message match a text both share from `internal/api/auth` (`authdata.ErrSessionUnproven` for a bootstrap session's create); any other 4xx of that call, a capability or service identity 403 included, stays a fault (500).
- A caller-controlled value (a decoded request path, a header, a field of a person-created object such as an `AuthRequest`'s `spec.email` and `spec.requestedBy`) goes into a log line with `%q`, never `%s`: decoded, it can hold a newline that forges a line. Its test puts a newline in the value and checks the full text.
- No CRD requires `spec` at its root, so `SpecToStruct` (and each `Extract*FromUnstructured` around it) returns `(nil, nil)` for a stored record without one: a caller using the record first answers 500 `spec field not found`. A handler reading one user, group or role decodes it through `DecodeOrRespond` (`utils/resources/shared`) on every verb, so a cause gets one message.

## Clients and transports

- `shared.Client.Create` sends the body through the reflection mapper (`internal/api/clients/shared`), which nests an embedded struct under a `""` key: post such a type through `CreateJSON(json.Marshal(…))`, and its client test decodes the sent body back into the type.
- A transport that refuses addresses at dial (the registry reader, webhooks) sets `Proxy: nil`: with `HTTPS_PROXY` it would dial and check the proxy, never the target.

## Lists and 304

- A handler answering 304 checks `If-None-Match` with `request.MatchesIfNoneMatch` (`internal/api/request`), RFC 9110's weak comparison over a list or `*`, because a gzipping proxy (nginx) turns a strong `"x"` into `W/"x"`. Never use it for `If-Match`, which compares strongly.
- Only the exporter's own writes move a list generation. A Telark CR written past it (the CLI, kubectl) either moves the generation from an informer event, as Applications do (`informers.RunApplications`), or stays bounded by the list cache: `CachedListHandler.ServeHTTP` writes the 304 only while `blobCached` holds, and `etag` carries the window. A new direct writer or cached list says which covers it, with a test.

## Valkey

- A service's Valkey user holds only its key prefixes in `valkey.auth.aclUsers` and no `@admin` or `@dangerous` command, so `KEYS`, `INFO`, `CONFIG`, `FLUSHDB` and pub/sub answer `NOPERM` at runtime, which miniredis never shows; list keys with `SCAN`. A new key prefix gets, in the same change, its pattern in `charts/telark/values.yaml`, its row in `keyOwners` (`internal/x-ware/tests/redis/acl_users_test.go`) and its line in `docs/security/README.md`. A row whose key has an importable constant or builder (`internal/api`, x-ware's clients) is built from it, so a renamed prefix fails the test; a service's own `internal/` constants can't be imported there, so ACL LOG after a live round is their proof. A service that only reads another's keys gets the read-only rule `%R~<prefix>*`, never `~`, and the ACL test names each read-only rule it allows (`TestChartACLUsers_AnalyzerOnlyReadsImages`).
- Commands on one key are not atomic, and its TTL runs between them. Code reading a key in several commands (type, value, PTTL) takes `redis.Nil`, an empty collection or a PTTL of -2 as a key that expired meanwhile: it skips the key, and drops it where it already wrote it, never fails on it or leaves it without its expiry.
- Valkey can come back without its streams and groups (an empty volume) while its clients only reconnect: a stream consumer recreates its group when a read answers `NOGROUP`, not only at start.
