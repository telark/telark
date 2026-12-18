package scan_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
)

const maxCommands = 100

var errInjected = errors.New("injected")

// faultHook fails one command, counted from its start.
type faultHook struct {
	left  int
	fired string
}

func (*faultHook) DialHook(next goredis.DialHook) goredis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) { return next(ctx, network, addr) }
}

func (h *faultHook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if h.fails(cmd.Name()) {
			cmd.SetErr(errInjected)
			return errInjected
		}
		return next(ctx, cmd)
	}
}

func (h *faultHook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		if h.fails("pipeline") {
			return errInjected
		}
		return next(ctx, cmds)
	}
}

func (h *faultHook) fails(name string) bool {
	h.left--
	if h.left == none {
		h.fired = name
	}
	return h.left == none
}

// A failing command, whichever it is, ends the step and leaves the job for the next one.
func TestAnyFailingCommandKeepsTheJob(t *testing.T) {
	for n := one; n <= maxCommands; n++ {
		b := newBench(t)
		b.mr.HSet(imagedata.MetaKey, imagedata.MetaComplete, "1")
		old, gone := b.hold(testutil.Repository, testutil.Digest(first)), b.hold(testutil.Private, testutil.Digest("c"))
		b.queue(old)
		b.step()
		b.queue(gone)
		b.step()
		b.mr.HDel(imagedata.RepositoryKey(gone.Repository), gone.Digest)
		added := b.hold(testutil.Repository, testutil.Digest(second))
		b.queue(added)
		b.engine.database = newDatabase
		b.restart()
		hook := &faultHook{left: n}
		b.rdb.AddHook(hook)
		failed := false
		for range maxCommands {
			failed = b.scans.Step(t.Context()) != nil || failed
			if b.waiting() == none && b.summary(old.Digest).DBUpdatedAt == newDatabase {
				break
			}
		}
		if hook.fired == "" {
			return
		}
		if got := b.summary(added.Digest); !failed || got == nil || got.State != imagedata.ScanScanned {
			t.Errorf("command %d (%s): failed = %t, summary = %+v", n, hook.fired, failed, got)
		}
	}
	t.Fatal("the step never ends")
}

func TestALostVolumeIsLogged(t *testing.T) {
	b := newBench(t)
	image := b.hold(testutil.Repository, testutil.Digest(first))
	b.queue(image)
	b.step()
	root := filepath.Dir(b.volume.CacheDir())
	if err := os.RemoveAll(filepath.Join(root, "report")); err != nil {
		t.Fatal(err)
	}
	b.engine.match = nil
	b.queue(image)
	b.step()
	if got := b.summary(image.Digest); got.State != imagedata.ScanFailed || got.Reason != imagedata.ScanError {
		t.Fatalf(summaryText, got)
	}
	if err := os.RemoveAll(filepath.Join(root, "sbom")); err != nil {
		t.Fatal(err)
	}
	b.restart()
	b.step()
	if !strings.Contains(b.log.Text(), "sbom") {
		t.Fatalf("log = %s", b.log.Text())
	}
}
