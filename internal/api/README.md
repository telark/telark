# api

The types, constants and errors Telark's services share, and the HTTP contract between them: routes, clients and server. An internal package, changed together with the services.

- `resources`, `plans`, `classification`, `auth`: the Telark custom resources
- `metadata/v1alpha1`: their group, kinds, plurals and status projection
- `policies`: protection-plan templates rendered into Kyverno policies
- `insights`: the analyzer's documents
- `images`: image inventory and scan types
- `text`: the one check for text a person types
- `messages`, `errors`, `logger`, `constants`, `shared`: events, typed errors, logging, constants
- `endpoints`: every route path and its request and response types
- `clients`: typed clients and their request payload mapper. Each call carries the pod's own ServiceAccount token, escapes path parameters and refuses redirects, so a token can't be sent elsewhere
- `router`: route registration, and the method-plus-path key that authorization uses
- `response`, `request`: response envelope and helpers, parsing with a 1 MiB body cap
- `server`, `connectivity`, `base`: server lifecycle and probes, peer readiness, service URLs

Used by [`kcore`](../kcore), [`x-ware`](../x-ware) and the services.
