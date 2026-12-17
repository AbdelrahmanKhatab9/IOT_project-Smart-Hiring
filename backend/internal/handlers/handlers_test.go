package handlers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/config"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/queue"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/service"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

// --- In-memory fakes implementing service.Store, service.CVStore and service.RankingCache ---

type fakeStore struct {
	mu         sync.RWMutex
	jobs       map[int64]*models.Job
	apps       map[string]*models.Application
	changes    map[int64][]models.JobChange
	notes      map[string][]models.RecruiterNote
	activities map[string][]models.ActivityEntry
	nextSeq    int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		jobs:       map[int64]*models.Job{},
		apps:       map[string]*models.Application{},
		changes:    map[int64][]models.JobChange{},
		notes:      map[string][]models.RecruiterNote{},
		activities: map[string][]models.ActivityEntry{},
	}
}

func (f *fakeStore) CreateJob(_ context.Context, job *models.Job) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.jobs[job.JobID]; exists {
		return fmt.Errorf("job_id %d already exists", job.JobID)
	}
	now := time.Now().UTC()
	job.CreatedAt = now
	job.UpdatedAt = now
	cp := *job
	f.jobs[job.JobID] = &cp
	return nil
}

func (f *fakeStore) GetJob(_ context.Context, jobID int64) (*models.Job, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	job, ok := f.jobs[jobID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *job
	var count int64
	for _, a := range f.apps {
		if a.JobID == jobID {
			count++
		}
	}
	cp.ApplicationsCount = count
	return &cp, nil
}

func (f *fakeStore) JobsByIDs(_ context.Context, ids []int64) (map[int64]*models.Job, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[int64]*models.Job, len(ids))
	for _, id := range ids {
		if j, ok := f.jobs[id]; ok {
			cp := *j
			out[id] = &cp
		}
	}
	return out, nil
}

func (f *fakeStore) ListJobs(_ context.Context, status, search string, limit, offset int) ([]models.Job, int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var all []models.Job
	for _, j := range f.jobs {
		if status != "" && !strings.EqualFold(j.Status, status) {
			continue
		}
		if search != "" {
			s := strings.ToLower(search)
			if !strings.Contains(strings.ToLower(j.Title), s) && !strings.Contains(strings.ToLower(j.Description), s) {
				continue
			}
		}
		cp := *j
		for _, a := range f.apps {
			if a.JobID == j.JobID {
				cp.ApplicationsCount++
			}
		}
		all = append(all, cp)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].JobID > all[j].JobID })
	total := int64(len(all))
	if offset >= len(all) {
		return []models.Job{}, total, nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], total, nil
}

func (f *fakeStore) UpdateJob(_ context.Context, job *models.Job) (int, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.jobs[job.JobID]
	if !ok {
		return 0, time.Time{}, repository.ErrNotFound
	}
	cp := *job
	cp.Version = cur.Version + 1
	cp.UpdatedAt = time.Now().UTC()
	cp.CreatedAt = cur.CreatedAt
	f.jobs[job.JobID] = &cp
	return cp.Version, cp.UpdatedAt, nil
}

func (f *fakeStore) CloseJob(_ context.Context, jobID int64) (int, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.jobs[jobID]
	if !ok {
		return 0, time.Time{}, repository.ErrNotFound
	}
	if cur.Status != models.JobClosed {
		cur.Status = models.JobClosed
		cur.Version++
		cur.UpdatedAt = time.Now().UTC()
	}
	return cur.Version, cur.UpdatedAt, nil
}

func (f *fakeStore) ReopenJob(_ context.Context, jobID int64) (int, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.jobs[jobID]
	if !ok {
		return 0, time.Time{}, repository.ErrNotFound
	}
	if cur.Status != models.JobOpen {
		cur.Status = models.JobOpen
		cur.Version++
		cur.UpdatedAt = time.Now().UTC()
	}
	return cur.Version, cur.UpdatedAt, nil
}

func (f *fakeStore) DeleteJob(_ context.Context, jobID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.jobs[jobID]; !ok {
		return repository.ErrNotFound
	}
	delete(f.jobs, jobID)
	for id, app := range f.apps {
		if app.JobID == jobID {
			delete(f.apps, id)
		}
	}
	delete(f.changes, jobID)
	return nil
}

func (f *fakeStore) CreateApplication(_ context.Context, app *models.Application) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.apps[app.ApplicationID]; exists {
		return repository.ErrDuplicateApplication
	}
	for _, existing := range f.apps {
		if existing.JobID == app.JobID && strings.EqualFold(existing.Email, app.Email) {
			return repository.ErrDuplicateApplication
		}
	}
	cp := *app
	f.apps[app.ApplicationID] = &cp
	return nil
}

func (f *fakeStore) GetApplication(_ context.Context, applicationID string) (*models.Application, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	app, ok := f.apps[applicationID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *app
	return &cp, nil
}

func (f *fakeStore) GetApplicationForJob(_ context.Context, jobID int64, applicationID string) (*models.Application, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	app, ok := f.apps[applicationID]
	if !ok || app.JobID != jobID {
		return nil, repository.ErrNotFound
	}
	cp := *app
	return &cp, nil
}

func (f *fakeStore) GetApplicationsByEmail(_ context.Context, email string) ([]models.Application, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]models.Application, 0)
	for _, a := range f.apps {
		if strings.EqualFold(a.Email, email) {
			out = append(out, *a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].AppliedAt.Equal(out[j].AppliedAt) {
			return out[i].AppliedAt.After(out[j].AppliedAt)
		}
		return out[i].ApplicationID < out[j].ApplicationID
	})
	if len(out) > 25 {
		out = out[:25]
	}
	return out, nil
}

func (f *fakeStore) ApplicationExists(_ context.Context, applicationID string) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	_, ok := f.apps[applicationID]
	return ok, nil
}

func (f *fakeStore) ListApplications(_ context.Context, jobID int64, filter repository.ApplicationFilter) ([]models.Application, int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var matched []models.Application
	for _, a := range f.apps {
		if jobID > 0 && a.JobID != jobID {
			continue
		}
		if !filter.IncludeKnockedOut && a.KnockedOut {
			continue
		}
		if filter.Search != "" {
			q := strings.ToLower(strings.TrimSpace(filter.Search))
			if !strings.Contains(strings.ToLower(a.Name), q) &&
				!strings.Contains(strings.ToLower(a.Email), q) &&
				!strings.Contains(strings.ToLower(a.ApplicationID), q) {
				continue
			}
		}
		if filter.Decision != "" && !strings.EqualFold(a.Decision, filter.Decision) {
			continue
		}
		if filter.ProcessingStatus != "" && !strings.EqualFold(a.ProcessingStatus, filter.ProcessingStatus) {
			continue
		}
		if filter.MinScore != nil && (a.Score == nil || *a.Score < *filter.MinScore) {
			continue
		}
		if filter.MaxScore != nil && (a.Score == nil || *a.Score > *filter.MaxScore) {
			continue
		}
		matched = append(matched, *a)
	}

	asc := strings.EqualFold(filter.Order, "asc")
	sort.Slice(matched, func(i, j int) bool {
		a, b := matched[i], matched[j]
		switch strings.ToLower(filter.Sort) {
		case "applied_at":
			if !a.AppliedAt.Equal(b.AppliedAt) {
				if asc {
					return a.AppliedAt.Before(b.AppliedAt)
				}
				return a.AppliedAt.After(b.AppliedAt)
			}
		case "name":
			if a.Name != b.Name {
				if asc {
					return a.Name < b.Name
				}
				return a.Name > b.Name
			}
		default:
			sa := -1.0
			if a.Score != nil {
				sa = *a.Score
			}
			sb := -1.0
			if b.Score != nil {
				sb = *b.Score
			}
			if sa != sb {
				if asc {
					return sa < sb
				}
				return sa > sb
			}
			if !a.AppliedAt.Equal(b.AppliedAt) {
				return a.AppliedAt.Before(b.AppliedAt)
			}
		}
		return a.ApplicationID < b.ApplicationID
	})

	total := int64(len(matched))
	if filter.Offset >= len(matched) {
		return []models.Application{}, total, nil
	}
	end := filter.Offset + filter.Limit
	if filter.Limit <= 0 || end > len(matched) {
		end = len(matched)
	}
	return matched[filter.Offset:end], total, nil
}

