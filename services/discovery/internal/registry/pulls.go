package registry

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func (r *Reader) runPulls(ctx context.Context) {
	ticker := time.NewTicker(r.settings.PullInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.AnswerPulls(ctx)
		}
	}
}

// AnswerPulls gives the scanner a pull token for each repository it waits for: the registry's own short-lived token
// for that one repository, empty for one discovery doesn't allow. Some registries (ghcr.io) answer the login itself as token.
func (r *Reader) AnswerPulls(ctx context.Context) {
	waiting, err := r.settings.Scanner.Pulls(ctx)
	if err != nil {
		r.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRegistryPulls), err))
		return
	}
	if len(waiting) == constants.DefaultInitValue {
		return
	}
	asked := waiting[:min(len(waiting), imagedata.MaxRegistryBatch)]
	allowed, err := r.settings.Hub.RegistryPulls(asked)
	if err != nil || allowed == nil {
		// No answer at all: the scan keeps waiting, and the next tick asks again.
		r.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRegistryPullsCheck), err))
		return
	}
	creds, _ := r.credentials(ctx, r.secret.Load())
	for _, repository := range asked {
		answer := imagedata.ScanPullToken{Repository: repository}
		if slices.Contains(allowed.Repositories, repository) {
			answer.Token = r.pullToken(ctx, repository, creds)
		}
		if err := r.settings.Scanner.AnswerPull(ctx, answer); err != nil {
			r.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRegistryPulls), err))
		}
	}
}

// pullToken is empty without a credential for the registry, and for one that signs in with Basic alone: its only
// credential is the Secret's own, which stays here.
func (r *Reader) pullToken(ctx context.Context, repository string, creds map[string]credential) string {
	ref, ok := kimages.ParseReference(repository)
	if !ok || ref.Repository != repository {
		return constants.EmptyString
	}
	s, signedIn := r.session(repository, creds)
	if !signedIn {
		return constants.EmptyString
	}
	ctx, cancel := context.WithTimeout(ctx, constants.RegistryImageTimeout)
	defer cancel()
	_, err := s.fetch(ctx, fmt.Sprintf(constants.RegistryBaseURL, s.host), s.host, constants.EmptyString, constants.RegistryMaxTokenBytes)
	if err == nil || len(s.challenges) == constants.DefaultInitValue || s.authenticate(ctx, s.challenges) != nil {
		return constants.EmptyString
	}
	token, bearer := strings.CutPrefix(s.authorization, constants.RegistryBearer+constants.SpaceSeparator)
	if !bearer {
		return constants.EmptyString
	}
	return token
}
