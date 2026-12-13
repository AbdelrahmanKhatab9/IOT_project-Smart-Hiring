package cache

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestApplyScore(t *testing.T) {
	c := setupTestClient(t)
	ctx := context.Background()

	apply := func(id string, version int, score float64, ko bool, at int64) int64 {
		t.Helper()
		seq, err := c.ApplyScore(ctx, ScoreResult{
			JobID: "r1", ApplicationID: id, JobVersion: version, Score: score,
			KnockedOut: ko, AppliedAt: time.UnixMilli(at), BreakdownJSON: "{}",
		})
		if err != nil {
			t.Fatal(err)
		}
		return seq
	}
	check := func(want ...string) {
		t.Helper()
		members := c.rdb.ZRange(ctx, "job:r1:leaderboard", 0, -1).Val()
		got := []string{}
		for _, m := range members {
			got = append(got, m[14:])
		}
		if !slices.Equal(got, want) {
			t.Fatalf("leaderboard = %v, want %v", got, want)
		}
	}

	// A cached application string must not break the script.
	if err := c.SetApplicationCache(ctx, "a", map[string]string{"status": "QUEUED"}); err != nil {
		t.Fatal(err)
	}
	apply("b", 1, 80, false, 2000)
	apply("c", 1, 80, false, 1000)
	apply("a", 1, 80, false, 2000)
	apply("d", 1, 100, false, 1000)
	check("d", "c", "a", "b")
	if c.rdb.Exists(ctx, "app:a").Val() != 0 {
		t.Fatal("application cache was not invalidated")
	}

	if apply("d", 1, 100, false, 1000) != 0 {
		t.Fatal("redelivery was applied")
	}
	apply("d", 2, 50, false, 1000)
	if apply("d", 1, 99, false, 1000) != 0 {
		t.Fatal("stale version was applied")
	}
	apply("c", 2, 80, true, 1000)
	check("a", "b", "d")

	counters := c.rdb.HGetAll(ctx, "job:r1:counters").Val()
	if counters["scored"] != "4" || counters["knocked_out"] != "1" {
		t.Fatalf("counters = %v", counters)
	}
	total := 0
	for _, v := range c.rdb.HVals(ctx, "job:r1:histogram").Val() {
		n, _ := strconv.Atoi(v)
		total += n
	}
	if total != 4 {
		t.Fatalf("histogram total = %d", total)
	}

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.ApplyScore(ctx, ScoreResult{
				JobID: "r1", ApplicationID: "e", JobVersion: 1, Score: 10,
				AppliedAt: time.UnixMilli(3000),
			}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	check("a", "b", "d", "e")
	if n := c.rdb.XLen(ctx, "job:r1:changes").Val(); n != 7 {
		t.Fatalf("changes = %d, want 7", n)
	}
}