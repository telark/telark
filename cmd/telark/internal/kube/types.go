package kube

import "k8s.io/client-go/rest"

type Flags struct {
	Namespace   string
	kubeconfig  string
	kubeContext string
	warnings    rest.WarningHandler
}

type warningFilter struct {
	rest.WarningHandler
}
