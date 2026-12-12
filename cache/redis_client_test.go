package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/redis/go-redis/v9"
)

func setupTestClient(t *testing.T) *Client {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("skipping integration test; Redis not reachable on localhost:6379: %v", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(ctx).Err()
		_ = rdb.Close()
	})
	return NewClient(rdb)
}

func TestAtomicEmailReservationConcurrency(t *testing.T) {
	c := setupTestClient(t)
	ctx := context.Background()

	const goroutines = 20
	var successCount atomic.Int32
	var duplicateCount atomic.Int32
	var wg sync.WaitGroup

	for i := range goroutines {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			token := "tok-" + string(rune('A'+id))
			err := c.ReserveEmail(ctx, "job-101", "  Candidate@Example.COM ", token)
			if err == nil {
				successCount.Add(1)
			} else if errors.Is(err, ErrDuplicateApplication) {
				duplicateCount.Add(1)
			} else {
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if successCount.Load() != 1 {
		t.Fatalf("expected exactly 1 reservation to succeed, got %d", successCount.Load())
	}
	if duplicateCount.Load() != goroutines-1 {
		t.Fatalf("expected %d duplicate rejections, got %d", goroutines-1, duplicateCount.Load())
	}
}

func TestReserveConfirmAndRollbackLifecycle(t *testing.T) {
	c := setupTestClient(t)
	ctx := context.Background()

	// 1. Reserve and Rollback (simulating DB failure)
	if err := c.ReserveEmail(ctx, "job-202", "user@test.com", "req-1"); err != nil {
		t.Fatalf("reserve failed: %v", err)
	}
	if err := c.ReleaseEmail(ctx, "job-202", "user@test.com", "req-1"); err != nil {
		t.Fatalf("release failed: %v", err)
	}

	// 2. Retry after rollback should succeed, then Confirm
	if err := c.ReserveEmail(ctx, "job-202", "user@test.com", "req-2"); err != nil {
		t.Fatalf("second reserve failed: %v", err)
	}
	if err := c.ConfirmEmail(ctx, "job-202", "user@test.com", "req-2", "app-999"); err != nil {
		t.Fatalf("confirm failed: %v", err)
	}

	// 3. Subsequent attempt must fail as duplicate
	err := c.ReserveEmail(ctx, "job-202", "user@test.com", "req-3")
	if !errors.Is(err, ErrDuplicateApplication) {
		t.Fatalf("expected ErrDuplicateApplication after confirm, got %v", err)
	}
}