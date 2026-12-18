# x-ware

Middleware and Valkey clients for Telark's services. An internal package, changed together with the services.

- `authz`: authenticates each request (a session or a service's ServiceAccount token), checks the route's requirement and denies unmapped routes. Signs the Valkey entries that drive authorization ([security model](../../docs/security/README.md#authorization))
- `cors`: headers for `CORS_ALLOWED_ORIGINS`, none when empty
- `redis`: cache, streams, locks and leader election on Valkey, with ACL users and TLS. Clients wait for Valkey at start, so services can roll out first
- `async`, `shared`, `constants`: worker pool, helpers

Depends on [`data`](../data) and [`rest`](../rest).