func (f *fakeStore) SaveScore(_ context.Context, u repository.ScoreUpdate) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	app, ok := f.apps[u.ApplicationID]
	if !ok || app.JobID != u.JobID {
		return false, nil
	}
	if app.ScoredVersion != nil && *app.ScoredVersion > u.JobVersion {
		return false, nil
	}
	now := time.Now().UTC()
	score := u.Score
	ver := u.JobVersion
	bd := u.Breakdown
	app.ProcessingStatus = models.StatusScored
	app.Score = &score
	app.Breakdown = &bd
	app.MatchedSkills = append([]string{}, u.MatchedSkills...)
	app.MissingSkills = append([]string{}, u.MissingSkills...)
	app.KnockedOut = u.KnockedOut
	app.ScoredVersion = &ver
	app.ScoredAt = &now
	app.Skills = append([]string{}, u.Skills...)
	app.YearsExperience = u.YearsExperience
	app.Education = u.Education
	return true, nil
}

func (f *fakeStore) MarkFailed(_ context.Context, applicationID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if app, ok := f.apps[applicationID]; ok && app.ProcessingStatus != models.StatusScored {
		app.ProcessingStatus = models.StatusFailed
	}
	return nil
}

func (f *fakeStore) SetDecision(_ context.Context, jobID int64, applicationID, decision, note string) (models.Application, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	app, ok := f.apps[applicationID]
	if !ok || app.JobID != jobID {
		return models.Application{}, repository.ErrNotFound
	}
	app.Decision = decision
	app.DecisionNote = note
	return *app, nil
}

func (f *fakeStore) AddApplicationNote(_ context.Context, note *models.RecruiterNote) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextSeq++
	note.ID = f.nextSeq
	note.CreatedAt = time.Now().UTC()
	f.notes[note.ApplicationID] = append([]models.RecruiterNote{*note}, f.notes[note.ApplicationID]...)
	return nil
}

func (f *fakeStore) ListApplicationNotes(_ context.Context, jobID int64, applicationID string) ([]models.RecruiterNote, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []models.RecruiterNote
	for _, n := range f.notes[applicationID] {
		if n.JobID == jobID {
			out = append(out, n)
		}
	}
	return out, nil
}

func (f *fakeStore) AddApplicationActivity(_ context.Context, entry *models.ActivityEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextSeq++
	entry.ID = f.nextSeq
	entry.CreatedAt = time.Now().UTC()
	f.activities[entry.ApplicationID] = append([]models.ActivityEntry{*entry}, f.activities[entry.ApplicationID]...)
	return nil
}

func (f *fakeStore) ListApplicationActivities(_ context.Context, jobID int64, applicationID string) ([]models.ActivityEntry, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []models.ActivityEntry
	for _, e := range f.activities[applicationID] {
		if e.JobID == jobID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeStore) ApplicationsByIDs(_ context.Context, jobID int64, ids []string) (map[string]models.Application, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[string]models.Application, len(ids))
	for _, id := range ids {
		if a, ok := f.apps[id]; ok && a.JobID == jobID {
			out[id] = *a
		}
	}
	return out, nil
}

func (f *fakeStore) ApplicationIDsForJob(_ context.Context, jobID int64) ([]string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var ids []string
	for _, a := range f.apps {
		if a.JobID == jobID {
			ids = append(ids, a.ApplicationID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func (f *fakeStore) InsertJobChange(_ context.Context, jobID int64, change models.JobChange) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, existing := range f.changes[jobID] {
		if existing.Seq == change.Seq {
			return nil
		}
	}
	f.changes[jobID] = append(f.changes[jobID], change)
	return nil
}

func (f *fakeStore) ListJobChanges(_ context.Context, jobID, afterSeq int64, limit int) ([]models.JobChange, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []models.JobChange
	for _, c := range f.changes[jobID] {
		if c.Seq > afterSeq {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) MaxChangeSeq(_ context.Context, jobID int64) (int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var max int64
	for _, c := range f.changes[jobID] {
		if c.Seq > max {
			max = c.Seq
		}
	}
	return max, nil
}

func (f *fakeStore) GlobalStats(_ context.Context) (models.GlobalStats, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var s models.GlobalStats
	s.Jobs = int64(len(f.jobs))
	for _, j := range f.jobs {
		if j.Status == models.JobOpen {
			s.OpenJobs++
		}
	}
	s.Applications = int64(len(f.apps))
	for _, a := range f.apps {
		switch a.ProcessingStatus {
		case models.StatusQueued:
			s.Queued++
		case models.StatusScored:
			s.Scored++
		case models.StatusFailed:
			s.Failed++
		}
	}
	return s, nil
}

func (f *fakeStore) ApplicationsCount(_ context.Context, jobID int64) (int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var n int64
	for _, a := range f.apps {
		if a.JobID == jobID {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) CountsByStatus(_ context.Context, jobID int64) (map[string]int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]int64{}
	for _, a := range f.apps {
		if a.JobID == jobID {
			out[a.ProcessingStatus]++
		}
	}
	return out, nil
}

func (f *fakeStore) CountsByDecision(_ context.Context, jobID int64) (map[string]int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]int64{}
	for _, a := range f.apps {
		if a.JobID == jobID {
			out[a.Decision]++
		}
	}
	return out, nil
}

func (f *fakeStore) CountsByEducation(_ context.Context, jobID int64) (map[string]int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]int64{}
	for _, a := range f.apps {
		if a.JobID == jobID {
			out[a.Education]++
		}
	}
	return out, nil
}

func (f *fakeStore) SkillCoverage(_ context.Context, jobID int64, limit int) (map[string]int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := map[string]int64{}
	for _, a := range f.apps {
		if a.JobID == jobID {
			for _, s := range a.Skills {
				if len(out) < limit || out[s] > 0 {
					out[s]++
				}
			}
		}
	}
	return out, nil
}

func (f *fakeStore) ScoreSummary(_ context.Context, jobID int64) (float64, float64, int64, map[string]int64, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	hist := make(map[string]int64, 10)
	for i := 0; i < 10; i++ {
		hist[fmt.Sprintf("%d", i)] = 0
	}
	var sum float64
	var knocked int64
	var scores []float64
	for _, a := range f.apps {
		if a.JobID == jobID && a.Score != nil {
			s := *a.Score
			sum += s
			scores = append(scores, s)
			b := int(s * 10 / 100)
			if b < 0 {
				b = 0
			} else if b > 9 {
				b = 9
			}
			hist[fmt.Sprintf("%d", b)]++
			if a.KnockedOut {
				knocked++
			}
		}
	}
	sort.Float64s(scores)
	avg, med := 0.0, 0.0
	if n := len(scores); n > 0 {
		avg = sum / float64(n)
		if n%2 == 1 {
			med = scores[n/2]
		} else {
			med = (scores[n/2-1] + scores[n/2]) / 2
		}
	}
	return avg, med, knocked, hist, nil
}

func (f *fakeStore) Health(context.Context) error { return nil }

type fakeCVStore struct {
	mu      sync.RWMutex
	docs    map[string]*models.CVDoc
	history []models.ExtractionHistory
}

func newFakeCVStore() *fakeCVStore {
	return &fakeCVStore{docs: map[string]*models.CVDoc{}}
}

func (f *fakeCVStore) Enabled() bool { return true }
func (f *fakeCVStore) SaveDocument(_ context.Context, doc *models.CVDoc) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *doc
	f.docs[doc.ApplicationID] = &cp
	return nil
}
func (f *fakeCVStore) GetDocument(_ context.Context, applicationID string) (*models.CVDoc, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	doc, ok := f.docs[applicationID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *doc
	return cp.WithExcerpt(400), nil
}
func (f *fakeCVStore) AppendHistory(_ context.Context, h *models.ExtractionHistory) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.history = append(f.history, *h)
	return nil
}
func (f *fakeCVStore) Health(context.Context) error { return nil }

type fakeCache struct {
	mu       sync.Mutex
	down     bool
	jobs     map[string][]byte
	emails   map[string]string
	boards   map[string]map[string]cache.BoardEntry
	versions map[string]int
	seqs     map[string]int64
	changes  map[string][]cache.Change
}

func newFakeCache() *fakeCache {
	return &fakeCache{
		jobs:     map[string][]byte{},
		emails:   map[string]string{},
		boards:   map[string]map[string]cache.BoardEntry{},
		versions: map[string]int{},
		seqs:     map[string]int64{},
		changes:  map[string][]cache.Change{},
	}
}

func (c *fakeCache) SetJobCache(_ context.Context, jobID string, payload any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return errors.New("redis down")
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	c.jobs[jobID] = b
	return nil
}

func (c *fakeCache) GetJobCache(_ context.Context, jobID string, dest any) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return false, errors.New("redis down")
	}
	b, ok := c.jobs[jobID]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(b, dest)
}

func (c *fakeCache) InvalidateJob(_ context.Context, jobID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.jobs, jobID)
	return nil
}

