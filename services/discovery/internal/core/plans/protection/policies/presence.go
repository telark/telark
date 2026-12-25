package policies

import (
	"time"

	policiesv1 "github.com/kyverno/api/api/policies.kyverno.io/v1"
	"github.com/telark/telark/services/discovery/internal/constants"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/discovery"
)

// Starts as present: until the first answer, a deploy fails loudly rather than skip enforcement.
func NewPresence(disc discovery.DiscoveryInterface) *Presence {
	return &Presence{disc: disc, present: true}
}

// Re-asked once per KyvernoPresenceRecheck, so installing Kyverno turns enforcement on without a
// restart. A nil Presence enforces, as every plan did before Kyverno became optional.
func (p *Presence) Available() bool {
	if p == nil {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if !p.at.IsZero() && now.Sub(p.at) < constants.KyvernoPresenceRecheck {
		return p.present
	}
	p.present, p.at = p.ask(), now
	return p.present
}

// A failed discovery call keeps the last answer: a flaky API server must not flip enforcement.
func (p *Presence) ask() bool {
	list, err := p.disc.ServerResourcesForGroupVersion(policiesv1.GroupVersion.String())
	if apierrors.IsNotFound(err) {
		return false
	}
	if err != nil {
		return p.present
	}
	for i := range list.APIResources {
		if list.APIResources[i].Name == resourceNVPolicies {
			return true
		}
	}
	return false
}
