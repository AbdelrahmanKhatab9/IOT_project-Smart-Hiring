package models

import (
	"encoding/json"
	"time"
)

// Job status values.
const (
	JobOpen   = "OPEN"
	JobClosed = "CLOSED"
)

// Application processing status values.
const (
	StatusQueued = "QUEUED"
	StatusScored = "SCORED"
	StatusFailed = "FAILED"
)

// Recruiter decisions.
const (
	DecisionNew         = "NEW"
	DecisionShortlisted = "SHORTLISTED"
	DecisionRejected    = "REJECTED"
	DecisionHired       = "HIRED"
)

// Education levels, ordered.
const (
	EduNone       = "NONE"
	EduHighSchool = "HIGH_SCHOOL"
	EduBachelor   = "BACHELOR"
	EduMaster     = "MASTER"
	EduPhD        = "PHD"
)

// Change feed event types.
const (
	ChangeTop           = "TOP_CHANGED"
	ChangeDecision      = "DECISION_CHANGED"
	ChangeJobUpdated    = "JOB_UPDATED"
	ChangeRescore       = "RESCORE_COMPLETED"
	ChangeJobClosed     = "JOB_CLOSED"
	ChangeScored        = "APPLICATION_SCORED"
	ChangeApplicationKO = "APPLICATION_SCORED"
)

// SkillRequirement is one required skill with a weight and knockout flag.
type SkillRequirement struct {
	Name     string  `json:"name"`
	Weight   float64 `json:"weight"`
	MustHave bool    `json:"must_have"`
}

// Requirements describes the vacancy requirements.
type Requirements struct {
	RequiredSkills    []SkillRequirement `json:"required_skills"`
	NiceToHaveSkills  []string           `json:"nice_to_have_skills"`
	MinYearsExperience float64           `json:"min_years_experience"`
	MinEducation      string             `json:"min_education"`
}

// Weights are the scoring weights (must sum to 1.0 +/- 0.01).
type Weights struct {
	Skills         float64 `json:"skills"`
	Experience     float64 `json:"experience"`
	Education      float64 `json:"education"`
	TextSimilarity float64 `json:"text_similarity"`
}

// DefaultWeights mirror the specification.
func DefaultWeights() Weights {
	return Weights{Skills: 0.5, Experience: 0.2, Education: 0.1, TextSimilarity: 0.2}
}

// Sum returns the total weight.
func (w Weights) Sum() float64 {
	return w.Skills + w.Experience + w.Education + w.TextSimilarity
}

// Job is the authoritative vacancy record.
type Job struct {
	JobID             int64        `json:"job_id"`
	Title             string       `json:"title"`
	Description       string       `json:"description"`
	Location          string       `json:"location"`
	Remote            bool         `json:"remote"`
	Requirements      Requirements `json:"requirements"`
	Weights           Weights      `json:"weights"`
	TopN              int          `json:"top_n"`
	BlindReview       bool         `json:"blind_review"`
	Status            string       `json:"status"`
	Version           int          `json:"version"`
	ApplicationsCount int64        `json:"applications_count"`
	ClosesAt          *time.Time   `json:"closes_at"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

// IsOpen reports whether the job accepts applications.
func (j *Job) IsOpen() bool {
	if j.Status != JobOpen {
		return false
	}
	if j.ClosesAt != nil && time.Now().UTC().After(*j.ClosesAt) {
		return false
	}
	return true
}

// PublicJob is the candidate-facing projection (no scoring weights).
type PublicJob struct {
	JobID              int64              `json:"job_id"`
	Title              string             `json:"title"`
	Description        string             `json:"description"`
	Location           string             `json:"location"`
	Remote             bool               `json:"remote"`
	Status             string             `json:"status"`
	RequiredSkills     []SkillRequirement `json:"required_skills"`
	NiceToHaveSkills   []string           `json:"nice_to_have_skills"`
	MinYearsExperience float64            `json:"min_years_experience"`
	MinEducation       string             `json:"min_education"`
	ClosesAt           *time.Time         `json:"closes_at"`
}

// Public converts a Job into its public projection.
func (j *Job) Public() PublicJob {
	return PublicJob{
		JobID:              j.JobID,
		Title:              j.Title,
		Description:        j.Description,
		Location:           j.Location,
		Remote:             j.Remote,
		Status:             j.Status,
		RequiredSkills:     nonNilSkills(j.Requirements.RequiredSkills),
		NiceToHaveSkills:   nonNilStrings(j.Requirements.NiceToHaveSkills),
		MinYearsExperience: j.Requirements.MinYearsExperience,
		MinEducation:       j.Requirements.MinEducation,
		ClosesAt:           j.ClosesAt,
	}
}

// Breakdown is the explainable score calculation.
type Breakdown struct {
	Skills         float64 `json:"skills"`
	Experience     float64 `json:"experience"`
	Education      float64 `json:"education"`
	TextSimilarity float64 `json:"text_similarity"`
	Weights        Weights `json:"weights"`
	FinalScore     float64 `json:"final_score"`
}

// Application is the authoritative application record.
type Application struct {
	ApplicationID    string     `json:"application_id"`
	JobID            int64      `json:"job_id"`
	JobTitle         string     `json:"job_title,omitempty"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	Phone            string     `json:"phone"`
	Location         string     `json:"location"`
	CVText           string     `json:"cv_text,omitempty"`
	CVSHA256         string     `json:"-"`
	Skills           []string   `json:"skills"`
	YearsExperience  float64    `json:"years_experience"`
	Education        string     `json:"education"`
	ProcessingStatus string     `json:"processing_status"`
	Score            *float64   `json:"score"`
	Breakdown        *Breakdown `json:"breakdown"`
	MatchedSkills    []string   `json:"matched_skills"`
	MissingSkills    []string   `json:"missing_skills"`
	KnockedOut       bool       `json:"knocked_out"`
	Decision         string     `json:"decision"`
	DecisionNote     string     `json:"decision_note"`
	ScoredVersion    *int       `json:"-"`
	AppliedAt        time.Time  `json:"applied_at"`
	ScoredAt         *time.Time `json:"scored_at"`
	CVDoc            *CVDoc     `json:"cv,omitempty"`

	// Blind review masks identity for recruiter-facing output.
	Masked bool `json:"-"`
}