func (c *fakeCache) InvalidateApplication(context.Context, string) error { return nil }

func (c *fakeCache) ReserveEmail(_ context.Context, jobID, email, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return errors.New("redis down")
	}
	k := jobID + ":" + strings.ToLower(strings.TrimSpace(email))
	if _, exists := c.emails[k]; exists {
		return cache.ErrDuplicateApplication
	}
	c.emails[k] = "PENDING:" + token
	return nil
}

func (c *fakeCache) ConfirmEmail(_ context.Context, jobID, email, token, applicationID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := jobID + ":" + strings.ToLower(strings.TrimSpace(email))
	if c.emails[k] != "PENDING:"+token {
		return cache.ErrReservationMismatch
	}
	c.emails[k] = "CONFIRMED:" + applicationID
	return nil
}

func (c *fakeCache) ReleaseEmail(_ context.Context, jobID, email, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := jobID + ":" + strings.ToLower(strings.TrimSpace(email))
	if c.emails[k] == "PENDING:"+token {
		delete(c.emails, k)
	}
	return nil
}

func (c *fakeCache) ApplyScore(_ context.Context, r cache.ScoreResult) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return 0, errors.New("redis down")
	}
	if old, ok := c.versions[r.ApplicationID]; ok {
		if r.JobVersion < old || (!r.Force && r.JobVersion == old) {
			return 0, nil
		}
	}
	c.versions[r.ApplicationID] = r.JobVersion
	if c.boards[r.JobID] == nil {
		c.boards[r.JobID] = map[string]cache.BoardEntry{}
	}
	c.boards[r.JobID][r.ApplicationID] = cache.BoardEntry{
		ApplicationID: r.ApplicationID,
		Score:         r.Score,
		AppliedAtMS:   r.AppliedAt.UnixMilli(),
		KnockedOut:    r.KnockedOut,
	}
	c.seqs[r.JobID]++
	seq := c.seqs[r.JobID]
	c.changes[r.JobID] = append(c.changes[r.JobID], cache.Change{
		Seq:     seq,
		Type:    "SCORED",
		Payload: map[string]any{"application_id": r.ApplicationID, "score": r.Score},
		TS:      time.Now().UTC(),
	})
	return seq, nil
}

func (c *fakeCache) sortedBoard(jobID string, includeKnockedOut bool) []cache.BoardEntry {
	var entries []cache.BoardEntry
	for _, e := range c.boards[jobID] {
		if !includeKnockedOut && e.KnockedOut {
			continue
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Score != entries[j].Score {
			return entries[i].Score > entries[j].Score
		}
		if entries[i].AppliedAtMS != entries[j].AppliedAtMS {
			return entries[i].AppliedAtMS < entries[j].AppliedAtMS
		}
		return entries[i].ApplicationID < entries[j].ApplicationID
	})
	return entries
}

func (c *fakeCache) TopApplicationIDs(_ context.Context, jobID string, n int) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return nil, errors.New("redis down")
	}
	entries := c.sortedBoard(jobID, false)
	if len(entries) > n {
		entries = entries[:n]
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.ApplicationID)
	}
	return out, nil
}

func (c *fakeCache) Leaderboard(_ context.Context, jobID string, offset, limit int, includeKnockedOut bool) ([]cache.BoardEntry, int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return nil, 0, errors.New("redis down")
	}
	entries := c.sortedBoard(jobID, includeKnockedOut)
	total := int64(len(entries))
	if offset >= len(entries) {
		return []cache.BoardEntry{}, total, nil
	}
	end := offset + limit
	if end > len(entries) {
		end = len(entries)
	}
	return entries[offset:end], total, nil
}

func (c *fakeCache) Histogram(_ context.Context, _ string) (map[string]int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return nil, errors.New("redis down")
	}
	return map[string]int64{}, nil
}

func (c *fakeCache) AppendChange(_ context.Context, jobID, changeType string, payload map[string]any) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return 0, errors.New("redis down")
	}
	c.seqs[jobID]++
	seq := c.seqs[jobID]
	c.changes[jobID] = append(c.changes[jobID], cache.Change{
		Seq:     seq,
		Type:    changeType,
		Payload: payload,
		TS:      time.Now().UTC(),
	})
	return seq, nil
}

func (c *fakeCache) ReadChanges(_ context.Context, jobID string, afterSeq int64, limit int64) ([]cache.Change, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return nil, errors.New("redis down")
	}
	var out []cache.Change
	for _, ch := range c.changes[jobID] {
		if ch.Seq > afterSeq {
			out = append(out, ch)
		}
	}
	if int64(len(out)) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (c *fakeCache) CurrentSeq(_ context.Context, jobID string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return 0, errors.New("redis down")
	}
	return c.seqs[jobID], nil
}

func (c *fakeCache) Ping(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return errors.New("redis down")
	}
	return nil
}

// --- Test harness ---

type testEnv struct {
	handler http.Handler
	svc     *service.Service
	store   *fakeStore
	cv      *fakeCVStore
	cache   *fakeCache
	broker  *queue.MemoryBroker
	cancel  context.CancelFunc
}

func newTestEnv(t *testing.T, auth bool) *testEnv {
	t.Helper()
	cfg := config.Load()
	cfg.AuthEnabled = auth
	cfg.APIKey = "secret-test-key"
	cfg.QueueDriver = "memory"
	cfg.UploadDir = ""

	store := newFakeStore()
	cvStore := newFakeCVStore()
	rc := newFakeCache()
	broker := queue.NewMemoryBroker(2048)

	svc := service.NewWithDeps(cfg, store, cvStore, rc, broker)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = svc.RunWorker(ctx) }()

	t.Cleanup(func() {
		cancel()
		_ = broker.Close()
	})

	return &testEnv{
		handler: New(svc).Router(),
		svc:     svc,
		store:   store,
		cv:      cvStore,
		cache:   rc,
		broker:  broker,
		cancel:  cancel,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func decodeJSONMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode json %q: %v", string(body), err)
	}
	return m
}

func waitForScored(t *testing.T, env *testEnv, appID string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app, err := env.store.GetApplication(context.Background(), appID)
		if err == nil && (app.ProcessingStatus == models.StatusScored || app.ProcessingStatus == models.StatusFailed) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s to be scored", appID)
}

func seedJob(t *testing.T, env *testEnv, jobID int64, blind bool, topN int, headers ...string) {
	t.Helper()
	rec := env.doJSON(t, http.MethodPost, "/api/v1/jobs", map[string]any{
		"job_id":      jobID,
		"title":       "Senior Backend Engineer",
		"description": "Build Go, Kafka and Redis pipelines.",
		"required_skills": []map[string]any{
			{"name": "go", "weight": 5, "must_have": true},
			{"name": "kafka", "weight": 3, "must_have": false},
		},
		"nice_to_have_skills":  []string{"docker"},
		"min_years_experience": 3,
		"min_education":        "BACHELOR",
		"top_n":                topN,
		"blind_review":         blind,
		"weights":              map[string]any{"skills": 0.5, "experience": 0.2, "education": 0.1},
	}, headers...)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed job failed: %d %s", rec.Code, rec.Body.String())
	}
}

