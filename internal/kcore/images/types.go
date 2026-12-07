package images

type (
	// Repository is the normalized registry and path (`nginx:1.27` is `docker.io/library/nginx`).
	Reference struct {
		Repository string
		Tag        string
		Digest     string
	}

	// Local marks a config ID (`docker://sha256:…`), which names a build on one node and is never a registry digest.
	ImageID struct {
		Digest string
		Local  bool
	}

	// Resolved is false while the runtime has not reported an imageID it uses.
	Observation struct {
		Container string
		Init      bool
		Image     string
		ID        ImageID
		Resolved  bool
		Restarts  int
		OOMKilled bool
	}

	// Flavor is the suffix after `-`, compared exactly: `1.25-alpine` and `1.27-alpine` compare, `1.27` does not.
	Version struct {
		Major  int
		Minor  int
		Patch  int
		Flavor string
	}
)