// MaskIdentity removes personally identifying fields for blind review.
func (a *Application) MaskIdentity() {
	a.Masked = true
	a.Name = ""
	a.Email = ""
	a.Phone = ""
	a.Location = ""
}

// MarshalJSON ensures masked blind-review identity fields serialize as null.
func (a Application) MarshalJSON() ([]byte, error) {
	type alias Application
	if !a.Masked {
		return json.Marshal(alias(a))
	}
	return json.Marshal(struct {
		alias
		Name     *string `json:"name"`
		Email    *string `json:"email"`
		Phone    *string `json:"phone"`
		Location *string `json:"location"`
	}{
		alias: alias(a),
	})
}

// CandidateStatus is the public application status projection.
type CandidateStatus struct {
	ApplicationID    string     `json:"application_id"`
	JobID            int64      `json:"job_id"`
	JobTitle         string     `json:"job_title,omitempty"`
	ProcessingStatus string     `json:"processing_status"`
	Score            *float64   `json:"score"`
	Breakdown        *Breakdown `json:"breakdown"`
	Decision         string     `json:"decision"`
	DecisionNote     string     `json:"decision_note,omitempty"`
	AppliedAt        time.Time  `json:"applied_at"`
	ScoredAt         *time.Time `json:"scored_at"`
}

// EmailLookupResult lists candidate status projections matching an email address.
type EmailLookupResult struct {
	Email        string            `json:"email"`
	Applications []CandidateStatus `json:"applications"`
}

// CVDoc is the MongoDB document metadata + extracted text summary.
type CVDoc struct {
	ApplicationID     string            `json:"application_id" bson:"_id"`
	JobID             int64             `json:"job_id" bson:"job_id"`
	OriginalFilename  string            `json:"original_filename" bson:"original_filename"`
	FileType          string            `json:"file_type" bson:"file_type"`
	SizeBytes         int64             `json:"size_bytes" bson:"size_bytes"`
	ExtractionStatus  string            `json:"extraction_status" bson:"extraction_status"`
	ExtractionError   string            `json:"extraction_error,omitempty" bson:"extraction_error,omitempty"`
	Pages             int               `json:"pages,omitempty" bson:"pages,omitempty"`
	ExtractedText     string            `json:"-" bson:"extracted_text"`
	FullText          string            `json:"full_text,omitempty" bson:"-"`
	Excerpt           string            `json:"excerpt,omitempty" bson:"-"`
	Downloadable      bool              `json:"downloadable" bson:"-"`
	CreatedAt         time.Time         `json:"created_at" bson:"created_at"`
	Metadata          map[string]string `json:"metadata,omitempty" bson:"metadata,omitempty"`
}

// WithExcerpt fills the Excerpt field from the extracted text.
func (c *CVDoc) WithExcerpt(n int) *CVDoc {
	if c == nil {
		return nil
	}
	t := []rune(c.ExtractedText)
	if len(t) > n {
		c.Excerpt = string(t[:n])
	} else {
		c.Excerpt = string(t)
	}
	return c
}