// --- Contract, Edge Case & Regression Tests ---

func TestJobCreateValidationAndLifecycle(t *testing.T) {
	env := newTestEnv(t, false)

	// Invalid weights sum 0.90 -> 400 VALIDATION_ERROR.
	rec := env.doJSON(t, http.MethodPost, "/api/v1/jobs", map[string]any{
		"job_id":          101,
		"title":           "Role",
		"description":     "Desc",
		"required_skills": []map[string]any{{"name": "go", "weight": 1}},
		"weights":         map[string]any{"skills": 0.4, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad weights status = %d, want 400", rec.Code)
	}
	errPayload := decodeJSONMap(t, rec.Body.Bytes())
	if errObj, _ := errPayload["error"].(map[string]any); errObj["code"] != "VALIDATION_ERROR" {
		t.Fatalf("unexpected error envelope: %v", errPayload)
	}

	// top_n out of range -> 400.
	rec = env.doJSON(t, http.MethodPost, "/api/v1/jobs", map[string]any{
		"job_id":          102,
		"title":           "Role",
		"description":     "Desc",
		"top_n":           101,
		"required_skills": []map[string]any{{"name": "go", "weight": 1}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("top_n=101 status = %d, want 400", rec.Code)
	}

	// Valid job with partial weights (text_similarity defaults to 0.2).
	seedJob(t, env, 2001, false, 15)

	// Duplicate job_id -> 409 CONFLICT.
	dup := env.doJSON(t, http.MethodPost, "/api/v1/jobs", map[string]any{
		"job_id":          2001,
		"title":           "Dup",
		"description":     "Dup",
		"required_skills": []map[string]any{{"name": "go", "weight": 1}},
	})
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicate job status = %d, want 409", dup.Code)
	}

	// GET public job omits weights, GET full job includes them.
	pub := env.doJSON(t, http.MethodGet, "/api/v1/jobs/2001/public", nil)
	if pub.Code != http.StatusOK {
		t.Fatalf("public job status = %d", pub.Code)
	}
	pubMap := decodeJSONMap(t, pub.Body.Bytes())
	if _, hasWeights := pubMap["weights"]; hasWeights {
		t.Fatal("public job must not expose weights")
	}

	// Close -> public job still 200 with status=CLOSED; submit returns 403 JOB_CLOSED.
	closed := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/close", nil)
	if closed.Code != http.StatusOK {
		t.Fatalf("close job status = %d", closed.Code)
	}
	sub := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/applications", map[string]any{
		"name": "Sara", "email": "sara@example.com", "cv_text": "Go developer",
	})
	if sub.Code != http.StatusForbidden {
		t.Fatalf("closed job submit status = %d, want 403", sub.Code)
	}
	if decodeJSONMap(t, sub.Body.Bytes())["error"].(map[string]any)["code"] != "JOB_CLOSED" {
		t.Fatalf("expected JOB_CLOSED code, got %s", sub.Body.String())
	}

	// Reopen via POST /reopen and PATCH/PUT update.
	if reopen := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/reopen", nil); reopen.Code != http.StatusOK {
		t.Fatalf("reopen status = %d", reopen.Code)
	}
	if put := env.doJSON(t, http.MethodPut, "/api/v1/jobs/2001", map[string]any{"title": "Staff Backend Engineer"}); put.Code != http.StatusOK {
		t.Fatalf("PUT update status = %d", put.Code)
	}

	// Unknown route returns JSON 404, not HTML/plain text.
	nf := env.doJSON(t, http.MethodGet, "/api/v1/does-not-exist", nil)
	if nf.Code != http.StatusNotFound || !strings.Contains(nf.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown route = %d %s %s", nf.Code, nf.Header().Get("Content-Type"), nf.Body.String())
	}
}

func TestSubmissionIdempotencyConcurrencyAndMultipart(t *testing.T) {
	env := newTestEnv(t, false)
	seedJob(t, env, 2001, false, 10)

	// 1. Concurrent duplicate email (20 goroutines) -> 1 accepted, 19 x 409 DUPLICATE_APPLICATION.
	var accepted, dupes atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/applications", map[string]any{
				"name":    "Concurrent User",
				"email":   "Race@Example.com",
				"cv_text": "Go Kafka developer with 4 years experience",
			})
			switch rec.Code {
			case http.StatusAccepted:
				accepted.Add(1)
			case http.StatusConflict:
				dupes.Add(1)
			default:
				t.Errorf("goroutine %d unexpected status %d: %s", idx, rec.Code, rec.Body.String())
			}
		}(i)
	}
	wg.Wait()
	if accepted.Load() != 1 || dupes.Load() != 19 {
		t.Fatalf("concurrent duplicate results: accepted=%d dupes=%d, want 1/19", accepted.Load(), dupes.Load())
	}

	// 2. Idempotent replay with same application_id + same payload -> 202; changed payload -> 409 CONFLICT.
	first := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/applications", map[string]any{
		"application_id": "app_idem_1",
		"name":           "Sara Ali",
		"email":          "sara@example.com",
		"cv_text":        "Go Kafka engineer 5 years",
		"skills":         []string{"go", "kafka"},
		"education":      "MASTER",
	})
	if first.Code != http.StatusAccepted {
		t.Fatalf("first submit = %d %s", first.Code, first.Body.String())
	}
	replay := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/applications", map[string]any{
		"application_id": "app_idem_1",
		"name":           "Sara Ali",
		"email":          "sara@example.com",
		"cv_text":        "Go Kafka engineer 5 years",
	})
	if replay.Code != http.StatusAccepted {
		t.Fatalf("idempotent replay = %d %s", replay.Code, replay.Body.String())
	}
	changed := env.doJSON(t, http.MethodPost, "/api/v1/jobs/2001/applications", map[string]any{
		"application_id": "app_idem_1",
		"name":           "Sara Ali",
		"email":          "sara@example.com",
		"cv_text":        "Completely different CV text",
	})
	if changed.Code != http.StatusConflict {
		t.Fatalf("changed payload replay = %d, want 409", changed.Code)
	}
	waitForScored(t, env, "app_idem_1")

	// 3. Multipart .txt upload + unreadable/empty PDF marked FAILED by worker.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("application_id", "app_mp_txt")
	_ = mw.WriteField("name", "Mona Fathy")
	_ = mw.WriteField("email", "mona@example.com")
	_ = mw.WriteField("skills", `["go","kafka"]`)
	_ = mw.WriteField("years_experience", "5")
	_ = mw.WriteField("education", "MASTER")
	fw, _ := mw.CreateFormFile("cv", "mona.txt")
	_, _ = fw.Write([]byte("Senior Go and Kafka engineer"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/2001/applications", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("multipart txt = %d %s", rec.Code, rec.Body.String())
	}
	waitForScored(t, env, "app_mp_txt")
	if app, _ := env.store.GetApplication(context.Background(), "app_mp_txt"); app.ProcessingStatus != models.StatusScored {
		t.Fatalf("expected SCORED, got %s", app.ProcessingStatus)
	}

	// Unsupported file type -> 415 UNSUPPORTED_MEDIA_TYPE.
	var badBody bytes.Buffer
	bmw := multipart.NewWriter(&badBody)
	_ = bmw.WriteField("name", "Bad")
	_ = bmw.WriteField("email", "bad@example.com")
	bfw, _ := bmw.CreateFormFile("cv", "avatar.png")
	_, _ = bfw.Write([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0xff})
	_ = bmw.Close()
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/2001/applications", &badBody)
	badReq.Header.Set("Content-Type", bmw.FormDataContentType())
	badRec := httptest.NewRecorder()
	env.handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("png upload = %d %s, want 415", badRec.Code, badRec.Body.String())
	}

	// Unreadable PDF -> 202 accepted, then worker marks FAILED.
	var pdfBody bytes.Buffer
	pmw := multipart.NewWriter(&pdfBody)
	_ = pmw.WriteField("application_id", "app_scanned_pdf")
	_ = pmw.WriteField("name", "Scanned User")
	_ = pmw.WriteField("email", "scan@example.com")
	pfw, _ := pmw.CreateFormFile("cv", "scan.pdf")
	_, _ = pfw.Write([]byte("%PDF-1.4\nnot-a-valid-pdf-stream"))
	_ = pmw.Close()
	pdfReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/2001/applications", &pdfBody)
	pdfReq.Header.Set("Content-Type", pmw.FormDataContentType())
	pdfRec := httptest.NewRecorder()
	env.handler.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusAccepted {
		t.Fatalf("unreadable pdf = %d %s", pdfRec.Code, pdfRec.Body.String())
	}
	waitForScored(t, env, "app_scanned_pdf")
	if app, _ := env.store.GetApplication(context.Background(), "app_scanned_pdf"); app.ProcessingStatus != models.StatusFailed {
		t.Fatalf("expected FAILED for unreadable PDF, got %s", app.ProcessingStatus)
	}
}

