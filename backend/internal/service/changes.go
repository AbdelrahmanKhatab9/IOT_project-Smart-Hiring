package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/httpx"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// ChangePage is the payload of GET /jobs/{job_id}/changes.
type ChangePage struct {
	JobID   int64          `json:"job_id"`
	Changes []models.Change `json:"changes"`
	LastSeq int64          `json:"last_seq"`
}

// Changes returns the change feed after a cursor. Redis Streams are the fast
// path; durable PostgreSQL rows fill the gaps (e.g. after a Redis flush).
func (s *Service) Changes(ctx context.Context, jobID, afterSeq int64, limit int) (*ChangePage, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	page := &ChangePage{JobID: jobID, Changes: []models.Change{}, LastSeq: afterSeq}
	bySeq := map[int64]models.Change{}
	var cacheErr error

	if s.cache != nil {
		entries, err := s.cache.ReadChanges(ctx, fmt.Sprintf("%d", jobID), afterSeq, int64(limit))
		if err != nil {
			cacheErr = err
		}
		for _, e := range entries {
			bySeq[e.Seq] = models.Change{
				Seq:     e.Seq,
				Type:    normalizeChangeType(e.Type),
				Payload: e.Payload,
				TS:      e.TS,
			}
		}
	}

	var dbErr error
	if s.db != nil {
		durable, err := s.db.ListJobChanges(ctx, jobID, afterSeq, limit)
		if err != nil {
			dbErr = err
		}
		for _, c := range durable {
			if _, exists := bySeq[c.Seq]; exists {
				continue
			}
			payload := map[string]any{}
			if len(c.Payload) > 0 {
				_ = json.Unmarshal(c.Payload, &payload)
			}
			bySeq[c.Seq] = models.Change{
				Seq:     c.Seq,
				Type:    normalizeChangeType(c.Type),
				Payload: payload,
				TS:      c.TS,
			}
		}
	}

	if cacheErr != nil && dbErr != nil {
		return nil, httpx.ErrUnavailable("change feed is unavailable: both Redis and PostgreSQL failed")
	}

	for _, c := range bySeq {
		page.Changes = append(page.Changes, c)
	}
	sort.Slice(page.Changes, func(i, j int) bool { return page.Changes[i].Seq < page.Changes[j].Seq })
	if len(page.Changes) > limit {
		page.Changes = page.Changes[:limit]
	}
	for _, c := range page.Changes {
		if c.Seq > page.LastSeq {
			page.LastSeq = c.Seq
		}
	}

	// The cursor must jump to the head even when the caller is caught up.
	if s.cache != nil {
		if raw, err := s.cache.CurrentSeq(ctx, fmt.Sprintf("%d", jobID)); err == nil && raw > page.LastSeq {
			page.LastSeq = raw
		}
	}
	if s.db != nil {
		if raw, err := s.db.MaxChangeSeq(ctx, jobID); err == nil && raw > page.LastSeq {
			page.LastSeq = raw
		}
	}
	return page, nil
}

// normalizeChangeType maps storage-level names to the public event contract.
func normalizeChangeType(t string) string {
	switch t {
	case "SCORED":
		return models.ChangeScored
	default:
		return t
	}
}
