package manifest

type (
	ServerSideApplyOptions struct {
		FieldManager string
		Force        bool
		DryRun       bool
	}

	ApplyLogFunc func(kind, name, namespace string)
)