func TestLeaderboardOrderingFallbackAndBlindReviewInvariant(t *testing.T) {
	env := newTestEnv(t, false)
	seedJob(t, env, 3001, true, 5) // blind_review=true, top_n=5

	submit := func(id, name, email string, skills []string, appliedAt string) {
		rec := env.doJSON(t, http.MethodPost, "/api/v1/jobs/3001/applications", map[string]any{
			"application_id":   id,
			"name":             name,
			"email":            email,
			"phone":            "+201000000",
			"location":         "Cairo",
			"cv_text":          "Build Go, Kafka and Redis pipelines.",
			"skills":           skills,
			"years_experience": 5,
			"education":        "BACHELOR",
			"applied_at":       appliedAt,
		})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("submit %s = %d %s", id, rec.Code, rec.Body.String())
		}
		waitForScored(t, env, id)
	}

	// Tie score (both have go+kafka), earlier applied_at should rank first.
	submit("app_b", "Second", "b@example.com", []string{"go", "kafka"}, "2026-01-01T10:02:00Z")
	submit("app_a", "First", "a@example.com", []string{"go", "kafka"}, "2026-01-01T10:01:00Z")
	// Knocked out (missing must_have 'go').
	submit("app_ko", "Knocked", "ko@example.com", []string{"kafka"}, "2026-01-01T10:00:00Z")

	// Default leaderboard excludes knocked_out and enforces blind_review null invariant.
	lb := env.doJSON(t, http.MethodGet, "/api/v1/jobs/3001/leaderboard", nil)
	if lb.Code != http.StatusOK {
		t.Fatalf("leaderboard status = %d", lb.Code)
	}
	lbMap := decodeJSONMap(t, lb.Body.Bytes())
	items := lbMap["items"].([]any)
	if len(items) != 2 || int(lbMap["total"].(float64)) != 2 {
		t.Fatalf("expected 2 non-KO items, got %v", lbMap)
	}
	if items[0].(map[string]any)["application_id"] != "app_a" || items[1].(map[string]any)["application_id"] != "app_b" {
		t.Fatalf("wrong tie order: %v", items)
	}
	for _, rawItem := range items {
		it := rawItem.(map[string]any)
		if it["name"] != nil {
			t.Fatalf("blind review leaderboard leaked name=%v (expected null)", it["name"])
		}
	}

	// include_knocked_out=true includes app_ko.
	lbKO := env.doJSON(t, http.MethodGet, "/api/v1/jobs/3001/leaderboard?include_knocked_out=true", nil)
	if int(decodeJSONMap(t, lbKO.Body.Bytes())["total"].(float64)) != 3 {
		t.Fatalf("expected total=3 with include_knocked_out=true, got %s", lbKO.Body.String())
	}

	// Redis down -> PostgreSQL fallback returns identical tie order.
	env.cache.mu.Lock()
	env.cache.down = true
	env.cache.mu.Unlock()
	fb := env.doJSON(t, http.MethodGet, "/api/v1/jobs/3001/leaderboard", nil)
	if fb.Code != http.StatusOK {
		t.Fatalf("fallback leaderboard status = %d", fb.Code)
	}
	fbItems := decodeJSONMap(t, fb.Body.Bytes())["items"].([]any)
	if len(fbItems) != 2 || fbItems[0].(map[string]any)["application_id"] != "app_a" {
		t.Fatalf("fallback parity mismatch: %v", fbItems)
	}
	env.cache.mu.Lock()
	env.cache.down = false
	env.cache.mu.Unlock()

	// Blind-review invariant on GET /applications and GET /applications/{id}: name/email/phone/location MUST be JSON null.
	appsRec := env.doJSON(t, http.MethodGet, "/api/v1/jobs/3001/applications", nil)
	if appsRec.Code != http.StatusOK {
		t.Fatalf("list applications = %d", appsRec.Code)
	}
	for _, raw := range decodeJSONMap(t, appsRec.Body.Bytes())["items"].([]any) {
		m := raw.(map[string]any)
		for _, field := range []string{"name", "email", "phone", "location"} {
			if m[field] != nil {
				t.Fatalf("blind review list leaked %s=%v (must be null)", field, m[field])
			}
		}
	}
	detailRec := env.doJSON(t, http.MethodGet, "/api/v1/jobs/3001/applications/app_a", nil)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("detail = %d", detailRec.Code)
	}
	dm := decodeJSONMap(t, detailRec.Body.Bytes())
	for _, field := range []string{"name", "email", "phone", "location"} {
		if dm[field] != nil {
			t.Fatalf("blind review detail leaked %s=%v (must be null)", field, dm[field])
		}
	}

	// Invalid min_score > max_score -> 400 VALIDATION_ERROR.
	badFilter := env.doJSON(t, http.MethodGet, "/api/v1/jobs/3001/applications?min_score=90&max_score=10", nil)
	if badFilter.Code != http.StatusBadRequest {
		t.Fatalf("min_score > max_score = %d, want 400", badFilter.Code)
	}
}

