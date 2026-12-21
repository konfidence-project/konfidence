package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Settings are the limits of scanner spec §11.
type Settings struct {
	// WorkDir holds one directory per scan.
	WorkDir string
	// ListTimeout bounds a ref listing, FetchTimeout a fetch.
	ListTimeout, FetchTimeout time.Duration
	// RepositorySize is the most bytes a fetch may bring, counted on disk while it runs.
	RepositorySize int64
	// ListSize is the most bytes a ref listing may print.
	ListSize int64
}

// Names of the settings that ScanFailure.param carries (D-1036).
const (
	LimitListTimeout    = "limits.listTimeout"
	LimitFetchTimeout   = "limits.fetchTimeout"
	LimitRepositorySize = "limits.repositorySize"
	LimitListSize       = "limits.listSize"
)

// cappedWriter keeps what it gets and cancels the command at the first byte
// above limit, so a huge listing never sits in memory (D-1261).
type cappedWriter struct {
	buf      bytes.Buffer
	limit    int64
	cancel   context.CancelFunc
	exceeded atomic.Bool
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	if int64(w.buf.Len())+int64(len(p)) > w.limit {
		w.exceeded.Store(true)
		w.cancel()
		return 0, errListTooLarge
	}
	return w.buf.Write(p)
}

var errListTooLarge = errors.New("the listing exceeds the limit")

const sizePollInterval = 25 * time.Millisecond

// sizeWatch stops a command whose directory grows above a limit while the
// command runs, not after it (scanner spec §11).
type sizeWatch struct {
	exceeded atomic.Bool
	stop     func()
}

// watchSize polls dir and calls cancel once its files hold more than limit
// bytes. It does nothing for a limit of zero or less.
func watchSize(ctx context.Context, dir string, limit int64, cancel context.CancelFunc) *sizeWatch {
	w := &sizeWatch{stop: func() {}}
	if limit <= 0 {
		return w
	}
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	w.stop = func() {
		stop()
		<-done
	}
	go func() {
		defer close(done)
		t := time.NewTicker(sizePollInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if dirSize(dir) > limit {
					w.exceeded.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	return w
}

// dirSize adds up the files below dir. Files that vanish while it walks count as zero.
func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			n += info.Size()
		}
		return nil
	})
	return n
}