// ExtractionHistory is an immutable audit record in MongoDB.
type ExtractionHistory struct {
	ID              string    `bson:"_id,omitempty"`
	ApplicationID   string    `bson:"application_id"`
	JobID           int64     `bson:"job_id"`
	Version         int       `bson:"version"`
	Status          string    `bson:"status"`
	ExtractedSkills []string  `bson:"extracted_skills"`
	Experience      float64   `bson:"experience"`
	Education       string    `bson:"education"`
	Score           float64   `bson:"score"`
	CreatedAt       time.Time `bson:"created_at"`
}

// JobChange is one durable change feed entry.
type JobChange struct {
	Seq     int64           `json:"seq"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
	TS      time.Time       `json:"ts"`
}

// ApplicationEvent is the Kafka message published on submission.
type ApplicationEvent struct {
	Event           string    `json:"event"`
	JobID           int64     `json:"job_id"`
	ApplicationID   string    `json:"application_id"`
	JobVersion      int       `json:"job_version"`
	Candidate       Candidate `json:"candidate"`
	CVText          string    `json:"cv_text"`
	Skills          []string  `json:"skills"`
	YearsExperience float64   `json:"years_experience"`
	Education       string    `json:"education"`
	ReceivedAt      time.Time `json:"received_at"`
}

// Candidate is the identity subset carried in events.
type Candidate struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// RescoreEvent asks workers to re-score a job or a single application.
type RescoreEvent struct {
	Event         string    `json:"event"`
	JobID         int64     `json:"job_id"`
	JobVersion    int       `json:"job_version"`
	ApplicationID *string   `json:"application_id"`
	RequestedAt   time.Time `json:"requested_at"`
}

// BoardEntry is one row read from the Redis leaderboard.
type BoardEntry struct {
	ApplicationID string
	Score         float64
	AppliedAtMS   int64
	KnockedOut    bool
}

// Change is a Redis change-feed entry.
type Change struct {
	Seq     int64          `json:"seq"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
	TS      time.Time      `json:"ts"`
}

// LeaderboardItem is the recruiter-facing leaderboard row.
type LeaderboardItem struct {
	Rank            int      `json:"rank"`
	ApplicationID   string   `json:"application_id"`
	Name            string   `json:"name"`
	Score           float64  `json:"score"`
	MatchedSkills   []string `json:"matched_skills"`
	MissingSkills   []string `json:"missing_skills"`
	YearsExperience float64  `json:"years_experience"`
	Education       string   `json:"education"`
	Decision        string   `json:"decision"`
	KnockedOut      bool     `json:"knocked_out"`
	AppliedAt       string   `json:"applied_at"`

	Masked bool `json:"-"`
}

// MarshalJSON ensures blind-review leaderboard rows serialize name as null.
func (l LeaderboardItem) MarshalJSON() ([]byte, error) {
	type alias LeaderboardItem
	if !l.Masked {
		return json.Marshal(alias(l))
	}
	return json.Marshal(struct {
		alias
		Name *string `json:"name"`
	}{
		alias: alias(l),
	})
}

// JobCounters are the processing counters kept in Redis.
type JobCounters struct {
	Queued     int64 `json:"queued"`
	Scored     int64 `json:"scored"`
	Failed     int64 `json:"failed"`
	KnockedOut int64 `json:"knocked_out"`
	Total      int64 `json:"total"`
}

// GlobalStats is the /stats payload.
type GlobalStats struct {
	Jobs          int64 `json:"jobs"`
	OpenJobs      int64 `json:"open_jobs"`
	Applications  int64 `json:"applications"`
	Queued        int64 `json:"queued"`
	Scored        int64 `json:"scored"`
	Failed        int64 `json:"failed"`
	UptimeSeconds int64 `json:"uptime_seconds"`
}

// TopRow is a compact leaderboard row used in stats.
type TopRow struct {
	Rank          int     `json:"rank"`
	ApplicationID string  `json:"application_id"`
	Name          string  `json:"name,omitempty"`
	Score         float64 `json:"score"`
}

// JobStats is the /jobs/{id}/stats payload.
type JobStats struct {
	JobID          int64               `json:"job_id"`
	Applications   map[string]int64    `json:"applications"`
	Decisions      map[string]int64    `json:"decisions"`
	ScoreHistogram map[string]int64    `json:"score_histogram"`
	AverageScore   float64             `json:"average_score"`
	KnockedOut     int64               `json:"knocked_out"`
	Top            []TopRow            `json:"top"`
	Skills         map[string]int64    `json:"skills"`
	UpdatedAt      string              `json:"updated_at"`
}

// Analytics is the /jobs/{id}/analytics payload.
type Analytics struct {
	JobID          int64            `json:"job_id"`
	Funnel         map[string]int64 `json:"funnel"`
	ScoreHistogram map[string]int64 `json:"score_histogram"`
	Skills         map[string]int64 `json:"skills"`
	AverageScore   float64          `json:"average_score"`
	MedianScore    float64          `json:"median_score"`
	EducationMix   map[string]int64 `json:"education_mix"`
	UpdatedAt      string           `json:"updated_at"`
}

