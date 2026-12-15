package pulls

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/scanner/internal/constants"
)

func New() *Broker {
	return &Broker{waiting: map[string]chan string{}}
}

// Ask waits for the reader's answer. It is empty when the reader has no credential for the repository, or is off.
func (b *Broker) Ask(ctx context.Context, repository string, wait time.Duration) string {
	answer := make(chan string, constants.DefaultAddValue)
	b.mu.Lock()
	b.waiting[repository] = answer
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.waiting, repository)
		b.mu.Unlock()
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case token := <-answer:
		return token
	case <-timer.C:
	case <-ctx.Done():
	}
	return constants.EmptyString
}

func (b *Broker) Waiting() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.AppendSeq([]string{}, maps.Keys(b.waiting))
}

// Answer takes one answer per question, and only for a repository a scan waits for.
func (b *Broker) Answer(given imagedata.ScanPullToken) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	answer, asked := b.waiting[given.Repository]
	if !asked || !plain(given.Token) {
		return false
	}
	delete(b.waiting, given.Repository)
	answer <- given.Token
	return true
}

func plain(token string) bool {
	return len(token) <= imagedata.MaxPullTokenBytes && !strings.ContainsFunc(token, func(r rune) bool {
		return r <= constants.FirstPrintable || r > constants.LastPrintable
	})
}
