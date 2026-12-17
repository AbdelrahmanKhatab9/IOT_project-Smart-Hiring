package scoring

import (
	"math"
	"slices"
	"testing"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

func TestValidateWeights(t *testing.T) {
	if err := ValidateWeights(models.DefaultWeights()); err != nil {
		t.Fatalf("default weights should validate: %v", err)
	}
	if err := ValidateWeights(models.Weights{Skills: 0.505, Experience: 0.2, Education: 0.1, TextSimilarity: 0.2}); err != nil {
		t.Fatalf("weights within tolerance should validate: %v", err)
	}
	if err := ValidateWeights(models.Weights{Skills: 0.4, Experience: 0.2, Education: 0.1, TextSimilarity: 0.2}); err == nil {
		t.Fatal("expected error for sum 0.90")
	}
	if err := ValidateWeights(models.Weights{Skills: 0.55, Experience: 0.2, Education: 0.1, TextSimilarity: 0.2}); err == nil {
		t.Fatal("expected error for sum 1.05")
	}
	if err := ValidateWeights(models.Weights{Skills: -0.1, Experience: 0.6, Education: 0.2, TextSimilarity: 0.3}); err == nil {
		t.Fatal("expected error for negative weight")
	}
}

func TestSkillNormalizationAndAliases(t *testing.T) {
	got := NormalizeSkills([]string{"Golang", "GO", "go", "K8s; Postgres|js"})
	want := []string{"go", "kubernetes", "postgresql", "javascript"}
	if !slices.Equal(got, want) {
		t.Fatalf("NormalizeSkills = %v, want %v", got, want)
	}
}

func TestSkillScoreAndKnockout(t *testing.T) {
	req := []models.SkillRequirement{
		{Name: "go", Weight: 5, MustHave: true},
		{Name: "kafka", Weight: 3, MustHave: false},
	}

	// Perfect match via alias and duplicate skills.
	perfect := SkillScore(req, []string{"Golang", "GO", "kafka"})
	if perfect.Score != 1.0 || perfect.KnockedOut {
		t.Fatalf("expected perfect non-knocked-out score, got %+v", perfect)
	}
	if !slices.Equal(perfect.MatchedSkills, []string{"go", "kafka"}) || len(perfect.MissingSkills) != 0 {
		t.Fatalf("unexpected matched/missing: %+v", perfect)
	}

	// Partial match missing optional skill -> no knockout.
	partial := SkillScore(req, []string{"go"})
	if math.Abs(partial.Score-5.0/8.0) > 1e-9 || partial.KnockedOut {
		t.Fatalf("expected 0.625 without knockout, got %+v", partial)
	}
	if !slices.Equal(partial.MissingSkills, []string{"kafka"}) {
		t.Fatalf("missing = %v, want [kafka]", partial.MissingSkills)
	}

	// Missing must-have skill -> knocked out, still scored.
	ko := SkillScore(req, []string{"kafka"})
	if !ko.KnockedOut || math.Abs(ko.Score-3.0/8.0) > 1e-9 {
		t.Fatalf("expected knockout with 0.375 skill score, got %+v", ko)
	}
}

func TestExperienceScore(t *testing.T) {
	if got := ExperienceScore(1.5, 3); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("1.5/3 = %v, want 0.5", got)
	}
	if got := ExperienceScore(6, 3); got != 1.0 {
		t.Fatalf("6/3 clamped = %v, want 1.0", got)
	}
	if got := ExperienceScore(0, 0); got != 1.0 {
		t.Fatalf("no min = %v, want 1.0", got)
	}
	if got := ExperienceScore(-2, 3); got != 0 {
		t.Fatalf("negative years = %v, want 0", got)
	}
}