func TestBatchDecisionsRescoreAndAuth(t *testing.T) {
	env := newTestEnv(t, true)
	const apiKey = "secret-test-key"

	// Recruiter route without key -> 401; wrong key -> 401.
	if r := env.doJSON(t, http.MethodGet, "/api/v1/jobs", nil); r.Code != http.StatusUnauthorized {
		t.Fatalf("no key status = %d, want 401", r.Code)
	}
	if r := env.doJSON(t, http.MethodGet, "/api/v1/jobs", nil, "X-API-Key", "wrong"); r.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key status = %d, want 401", r.Code)
	}
	// Public health works without key.
	if r := env.doJSON(t, http.MethodGet, "/api/v1/health", nil); r.Code != http.StatusOK {
		t.Fatalf("/api/v1/health with AUTH=1 failed: %d", r.Code)
	}

	// Seed job with API key.
	createRec := env.doJSON(t, http.MethodPost, "/api/v1/jobs", map[string]any{
		"job_id":          4001,
		"title":           "Platform Engineer",
		"description":     "Go and Kafka",
		"required_skills": []map[string]any{{"name": "go", "weight": 5, "must_have": true}},
	}, "X-API-Key", apiKey)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("authed create job = %d %s", createRec.Code, createRec.Body.String())
	}

	// Public candidate job & submit work without API key.
	if r := env.doJSON(t, http.MethodGet, "/api/v1/jobs/4001/public", nil); r.Code != http.StatusOK {
		t.Fatalf("public job without key = %d", r.Code)
	}

	// Batch with 2 valid + 1 duplicate.
	batchRec := env.doJSON(t, http.MethodPost, "/api/v1/jobs/4001/applications/batch", map[string]any{
		"applications": []map[string]any{
			{"application_id": "b1", "name": "A", "email": "a@ex.com", "cv_text": "Go engineer", "skills": []string{"go"}},
			{"application_id": "b2", "name": "B", "email": "b@ex.com", "cv_text": "Go engineer", "skills": []string{"go"}},
			{"application_id": "b3", "name": "Dup", "email": "a@ex.com", "cv_text": "Go engineer", "skills": []string{"go"}},
		},
	}, "X-API-Key", apiKey)
	if batchRec.Code != http.StatusAccepted {
		t.Fatalf("batch status = %d %s", batchRec.Code, batchRec.Body.String())
	}
	bm := decodeJSONMap(t, batchRec.Body.Bytes())
	if int(bm["accepted"].(float64)) != 2 || int(bm["rejected"].(float64)) != 1 {
		t.Fatalf("unexpected batch counts: %v", bm)
	}
	waitForScored(t, env, "b1")
	waitForScored(t, env, "b2")

	// Candidate status view works without API key.
	if st := env.doJSON(t, http.MethodGet, "/api/v1/applications/b1", nil); st.Code != http.StatusOK {
		t.Fatalf("candidate status without key = %d", st.Code)
	}

	// Decision: invalid enum -> 400; valid -> 200; cross-job -> 404.
	if d := env.doJSON(t, http.MethodPost, "/api/v1/jobs/4001/applications/b1/decision", map[string]any{"decision": "MAYBE"}, "X-API-Key", apiKey); d.Code != http.StatusBadRequest {
		t.Fatalf("invalid decision = %d, want 400", d.Code)
	}
	if d := env.doJSON(t, http.MethodPost, "/api/v1/jobs/4001/applications/b1/decision", map[string]any{"decision": "SHORTLISTED", "note": "Strong"}, "X-API-Key", apiKey); d.Code != http.StatusOK {
		t.Fatalf("valid decision = %d %s", d.Code, d.Body.String())
	}
	if d := env.doJSON(t, http.MethodGet, "/api/v1/jobs/9999/applications/b1", nil, "X-API-Key", apiKey); d.Code != http.StatusNotFound {
		t.Fatalf("cross-job detail = %d, want 404", d.Code)
	}

	// Rescore job and check stats + analytics + dashboard HTML.
	if rs := env.doJSON(t, http.MethodPost, "/api/v1/jobs/4001/rescore", nil, "X-API-Key", apiKey); rs.Code != http.StatusAccepted {
		t.Fatalf("rescore = %d", rs.Code)
	}
	if js := env.doJSON(t, http.MethodGet, "/api/v1/jobs/4001/stats", nil, "X-API-Key", apiKey); js.Code != http.StatusOK {
		t.Fatalf("job stats = %d", js.Code)
	}
	if an := env.doJSON(t, http.MethodGet, "/api/v1/jobs/4001/analytics", nil, "X-API-Key", apiKey); an.Code != http.StatusOK {
		t.Fatalf("analytics = %d", an.Code)
	}
	if db := env.doJSON(t, http.MethodGet, "/dashboard/4001", nil); db.Code != http.StatusOK || !strings.Contains(db.Body.String(), "4001") {
		t.Fatalf("dashboard = %d", db.Code)
	}
}

type sseFrame struct {
	ID    string
	Event string
	Data  string
}

func readSSEFrames(t *testing.T, r io.Reader, count int) []sseFrame {
	t.Helper()
	scanner := bufio.NewScanner(r)
	var frames []sseFrame
	var cur sseFrame
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if cur.Event != "" || cur.Data != "" || cur.ID != "" {
				frames = append(frames, cur)
				cur = sseFrame{}
				if len(frames) >= count {
					return frames
				}
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if v, ok := strings.CutPrefix(line, "id: "); ok {
			cur.ID = v
		} else if v, ok := strings.CutPrefix(line, "event: "); ok {
			cur.Event = v
		} else if v, ok := strings.CutPrefix(line, "data: "); ok {
			cur.Data = v
		}
	}
	return frames
}

func TestSSEStreamStatsAndReconnectionReplay(t *testing.T) {
	env := newTestEnv(t, true)
	const apiKey = "secret-test-key"
	seedJob(t, env, 5001, false, 10, "X-API-Key", apiKey)

	// Submit and score one application, then record two decisions to advance seq.
	sub := env.doJSON(t, http.MethodPost, "/api/v1/jobs/5001/applications", map[string]any{
		"application_id": "sse_1",
		"name":           "Lina Samir",
		"email":          "lina@example.com",
		"cv_text":        "Go Kafka engineer",
		"skills":         []string{"go", "kafka"},
	})
	if sub.Code != http.StatusAccepted {
		t.Fatalf("submit = %d", sub.Code)
	}
	waitForScored(t, env, "sse_1")
	_ = env.doJSON(t, http.MethodPost, "/api/v1/jobs/5001/applications/sse_1/decision", map[string]any{"decision": "SHORTLISTED"}, "X-API-Key", apiKey)
	_ = env.doJSON(t, http.MethodPost, "/api/v1/jobs/5001/applications/sse_1/decision", map[string]any{"decision": "HIRED"}, "X-API-Key", apiKey)

	// Ensure APPLICATION_SCORED is never persisted in durable job_changes.
	durable, _ := env.store.ListJobChanges(context.Background(), 5001, 0, 100)
	for _, ch := range durable {
		if ch.Type == models.ChangeScored {
			t.Fatalf("durable job_changes must not contain %s", ch.Type)
		}
	}

	srv := httptest.NewServer(env.handler)
	defer srv.Close()

	// Connect without Last-Event-ID -> first frame is STATS, followed by monotonic IDs.
	ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel1()
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, srv.URL+"/api/v1/jobs/5001/stream", nil)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("sse connect 1: %v", err)
	}
	frames1 := readSSEFrames(t, resp1.Body, 4)
	_ = resp1.Body.Close()

	if len(frames1) < 3 {
		t.Fatalf("expected >= 3 SSE frames, got %+v", frames1)
	}
	if frames1[0].Event != "STATS" {
		t.Fatalf("first frame must be STATS, got %+v", frames1[0])
	}
	var lastID int64
	seen1 := map[string]bool{}
	for _, f := range frames1[1:] {
		id, err := strconv.ParseInt(f.ID, 10, 64)
		if err != nil || id <= lastID {
			t.Fatalf("non-monotonic SSE id %q (prev %d)", f.ID, lastID)
		}
		if seen1[f.ID] {
			t.Fatalf("duplicate SSE id %q", f.ID)
		}
		seen1[f.ID] = true
		lastID = id
	}

	// Advance stream while disconnected, then reconnect with Last-Event-ID.
	_ = env.doJSON(t, http.MethodPost, "/api/v1/jobs/5001/applications/sse_1/decision", map[string]any{"decision": "NEW"}, "X-API-Key", apiKey)

	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	req2, _ := http.NewRequestWithContext(ctx2, http.MethodGet, srv.URL+"/api/v1/jobs/5001/stream", nil)
	req2.Header.Set("Last-Event-ID", strconv.FormatInt(lastID, 10))
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("sse connect 2: %v", err)
	}
	frames2 := readSSEFrames(t, resp2.Body, 2)
	_ = resp2.Body.Close()

	if len(frames2) < 2 || frames2[0].Event != "STATS" {
		t.Fatalf("reconnect frames = %+v", frames2)
	}
	replayedID, _ := strconv.ParseInt(frames2[1].ID, 10, 64)
	if replayedID <= lastID || seen1[frames2[1].ID] {
		t.Fatalf("replayed frame id %q should be strictly greater than %d and not duplicated", frames2[1].ID, lastID)
	}
}

