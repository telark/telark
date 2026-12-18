package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
	"github.com/telark/telark/services/discovery/internal/scanner/engine"
)

// work scans one version. Its error is Valkey's or a shutdown's, and keeps the job; a scan's own failure is a result.
func (s *Service) work(ctx context.Context, image imagedata.RegistryImage) error {
	held, err := s.held(ctx, image)
	if err != nil {
		return err
	}
	if !held {
		s.settings.Logger.Info(fmt.Sprintf(string(constants.InfoDropped), image.Repository, image.Digest))
		return nil
	}
	if !s.settings.Store.HasSBOM(image.Digest) {
		if err := s.build(ctx, image); err != nil {
			return s.fail(ctx, image, err)
		}
	}
	return s.match(ctx, image)
}

func (s *Service) build(ctx context.Context, image imagedata.RegistryImage) error {
	unfinished, err := s.settings.Store.Begin(image.Digest)
	if err != nil {
		return err
	}
	defer s.settings.Store.End()
	if unfinished >= constants.MaxAttempts {
		return engine.TooLarge(unfinished)
	}
	out := s.settings.Store.ScratchSBOM()
	defer s.settings.Store.DropScratch()
	err = s.settings.Engine.SBOM(ctx, image, constants.EmptyString, out)
	if engine.NeedsToken(err) {
		if token := s.settings.Tokens.Ask(ctx, image.Repository, s.settings.TokenWait); token != constants.EmptyString {
			err = s.settings.Engine.SBOM(ctx, image, token, out)
		}
	}
	if err != nil {
		return err
	}
	return s.settings.Store.SaveSBOM(image.Digest)
}

func (s *Service) match(ctx context.Context, image imagedata.RegistryImage) error {
	defer s.settings.Store.DropScratch()
	databaseAt := s.settings.Engine.DatabaseAt()
	err := s.settings.Store.ExtractSBOM(image.Digest)
	if err != nil {
		// Without a readable SBOM the next job pulls the image again.
		_ = s.settings.Store.Remove(image.Digest)
		return s.fail(ctx, image, err)
	}
	result, err := s.settings.Engine.Match(ctx, s.settings.Store.ScratchSBOM())
	if err != nil {
		return s.fail(ctx, image, err)
	}
	previous, err := s.settings.Store.Report(image.Digest)
	if err != nil {
		s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnStore), err))
	}
	report := newReport(image, result, previous, databaseAt, time.Now().Unix())
	if err := s.settings.Store.SaveReport(report); err != nil {
		return s.fail(ctx, image, err)
	}
	outcome := constants.EmptyString
	if report.Summary.Findings != nil {
		outcome = fmt.Sprintf(string(constants.ReasonFindingsFmt), report.Summary.Findings.Total)
	}
	s.settings.Logger.Info(fmt.Sprintf(string(constants.InfoScanned), image.Repository, image.Digest, report.Summary.State, outcome))
	return s.publish(ctx, image.Digest, &report.Summary)
}

// fail keeps the last good result: a version that was matched once stays scanned, with the time of that match.
func (s *Service) fail(ctx context.Context, image imagedata.RegistryImage, cause error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnScanFailed), image.Repository, image.Digest, cause))
	if previous, err := s.settings.Store.Report(image.Digest); err == nil && previous != nil {
		return s.publish(ctx, image.Digest, &previous.Summary)
	}
	return s.publish(ctx, image.Digest, &imagedata.ScanSummary{
		Repository: image.Repository, State: imagedata.ScanFailed, Reason: engine.ReasonOf(cause), ScannedAt: time.Now().Unix(),
	})
}

func (s *Service) publish(ctx context.Context, digest string, summary *imagedata.ScanSummary) error {
	raw, _ := json.Marshal(summary)
	return s.settings.Redis.HSet(ctx, imagedata.ScanSummaryKey, digest, raw).Err()
}
