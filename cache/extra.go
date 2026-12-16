package cache

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed scripts/append_change.lua
var appendChangeLua string

var appendChangeScript = redis.NewScript(appendChangeLua)

// Change is a normalized change-feed entry read from Redis Streams.
type Change struct {
	Seq     int64          `json:"seq"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
	TS      time.Time      `json:"ts"`
}

// BoardEntry is one leaderboard member.
type BoardEntry struct {
	ApplicationID string
	Score         float64
	AppliedAtMS   int64
	KnockedOut    bool
}

// Counters are the per-job processing counters.
type Counters struct {
	Scored     int64
	KnockedOut int64
}

// AppendChange atomically increments the job sequence and appends to the change stream.
func (c *Client) AppendChange(ctx context.Context, jobID, changeType string, payload map[string]any) (int64, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	seqKey := fmt.Sprintf("job:%s:seq", strings.TrimSpace(jobID))
	streamKey := fmt.Sprintf("job:%s:changes", strings.TrimSpace(jobID))
	return appendChangeScript.Run(ctx, c.rdb, []string{seqKey, streamKey},
		changeType, string(raw), time.Now().UTC().Format(time.RFC3339Nano)).Int64()
}

// ReadChanges returns changes strictly after afterSeq, oldest first.
func (c *Client) ReadChanges(ctx context.Context, jobID string, afterSeq int64, limit int64) ([]Change, error) {
	streamKey := fmt.Sprintf("job:%s:changes", strings.TrimSpace(jobID))
	start := "-"
	if afterSeq > 0 {
		start = fmt.Sprintf("(%d-0", afterSeq)
	}
	entries, err := c.rdb.XRangeN(ctx, streamKey, start, "+", limit).Result()
	if err != nil {
		return nil, err
	}
	out := make([]Change, 0, len(entries))
	for _, e := range entries {
		seq := parseSeq(e.ID)
		ch := Change{Seq: seq, Type: stringField(e.Values, "type"), TS: parseTS(e.Values)}
		if raw, ok := e.Values["payload"].(string); ok && raw != "" {
			var payload map[string]any
			if json.Unmarshal([]byte(raw), &payload) == nil {
				ch.Payload = payload
			}
		}
		if ch.Payload == nil {
			ch.Payload = changePayload(e.Values)
		}
		out = append(out, ch)
	}
	return out, nil
}

func changePayload(values map[string]any) map[string]any {
	payload := make(map[string]any)
	for k, v := range values {
		if k == "type" || k == "ts" || k == "payload" {
			continue
		}
		if s, ok := v.(string); ok {
			if s == "" {
				continue
			}
			payload[k] = s
			continue
		}
		payload[k] = v
	}
	if len(payload) == 0 {
		return nil
	}
	return payload
}

func stringField(values map[string]any, key string) string {
	if v, ok := values[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	return ""
}

func parseSeq(id string) int64 {
	part := id
	if i := strings.IndexByte(id, '-'); i >= 0 {
		part = id[:i]
	}
	n, _ := strconv.ParseInt(part, 10, 64)
	return n
}

func parseTS(values map[string]any) time.Time {
	if s, ok := values["ts"].(string); ok {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
	}
	return time.Now().UTC()
}

// Leaderboard reads a page of the sorted leaderboard.
func (c *Client) Leaderboard(ctx context.Context, jobID string, offset, limit int, includeKnockedOut bool) ([]BoardEntry, int64, error) {
	board := fmt.Sprintf("job:%s:leaderboard", strings.TrimSpace(jobID))
	koBoard := fmt.Sprintf("job:%s:knocked_out", strings.TrimSpace(jobID))

	if !includeKnockedOut {
		members, err := c.rdb.ZRangeWithScores(ctx, board, int64(offset), int64(offset+limit-1)).Result()
		if err != nil {
			return nil, 0, err
		}
		total, err := c.rdb.ZCard(ctx, board).Result()
		if err != nil {
			return nil, 0, err
		}
		return boardEntries(members, false), total, nil
	}

	// Merge both boards, ordered by score desc, applied_at asc, id asc.
	main, err := c.rdb.ZRangeWithScores(ctx, board, 0, -1).Result()
	if err != nil {
		return nil, 0, err
	}
	ko, err := c.rdb.ZRangeWithScores(ctx, koBoard, 0, -1).Result()
	if err != nil {
		return nil, 0, err
	}
	entries := append(boardEntries(main, false), boardEntries(ko, true)...)
	sortBoard(entries)
	total := int64(len(entries))
	if offset >= len(entries) {
		return []BoardEntry{}, total, nil
	}
	end := offset + limit
	if end > len(entries) {
		end = len(entries)
	}
	return entries[offset:end], total, nil
}

func boardEntries(members []redis.Z, knockedOut bool) []BoardEntry {
	out := make([]BoardEntry, 0, len(members))
	for _, m := range members {
		member, ok := m.Member.(string)
		if !ok {
			continue
		}
		id, at := parseMember(member)
		score := -m.Score / 100
		if score < 0 {
			score = 0
		}
		out = append(out, BoardEntry{ApplicationID: id, Score: score, AppliedAtMS: at, KnockedOut: knockedOut})
	}
	return out
}

func parseMember(member string) (string, int64) {
	if i := strings.IndexByte(member, ':'); i >= 0 {
		at, _ := strconv.ParseInt(member[:i], 10, 64)
		return member[i+1:], at
	}
	return member, 0
}

func sortBoard(entries []BoardEntry) {
	// score desc, applied_at asc, application_id asc
	sortSlice(entries, func(a, b BoardEntry) bool {
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.AppliedAtMS != b.AppliedAtMS {
			return a.AppliedAtMS < b.AppliedAtMS
		}
		return a.ApplicationID < b.ApplicationID
	})
}

// sortSlice is a tiny insertion sort to avoid importing sort in call sites.
func sortSlice[T any](items []T, less func(a, b T) bool) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && less(items[j], items[j-1]); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// Counters returns the per-job counters (scored, knocked out).
func (c *Client) Counters(ctx context.Context, jobID string) (Counters, error) {
	key := fmt.Sprintf("job:%s:counters", strings.TrimSpace(jobID))
	vals, err := c.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return Counters{}, err
	}
	n := func(k string) int64 { v, _ := strconv.ParseInt(vals[k], 10, 64); return v }
	return Counters{Scored: n("scored"), KnockedOut: n("knocked_out")}, nil
}

// Histogram returns the 10 score buckets (0-9) as int64 counts.
func (c *Client) Histogram(ctx context.Context, jobID string) (map[string]int64, error) {
	key := fmt.Sprintf("job:%s:histogram", strings.TrimSpace(jobID))
	vals, err := c.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, 10)
	for i := 0; i < 10; i++ {
		k := strconv.Itoa(i)
		v, _ := strconv.ParseInt(vals[k], 10, 64)
		out[k] = v
	}
	return out, nil
}

// TopApplicationIDs returns the top N application IDs from the main board.
func (c *Client) TopApplicationIDs(ctx context.Context, jobID string, n int) ([]string, error) {
	key := fmt.Sprintf("job:%s:leaderboard", strings.TrimSpace(jobID))
	members, err := c.rdb.ZRange(ctx, key, 0, int64(n-1)).Result()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		id, _ := parseMember(m)
		ids = append(ids, id)
	}
	return ids, nil
}

// InvalidateJob removes cached job details (but not ranking data).
func (c *Client) InvalidateJob(ctx context.Context, jobID string) error {
	return c.rdb.Del(ctx, JobKey(jobID)).Err()
}

// InvalidateApplication removes a cached application projection.
func (c *Client) InvalidateApplication(ctx context.Context, appID string) error {
	return c.rdb.Del(ctx, ApplicationKey(appID)).Err()
}

// Ping reports Redis health.
func (c *Client) Ping(ctx context.Context) error { return c.rdb.Ping(ctx).Err() }

// CurrentSeq returns the latest change-feed sequence for a job (0 if unset).
func (c *Client) CurrentSeq(ctx context.Context, jobID string) (int64, error) {
	key := fmt.Sprintf("job:%s:seq", strings.TrimSpace(jobID))
	n, err := c.rdb.Get(ctx, key).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	return n, err
}

// Raw exposes the underlying client for advanced queries (stats, dashboards).
func (c *Client) Raw() *redis.Client { return c.rdb }
