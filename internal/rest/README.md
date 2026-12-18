# rest

The HTTP contract between Telark's services: routes, clients and server. An internal package, changed together with the services.

- `endpoints`: every route path and its request and response types
- `clients`: typed clients. Each call carries the pod's own ServiceAccount token, escapes path parameters and refuses redirects, so a token can't be sent elsewhere
- `router`: route registration, and the method-plus-path key that authorization uses
- `response`, `handlers`, `mappers`, `utils`: response envelope, handler helpers, parsing with a 1 MiB body cap
- `server`, `connectivity`, `base`, `constants`: server lifecycle, peer readiness, service URLs

Depends on [`data`](../data).
