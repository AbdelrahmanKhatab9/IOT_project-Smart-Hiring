package scoring

import (
	"math"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// SkillResult is the outcome of the skills component.
type SkillResult struct {
	Score         float64  `json:"score"`
	MatchedSkills []string `json:"matched_skills"`
	MissingSkills []string `json:"missing_skills"`
	KnockedOut    bool     `json:"knocked_out"`
}

// SkillScore computes the weighted required-skill match.
//
// S = sum(weight of matched required skills) / sum(all required weights).
// A candidate is knocked out when any must_have required skill is missing.
func SkillScore(required []models.SkillRequirement, candidate []string) SkillResult {
	candidateNorm := NormalizeSkills(candidate)
	have := make(map[string]struct{}, len(candidateNorm))
	for _, s := range candidateNorm {
		have[s] = struct{}{}
	}

	var totalWeight, matchedWeight float64
	matchedSeen := map[string]struct{}{}
	missingSeen := map[string]struct{}{}
	var matched, missing []string
	knockedOut := false

	for _, req := range required {
		name := NormalizeSkill(req.Name)
		if name == "" {
			continue
		}
		w := req.Weight
		if w <= 0 {
			// Weightless requirements still contribute equally.
			w = 1
		}
		totalWeight += w
		if _, ok := have[name]; ok {
			matchedWeight += w
			if _, dup := matchedSeen[name]; !dup {
				matchedSeen[name] = struct{}{}
				matched = append(matched, name)
			}
			continue
		}
		if _, dup := missingSeen[name]; !dup {
			missingSeen[name] = struct{}{}
			missing = append(missing, name)
		}
		if req.MustHave {
			knockedOut = true
		}
	}

	score := 1.0
	if totalWeight > 0 {
		score = matchedWeight / totalWeight
	}
	return SkillResult{
		Score:         clamp01(score),
		MatchedSkills: matched,
		MissingSkills: missing,
		KnockedOut:    knockedOut,
	}
}

// ExperienceScore = min(1, years/minYears); 1 when no minimum is required.
func ExperienceScore(years, minYears float64) float64 {
	if minYears <= 0 {
		return 1
	}
	if years < 0 {
		years = 0
	}
	return clamp01(years / minYears)
}

var educationRank = map[string]int{
	models.EduNone:       0,
	models.EduHighSchool: 1,
	models.EduBachelor:   2,
	models.EduMaster:     3,
	models.EduPhD:        4,
}

// EducationRank returns the numeric rank of an education level.
func EducationRank(level string) int {
	return educationRank[NormalizeEducation(level)]
}

// NormalizeEducation converts free text to a canonical education level.
func NormalizeEducation(level string) string {
	switch NormalizeSkill(level) {
	case "", "none", "no", "na", "n/a", "any":
		return models.EduNone
	case "high school", "highschool", "secondary", "high_school":
		return models.EduHighSchool
	case "bachelor", "bachelors", "b.sc", "bsc", "bs", "ba", "undergraduate", "bachelor's":
		return models.EduBachelor
	case "master", "masters", "m.sc", "msc", "ms", "ma", "mba", "master's":
		return models.EduMaster
	case "phd", "ph.d", "doctorate", "doctoral", "doctor":
		return models.EduPhD
	default:
		return models.EduNone
	}
}

// EducationScore = 1 when the candidate meets or exceeds the requirement,
// otherwise the ratio of ranks (e.g. BACHELOR vs required MASTER = 2/3).
func EducationScore(candidate, required string) float64 {
	req := NormalizeEducation(required)
	if req == models.EduNone {
		return 1
	}
	cand := NormalizeEducation(candidate)
	cr, rr := educationRank[cand], educationRank[req]
	if rr <= 0 {
		return 1
	}
	if cr >= rr {
		return 1
	}
	if cr <= 0 {
		return 0
	}
	return clamp01(float64(cr) / float64(rr))
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
