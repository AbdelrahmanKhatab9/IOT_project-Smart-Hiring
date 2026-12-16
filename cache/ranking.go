package cache

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed scripts/apply_score.lua
var applyScoreLua string

var applyScoreScript = redis.NewScript(applyScoreLua)

// Check both against the API reference.
const (
	maxScore = 100
	topN     = 10
)

// ScoreResult is one scoring outcome from a worker.
type ScoreResult struct {
	JobID, ApplicationID string
	JobVersion           int
	Score                float64
	KnockedOut           bool
	AppliedAt            time.Time
	BreakdownJSON        string
	// Force allows re-applying an already-seen version (manual rescore).
	Force bool
}

// ApplyScore updates the ranking atomically. It returns the new change
// sequence, or 0 if the result was stale or already applied.
func (c *Client) ApplyScore(ctx context.Context, r ScoreResult) (int64, error) {
	job := JobKey(r.JobID)
	app := ApplicationKey(r.ApplicationID)
	keys := []string{
		app + ":score",
		job + ":leaderboard",
		job + ":knocked_out",
		job + ":counters",
		job + ":histogram",
		job + ":seq",
		job + ":changes",
		app,
	}
	knocked := 0
	if r.KnockedOut {
		knocked = 1
	}
	force := 0
	if r.Force {
		force = 1
	}
	return applyScoreScript.Run(ctx, c.rdb, keys,
		r.ApplicationID, r.JobVersion, r.Score, knocked,
		r.AppliedAt.UnixMilli(), r.BreakdownJSON, maxScore, topN, force,
	).Int64()
}