func TestAdminAuthPublicJobsAllAppsAndDelete(t *testing.T) {
	env := newTestEnv(t, true)

	// Bad credentials -> 401
	badLogin := env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "admin",
		"password": "wrong",
	})
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("bad login = %d, want 401", badLogin.Code)
	}

	// Good credentials -> 200 with api_key
	login := env.doJSON(t, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "admin",
		"password": env.svc.Config().AdminPassword,
	})
	if login.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", login.Code, login.Body.String())
	}
	loginPayload := decodeJSONMap(t, login.Body.Bytes())
	key, _ := loginPayload["api_key"].(string)
	if key == "" {
		t.Fatalf("expected non-empty api_key, got %+v", loginPayload)
	}

	// Admin endpoints reject missing X-API-Key
	if rec := env.doJSON(t, http.MethodGet, "/api/v1/jobs", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /jobs = %d, want 401", rec.Code)
	}
	if rec := env.doJSON(t, http.MethodGet, "/api/v1/applications", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /applications = %d, want 401", rec.Code)
	}

	// Create open job and closed job
	seedJob(t, env, 6001, false, 10, "X-API-Key", key)
	seedJob(t, env, 6002, false, 10, "X-API-Key", key)
	_ = env.doJSON(t, http.MethodPost, "/api/v1/jobs/6002/close", nil, "X-API-Key", key)

	// Public jobs lists only open jobs without weights
	pub := env.doJSON(t, http.MethodGet, "/api/v1/public/jobs", nil)
	if pub.Code != http.StatusOK {
		t.Fatalf("GET /public/jobs = %d: %s", pub.Code, pub.Body.String())
	}
	pubBody := decodeJSONMap(t, pub.Body.Bytes())
	items, _ := pubBody["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 open public job, got %d (%s)", len(items), pub.Body.String())
	}
	firstJob := items[0].(map[string]any)
	if _, hasWeights := firstJob["weights"]; hasWeights {
		t.Fatalf("public job leaked weights: %+v", firstJob)
	}

	// Candidate submits application publicly
	sub := env.doJSON(t, http.MethodPost, "/api/v1/jobs/6001/applications", map[string]any{
		"application_id": "pub_6001",
		"name":           "Public Candidate",
		"email":          "pub@example.com",
		"cv_text":        "Go Redis Kafka engineer",
		"skills":         []string{"go", "redis"},
	})
	if sub.Code != http.StatusAccepted {
		t.Fatalf("submit = %d: %s", sub.Code, sub.Body.String())
	}
	waitForScored(t, env, "pub_6001")

	// Admin lists all applications across jobs
	allApps := env.doJSON(t, http.MethodGet, "/api/v1/applications", nil, "X-API-Key", key)
	if allApps.Code != http.StatusOK {
		t.Fatalf("GET /applications = %d: %s", allApps.Code, allApps.Body.String())
	}
	appsBody := decodeJSONMap(t, allApps.Body.Bytes())
	appItems, _ := appsBody["items"].([]any)
	if len(appItems) != 1 || appItems[0].(map[string]any)["job_title"] == "" {
		t.Fatalf("expected 1 application with job_title, got %s", allApps.Body.String())
	}

	// Admin deletes job
	del := env.doJSON(t, http.MethodDelete, "/api/v1/jobs/6001", nil, "X-API-Key", key)
	if del.Code != http.StatusOK {
		t.Fatalf("DELETE /jobs/6001 = %d: %s", del.Code, del.Body.String())
	}
	if getAfter := env.doJSON(t, http.MethodGet, "/api/v1/jobs/6001", nil, "X-API-Key", key); getAfter.Code != http.StatusNotFound {
		t.Fatalf("GET after delete = %d, want 404", getAfter.Code)
	}
}

func TestShortReferenceCodeAndEmailLookup(t *testing.T) {
	env := newTestEnv(t, false)
	seedJob(t, env, 7001, false, 10)
	seedJob(t, env, 7002, false, 10)

	// Omitting application_id generates a short readable APP-XXXXXXXX code.
	sub1 := env.doJSON(t, http.MethodPost, "/api/v1/jobs/7001/applications", map[string]any{
		"name":    "Alex Morgan",
		"email":   "Alex.Morgan@Example.COM",
		"cv_text": "Go developer with Redis experience",
		"skills":  []string{"go", "redis"},
	})
	if sub1.Code != http.StatusAccepted {
		t.Fatalf("submit 1 = %d: %s", sub1.Code, sub1.Body.String())
	}
	res1 := decodeJSONMap(t, sub1.Body.Bytes())
	ref1, _ := res1["application_id"].(string)
	matched, _ := regexp.MatchString(`^APP-[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{8}$`, ref1)
	if !matched {
		t.Fatalf("generated application_id = %q, want ^APP-[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{8}$", ref1)
	}

	// Second submission for another job gets its own short code.
	sub2 := env.doJSON(t, http.MethodPost, "/api/v1/jobs/7002/applications", map[string]any{
		"name":    "Alex Morgan",
		"email":   "alex.morgan@example.com",
		"cv_text": "Go developer with PostgreSQL experience",
		"skills":  []string{"go"},
	})
	if sub2.Code != http.StatusAccepted {
		t.Fatalf("submit 2 = %d: %s", sub2.Code, sub2.Body.String())
	}
	ref2, _ := decodeJSONMap(t, sub2.Body.Bytes())["application_id"].(string)
	if ref2 == "" || ref2 == ref1 {
		t.Fatalf("expected distinct second reference code, got %q (first %q)", ref2, ref1)
	}

	waitForScored(t, env, ref1)
	waitForScored(t, env, ref2)

	// Candidate lookup accepts lowercase reference code and returns job_title.
	lowerStatus := env.doJSON(t, http.MethodGet, "/api/v1/applications/"+strings.ToLower(ref1), nil)
	if lowerStatus.Code != http.StatusOK {
		t.Fatalf("lowercase status lookup = %d: %s", lowerStatus.Code, lowerStatus.Body.String())
	}
	lowerMap := decodeJSONMap(t, lowerStatus.Body.Bytes())
	if lowerMap["application_id"] != ref1 {
		t.Fatalf("status application_id = %v, want %s", lowerMap["application_id"], ref1)
	}
	if lowerMap["job_title"] == "" {
		t.Fatalf("expected job_title in status response, got %+v", lowerMap)
	}

	// Email lookup returns both applications without sensitive contact/CV fields.
	lookup := env.doJSON(t, http.MethodGet, "/api/v1/applications/lookup?email=Alex.Morgan@example.com", nil)
	if lookup.Code != http.StatusOK {
		t.Fatalf("email lookup = %d: %s", lookup.Code, lookup.Body.String())
	}
	lookupBody := decodeJSONMap(t, lookup.Body.Bytes())
	if lookupBody["email"] != "alex.morgan@example.com" {
		t.Fatalf("normalized email = %v, want alex.morgan@example.com", lookupBody["email"])
	}
	apps, _ := lookupBody["applications"].([]any)
	if len(apps) != 2 {
		t.Fatalf("expected 2 applications from email lookup, got %d (%s)", len(apps), lookup.Body.String())
	}
	firstApp := apps[0].(map[string]any)
	if _, leaksEmail := firstApp["email"]; leaksEmail {
		t.Fatalf("lookup status entry leaked email field: %+v", firstApp)
	}

	// Invalid email is rejected with 400.
	badLookup := env.doJSON(t, http.MethodGet, "/api/v1/applications/lookup?email=not-an-email", nil)
	if badLookup.Code != http.StatusBadRequest {
		t.Fatalf("invalid email lookup = %d, want 400", badLookup.Code)
	}
}

