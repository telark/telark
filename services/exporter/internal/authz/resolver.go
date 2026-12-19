package authz

import (
	"context"
	"errors"
	"fmt"

	"github.com/telark/telark/internal/api/logger"
	authmetadata "github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/x-ware/authz"
	pin "github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/informers"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var lg = logger.GetLogger(constants.PrefixMain)

type Resolver struct{}

func NewResolver() *Resolver {
	return &Resolver{}
}

// The session record is the only acceptable source of an identity; it is read
// from the informer mirror so a burst of authenticated requests never queues
// identity lookups behind the shared apiserver client.
func (*Resolver) UserIDForToken(token string) (string, error) {
	resource, err := sessionRecord(sessionutils.SessionName(token))
	if err != nil {
		return constants.EmptyString, err
	}

	session, err := sessionutils.ValidateSessionExpiration(resource)
	if err != nil {
		return constants.EmptyString, authz.ErrSessionExpired
	}
	if !sessionutils.ServedInMode(session.UserID) {
		return constants.EmptyString, authz.ErrNotFound
	}

	// An unproven session of the pinned account has ended; a bootstrap status that can't be read is an outage.
	if err := pin.ProveSession(resource.GetName(), session); err != nil {
		if errors.Is(err, pin.ErrSessionProof) {
			return constants.EmptyString, authz.ErrSessionExpired
		}
		return constants.EmptyString, err
	}

	return session.UserID, nil
}

func (*Resolver) GrantsForUser(userID string) (authz.Grants, error) {
	ctx := context.Background()

	// Read once, before collecting: a generation bumped mid-collection must
	// leave the entry under the old generation, where nothing reads it.
	gen, trusted := generation(ctx)
	if !trusted {
		return collectGrants(userID)
	}
	if grants, ok := cachedGrants(ctx, gen, userID); ok {
		return grants, nil
	}

	grants, err := collectGrants(userID)
	if err != nil {
		return authz.Grants{}, err
	}

	storeGrants(ctx, gen, userID, grants)
	return grants, nil
}

// A miss is confirmed against the apiserver: a session created a moment ago may
// not have reached the mirror yet, and a login must never fail on watch latency.
func sessionRecord(name string) (*unstructured.Unstructured, error) {
	if resource, found := informers.GetSession(name); found {
		return resource, nil
	}
	return getByName(name, authmetadata.SessionMetadata)
}

func fmtLog(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}