func TestEducationScore(t *testing.T) {
	if got := EducationScore("MASTER", "BACHELOR"); got != 1.0 {
		t.Fatalf("MASTER vs BACHELOR = %v, want 1.0", got)
	}
	if got := EducationScore("HIGH_SCHOOL", "BACHELOR"); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("HIGH_SCHOOL vs BACHELOR = %v, want 0.5", got)
	}
	if got := EducationScore("NONE", "NONE"); got != 1.0 {
		t.Fatalf("NONE vs NONE = %v, want 1.0", got)
	}
	if got := NormalizeEducation("DIPLOMA"); got != models.EduNone {
		t.Fatalf("unknown education normalized to %q, want NONE", got)
	}
}

func TestTextSimilarity(t *testing.T) {
	if got := TextSimilarity("Go Kafka Redis", "Go, Kafka and Redis"); got != 1.0 {
		t.Fatalf("identical token sets = %v, want 1.0", got)
	}
	if got := TextSimilarity("Python Django", "Rust Kubernetes"); got != 0.0 {
		t.Fatalf("disjoint token sets = %v, want 0.0", got)
	}
	if got := TextSimilarity("   ", "Go Kafka"); got != 0.0 {
		t.Fatalf("empty cv text = %v, want 0.0", got)
	}
}

func TestRoundingHalfAwayFromZero(t *testing.T) {
	if got := round2(89.994); got != 89.99 {
		t.Fatalf("round2(89.994) = %v, want 89.99", got)
	}
	if got := round2(89.995); got != 90.00 {
		t.Fatalf("round2(89.995) = %v, want 90.00", got)
	}
}

func TestCalculatorScoreGoldenSeedFixture(t *testing.T) {
	calc := New()
	job := &models.Job{
		JobID:       2001,
		Title:       "Senior Backend Engineer",
		Description: "Build high-throughput event pipelines with Kafka and Redis.",
		Requirements: models.Requirements{
			RequiredSkills: []models.SkillRequirement{
				{Name: "python", Weight: 5, MustHave: true},
				{Name: "kafka", Weight: 3, MustHave: false},
				{Name: "redis", Weight: 2, MustHave: false},
			},
			NiceToHaveSkills:   []string{"docker", "kubernetes"},
			MinYearsExperience: 3,
			MinEducation:       models.EduBachelor,
		},
		Weights: models.DefaultWeights(),
	}

	// Candidate with all required skills, >= 3 yrs, >= BACHELOR, and partial text overlap.
	res := calc.Score(job, Candidate{
		Skills:          []string{"python", "kafka", "redis"},
		YearsExperience: 6,
		Education:       models.EduBachelor,
		CVText:          "Senior Backend Engineer build event pipelines Kafka Redis Python Docker",
	})
	if res.KnockedOut {
		t.Fatal("expected candidate not to be knocked out")
	}
	if res.Breakdown.Skills != 1.0 || res.Breakdown.Experience != 1.0 || res.Breakdown.Education != 1.0 {
		t.Fatalf("unexpected component scores: %+v", res.Breakdown)
	}
	if res.Breakdown.FinalScore <= 80.0 || res.Breakdown.FinalScore > 100.0 {
		t.Fatalf("unexpected final score: %v", res.Breakdown.FinalScore)
	}

	// Exact perfect text match should score 100.00.
	perfect := calc.Score(job, Candidate{
		Skills:          []string{"python", "kafka", "redis"},
		YearsExperience: 6,
		Education:       models.EduMaster,
		CVText:          jobText(job),
	})
	if perfect.Breakdown.FinalScore != 100.00 {
		t.Fatalf("perfect score = %v, want 100.00", perfect.Breakdown.FinalScore)
	}
}