func TestDecisionNoteInTrackerAndFullCVDownload(t *testing.T) {
	cfg := config.Load()
	cfg.AuthEnabled = false
	cfg.QueueDriver = "memory"
	cfg.UploadDir = t.TempDir()

	store := newFakeStore()
	cvStore := newFakeCVStore()
	rc := newFakeCache()
	broker := queue.NewMemoryBroker(128)
	svc := service.NewWithDeps(cfg, store, cvStore, rc, broker)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = svc.RunWorker(ctx) }()
	t.Cleanup(func() {
		cancel()
		_ = broker.Close()
	})

	env := &testEnv{
		handler: New(svc).Router(),
		svc:     svc,
		store:   store,
		cv:      cvStore,
		cache:   rc,
		broker:  broker,
		cancel:  cancel,
	}
	seedJob(t, env, 8001, false, 10)

	longCV := strings.Repeat("Go distributed backend microservices Kafka PostgreSQL. ", 25) + "UNIQUE_END_MARKER"
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "Maya Lin")
	_ = mw.WriteField("email", "maya@example.com")
	_ = mw.WriteField("skills", "go,kafka")
	fw, err := mw.CreateFormFile("cv", "maya_resume.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = fw.Write([]byte(longCV))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/8001/applications", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	sub := httptest.NewRecorder()
	env.handler.ServeHTTP(sub, req)
	if sub.Code != http.StatusAccepted {
		t.Fatalf("multipart submit = %d: %s", sub.Code, sub.Body.String())
	}
	appID, _ := decodeJSONMap(t, sub.Body.Bytes())["application_id"].(string)
	waitForScored(t, env, appID)

	// Admin profile returns full untruncated CV text + downloadable metadata.
	detail := env.doJSON(t, http.MethodGet, "/api/v1/jobs/8001/applications/"+appID, nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail = %d: %s", detail.Code, detail.Body.String())
	}
	dm := decodeJSONMap(t, detail.Body.Bytes())
	cvText, _ := dm["cv_text"].(string)
	if !strings.Contains(cvText, "UNIQUE_END_MARKER") {
		t.Fatalf("expected full cv_text without truncation, got len=%d", len(cvText))
	}
	cvMeta, _ := dm["cv"].(map[string]any)
	if cvMeta == nil || cvMeta["downloadable"] != true {
		t.Fatalf("expected downloadable=true cv metadata, got %+v", cvMeta)
	}
	fullText, _ := cvMeta["full_text"].(string)
	if !strings.Contains(fullText, "UNIQUE_END_MARKER") {
		t.Fatalf("expected full_text in cv metadata, got len=%d", len(fullText))
	}

	// Admin CV download endpoint returns original uploaded bytes with attachment header.
	dlRec := env.doJSON(t, http.MethodGet, "/api/v1/jobs/8001/applications/"+appID+"/cv", nil)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("download cv = %d: %s", dlRec.Code, dlRec.Body.String())
	}
	if !strings.Contains(dlRec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("expected attachment Content-Disposition, got %q", dlRec.Header().Get("Content-Disposition"))
	}
	if dlRec.Body.String() != longCV {
		t.Fatalf("downloaded body mismatch: got len=%d want len=%d", dlRec.Body.Len(), len(longCV))
	}

	// Admin decision message appears in candidate tracker and email lookup.
	reason := "Strong Go systems background; moving forward to final round."
	dec := env.doJSON(t, http.MethodPost, "/api/v1/jobs/8001/applications/"+appID+"/decision", map[string]any{
		"decision": "SHORTLISTED",
		"note":     reason,
	})
	if dec.Code != http.StatusOK {
		t.Fatalf("decision = %d: %s", dec.Code, dec.Body.String())
	}
	if decMap := decodeJSONMap(t, dec.Body.Bytes()); decMap["decision_note"] != reason {
		t.Fatalf("decision response note = %v, want %q", decMap["decision_note"], reason)
	}

	statusRec := env.doJSON(t, http.MethodGet, "/api/v1/applications/"+appID, nil)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("candidate status = %d: %s", statusRec.Code, statusRec.Body.String())
	}
	if stMap := decodeJSONMap(t, statusRec.Body.Bytes()); stMap["decision_note"] != reason {
		t.Fatalf("tracker decision_note = %v, want %q", stMap["decision_note"], reason)
	}

	lookupRec := env.doJSON(t, http.MethodGet, "/api/v1/applications/lookup?email=maya@example.com", nil)
	if lookupRec.Code != http.StatusOK {
		t.Fatalf("lookup = %d: %s", lookupRec.Code, lookupRec.Body.String())
	}
	items, _ := decodeJSONMap(t, lookupRec.Body.Bytes())["applications"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["decision_note"] != reason {
		t.Fatalf("lookup decision_note mismatch: %+v", items)
	}
}

func TestRecruiterNotesActivityAndCompare(t *testing.T) {
	env := newTestEnv(t, false)
	seedJob(t, env, 8002, false, 10)

	// Submit two candidates and wait for scoring.
	s1 := env.doJSON(t, http.MethodPost, "/api/v1/jobs/8002/applications", map[string]any{
		"name": "Omar Adel", "email": "omar@example.com", "skills": []string{"go", "kafka", "redis"},
		"years_experience": 6, "education": "MASTER", "cv_text": "Go Kafka Redis distributed backend.",
	})
	if s1.Code != http.StatusAccepted {
		t.Fatalf("submit 1 = %d", s1.Code)
	}
	id1, _ := decodeJSONMap(t, s1.Body.Bytes())["application_id"].(string)

	s2 := env.doJSON(t, http.MethodPost, "/api/v1/jobs/8002/applications", map[string]any{
		"name": "Nour Tarek", "email": "nour@example.com", "skills": []string{"go", "python"},
		"years_experience": 3, "education": "BACHELOR", "cv_text": "Go Python backend services.",
	})
	if s2.Code != http.StatusAccepted {
		t.Fatalf("submit 2 = %d", s2.Code)
	}
	id2, _ := decodeJSONMap(t, s2.Body.Bytes())["application_id"].(string)

	waitForScored(t, env, id1)
	waitForScored(t, env, id2)

	// Private recruiter note + actor-tracked decision appear in /notes and NOT on candidate tracker.
	nRec := env.doJSON(t, http.MethodPost, "/api/v1/jobs/8002/applications/"+id1+"/notes", map[string]any{
		"author":  "Ali Yehia",
		"content": "Interview scheduled.",
	})
	if nRec.Code != http.StatusCreated {
		t.Fatalf("add note = %d: %s", nRec.Code, nRec.Body.String())
	}
	dRec := env.doJSON(t, http.MethodPost, "/api/v1/jobs/8002/applications/"+id1+"/decision", map[string]any{
		"decision": "SHORTLISTED",
		"note":     "Strong technical background.",
		"actor":    "Ali Yehia",
	})
	if dRec.Code != http.StatusOK {
		t.Fatalf("decision = %d: %s", dRec.Code, dRec.Body.String())
	}

	notesRec := env.doJSON(t, http.MethodGet, "/api/v1/jobs/8002/applications/"+id1+"/notes", nil)
	if notesRec.Code != http.StatusOK {
		t.Fatalf("get notes = %d: %s", notesRec.Code, notesRec.Body.String())
	}
	nm := decodeJSONMap(t, notesRec.Body.Bytes())
	notes, _ := nm["notes"].([]any)
	acts, _ := nm["activities"].([]any)
	if len(notes) != 1 || notes[0].(map[string]any)["content"] != "Interview scheduled." {
		t.Fatalf("unexpected notes: %+v", nm)
	}
	if len(acts) != 2 || acts[0].(map[string]any)["action"] != "DECISION_CHANGED" || acts[0].(map[string]any)["actor"] != "Ali Yehia" {
		t.Fatalf("unexpected activities: %+v", acts)
	}

	// Private note must NOT appear on public candidate status endpoint.
	pubRec := env.doJSON(t, http.MethodGet, "/api/v1/applications/"+id1, nil)
	if strings.Contains(pubRec.Body.String(), "Interview scheduled.") {
		t.Fatalf("private note leaked on candidate tracker: %s", pubRec.Body.String())
	}

	// Side-by-side candidate comparison.
	cmpBad := env.doJSON(t, http.MethodGet, "/api/v1/jobs/8002/compare?ids="+id1, nil)
	if cmpBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when comparing <2 candidates, got %d", cmpBad.Code)
	}
	cmpRec := env.doJSON(t, http.MethodGet, "/api/v1/jobs/8002/compare?ids="+id1+","+id2, nil)
	if cmpRec.Code != http.StatusOK {
		t.Fatalf("compare = %d: %s", cmpRec.Code, cmpRec.Body.String())
	}
	cm := decodeJSONMap(t, cmpRec.Body.Bytes())
	cands, _ := cm["candidates"].([]any)
	if len(cands) != 2 || cands[0].(map[string]any)["application_id"] != id1 || cands[1].(map[string]any)["application_id"] != id2 {
		t.Fatalf("unexpected compare payload: %+v", cm)
	}
}
