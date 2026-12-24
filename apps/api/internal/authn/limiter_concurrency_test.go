package authn

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginLimiterConcurrentAttemptsRespectConfiguredLimit(t *testing.T) {
	const limit = 7
	const attempts = 128

	limiter := NewLoginLimiter(limit, time.Hour, 10)
	start := make(chan struct{})
	var wait sync.WaitGroup
	var allowed atomic.Int32

	for i := 0; i < attempts; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			if limiter.Allow("198.51.100.99", "Concurrent-Login-User") {
				allowed.Add(1)
			}
		}()
	}

	close(start)
	wait.Wait()
	if got := allowed.Load(); got != limit {
		t.Fatalf("concurrent allowed attempts=%d, want exactly %d", got, limit)
	}
}