// WeightsInput allows partial weight overrides while preserving defaults for omitted keys.
type WeightsInput struct {
	Skills         *float64 `json:"skills"`
	Experience     *float64 `json:"experience"`
	Education      *float64 `json:"education"`
	TextSimilarity *float64 `json:"text_similarity"`
}

// JobUpsertInput is accepted by create and update handlers.
type JobUpsertInput struct {
	JobID             *int64             `json:"job_id"`
	Title             *string            `json:"title"`
	Description       *string            `json:"description"`
	Location          *string            `json:"location"`
	Remote            *bool              `json:"remote"`
	Requirements      *Requirements      `json:"requirements"`
	RequiredSkills    []SkillRequirement `json:"required_skills"`
	NiceToHaveSkills  []string           `json:"nice_to_have_skills"`
	MinYearsExperience *float64          `json:"min_years_experience"`
	MinEducation      *string            `json:"min_education"`
	Weights           *WeightsInput      `json:"weights"`
	TopN              *int               `json:"top_n"`
	BlindReview       *bool              `json:"blind_review"`
	ClosesAt          *time.Time         `json:"closes_at"`
}

// ApplicationInput is accepted by the submit endpoint.
type ApplicationInput struct {
	ApplicationID   string     `json:"application_id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	Phone           string     `json:"phone"`
	Location        string     `json:"location"`
	CVText          string     `json:"cv_text"`
	Skills          []string   `json:"skills"`
	YearsExperience float64    `json:"years_experience"`
	Education       string     `json:"education"`
	AppliedAt       *time.Time `json:"applied_at"`
}

// BatchInput wraps a batch of applications.
type BatchInput struct {
	Applications []ApplicationInput `json:"applications"`
}

// SubmitResult is returned by the submit endpoint.
type SubmitResult struct {
	Status           string   `json:"status"`
	ApplicationID    string   `json:"application_id"`
	JobID            int64    `json:"job_id"`
	ProcessingStatus string   `json:"processing_status"`
	Score            *float64 `json:"score"`
}

// DecisionInput is accepted by the decision endpoint.
type DecisionInput struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
	Actor    string `json:"actor,omitempty"`
}

// RecruiterNote is a private recruiter-only note attached to an application.
type RecruiterNote struct {
	ID            int64     `json:"id"`
	ApplicationID string    `json:"application_id"`
	JobID         int64     `json:"job_id"`
	Author        string    `json:"author"`
	Content       string    `json:"content"`
	CreatedAt     time.Time `json:"created_at"`
}

// RecruiterNoteInput creates a private recruiter note.
type RecruiterNoteInput struct {
	Content string `json:"content"`
	Author  string `json:"author,omitempty"`
}

// ActivityEntry records an auditable recruiter action on a candidate application.
type ActivityEntry struct {
	ID            int64     `json:"id"`
	ApplicationID string    `json:"application_id"`
	JobID         int64     `json:"job_id"`
	Actor         string    `json:"actor"`
	Action        string    `json:"action"`
	OldValue      string    `json:"old_value,omitempty"`
	NewValue      string    `json:"new_value,omitempty"`
	Details       string    `json:"details,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// ApplicationNotesResponse bundles private recruiter notes and activity history.
type ApplicationNotesResponse struct {
	ApplicationID string          `json:"application_id"`
	JobID         int64           `json:"job_id"`
	Notes         []RecruiterNote `json:"notes"`
	Activities    []ActivityEntry `json:"activities"`
}

// CandidateComparisonResponse returns job requirements alongside selected candidates.
type CandidateComparisonResponse struct {
	JobID              int64              `json:"job_id"`
	JobTitle           string             `json:"job_title"`
	BlindReview        bool               `json:"blind_review"`
	MinYearsExperience float64            `json:"min_years_experience"`
	MinEducation       string             `json:"min_education"`
	RequiredSkills     []SkillRequirement `json:"required_skills"`
	NiceToHaveSkills   []string           `json:"nice_to_have_skills"`
	Candidates         []Application      `json:"candidates"`
}

// BatchResultItem is one row in a batch response.
type BatchResultItem struct {
	ApplicationID string `json:"application_id"`
	Status        string `json:"status"`
	Error         string `json:"error,omitempty"`
}

// BatchResult is the batch endpoint response.
type BatchResult struct {
	Accepted int               `json:"accepted"`
	Rejected int               `json:"rejected"`
	Results  []BatchResultItem `json:"results"`
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilSkills(in []SkillRequirement) []SkillRequirement {
	if in == nil {
		return []SkillRequirement{}
	}
	return in
}

// Clone returns a deep-ish copy safe for mutation of top-level fields.
func (j *Job) Clone() *Job {
	cp := *j
	return &cp
}
