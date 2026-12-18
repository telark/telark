# data

The types, constants and errors Telark's services share. An internal package, changed together with the services.

- `resources`, `plans`, `classification`, `auth`: the Telark custom resources
- `metadata/v1alpha1`: their group, kinds, plurals and status projection
- `policies`: protection-plan templates rendered into Kyverno policies
- `insights`: the analyzer's documents
- `images`: image inventory and scan types
- `text`: the one check for text a person types
- `messages`, `errors`, `logger`, `constants`, `shared`: events, typed errors, logging, constants

Used by [`rest`](../rest), [`kcore`](../kcore), [`x-ware`](../x-ware) and the services.