func TestEnrichmentHelpers(t *testing.T) {
	found := ExtractSkillsFromText("Built Go, PostgreSQL and Kubernetes services", []string{"golang", "postgresql", "k8s", "rust"})
	want := []string{"go", "postgresql", "kubernetes"}
	if !slices.Equal(found, want) {
		t.Fatalf("ExtractSkillsFromText = %v, want %v", found, want)
	}
	if yrs := YearsFromText("Software engineer with 5.5 years in distributed systems"); yrs != 5.5 {
		t.Fatalf("YearsFromText = %v, want 5.5", yrs)
	}

	// Word-boundary safety: "MongoDB" must not falsely trigger "go", while C++ / K8s work.
	noFalseGo := ExtractSkillsFromText("Built MongoDB and React services with K8s and C++", []string{"go", "c", "c++", "mongodb", "k8s"})
	wantNoFalse := []string{"c++", "mongodb", "kubernetes"}
	if !slices.Equal(noFalseGo, wantNoFalse) {
		t.Fatalf("ExtractSkillsFromText boundary check = %v, want %v", noFalseGo, wantNoFalse)
	}
}

func TestNiceToHaveBonusAndDetailedCVSimilarity(t *testing.T) {
	calc := New()
	job := &models.Job{
		JobID:       2002,
		Title:       "Senior Backend Engineer",
		Description: "Build distributed event pipelines with Go, Kafka, Redis and PostgreSQL.",
		Requirements: models.Requirements{
			RequiredSkills: []models.SkillRequirement{
				{Name: "go", Weight: 5, MustHave: true},
				{Name: "kafka", Weight: 3, MustHave: false},
			},
			NiceToHaveSkills:   []string{"docker", "kubernetes"},
			MinYearsExperience: 3,
			MinEducation:       models.EduBachelor,
		},
		Weights: models.DefaultWeights(),
	}

	longCV := "Senior Backend Engineer with 6 years designing distributed event pipelines with Go, Kafka, Redis and PostgreSQL. " +
		"Led platform reliability, observability, Prometheus alerting, automated CI/CD, Terraform provisioning, API gateway tuning, " +
		"SQL query optimization, mentor programs, incident retrospectives, and cloud infrastructure cost governance across teams."

	withoutNice := calc.Score(job, Candidate{
		Skills:          []string{"go"},
		YearsExperience: 6,
		Education:       models.EduBachelor,
		CVText:          longCV,
	})
	withNice := calc.Score(job, Candidate{
		Skills:          []string{"go", "docker", "kubernetes"},
		YearsExperience: 6,
		Education:       models.EduBachelor,
		CVText:          longCV,
	})
	if withNice.Breakdown.Skills <= withoutNice.Breakdown.Skills {
		t.Fatalf("expected nice-to-have skills to boost skill score: with=%v without=%v", withNice.Breakdown.Skills, withoutNice.Breakdown.Skills)
	}
	if !slices.Contains(withNice.MatchedSkills, "docker") || !slices.Contains(withNice.MatchedSkills, "kubernetes") {
		t.Fatalf("expected nice-to-have skills in MatchedSkills: %v", withNice.MatchedSkills)
	}
	if withNice.Breakdown.TextSimilarity < 0.55 {
		t.Fatalf("expected detailed CV covering all job keywords to have TextSimilarity >= 0.55, got %v", withNice.Breakdown.TextSimilarity)
	}
}

func BenchmarkScore(b *testing.B) {
	calc := New()
	job := &models.Job{
		JobID:       2001,
		Title:       "Senior Backend Engineer",
		Description: "Build high-throughput event pipelines with Go, Kafka, Redis and PostgreSQL.",
		Requirements: models.Requirements{
			RequiredSkills: []models.SkillRequirement{
				{Name: "go", Weight: 5, MustHave: true},
				{Name: "kafka", Weight: 3, MustHave: false},
				{Name: "redis", Weight: 2, MustHave: false},
			},
			NiceToHaveSkills:   []string{"docker", "kubernetes"},
			MinYearsExperience: 3,
			MinEducation:       models.EduBachelor,
		},
		Weights: models.DefaultWeights(),
	}
	cand := Candidate{
		Skills:          []string{"go", "kafka", "redis", "docker"},
		YearsExperience: 5,
		Education:       models.EduMaster,
		CVText:          "Senior Backend Engineer building distributed Kafka and Redis pipelines in Go with PostgreSQL and Docker.",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = calc.Score(job, cand)
	}
}
