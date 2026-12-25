package tunnel

import (
	"context"
	"time"
)

func transient(err error) bool {
	return err == ErrLost || err == ErrSSH || err == ErrTimeout || err == ErrSite
}

func waitRetry(ctx context.Context, opts Options, n int, reason error) bool {
	delays := [...]int{2, 5, 10, 20, 30}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for left := delays[min(n, len(delays))-1]; left > 0; left-- {
		opts.Waiting(n, left, reason)
		select {
		case <-ctx.Done():
			return false
		case <-opts.RetryNow:
			return true
		case <-ticker.C:
		}
	}
	return true
}
