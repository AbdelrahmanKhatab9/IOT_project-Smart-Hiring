package scoring

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// Candidate is the scoring input extracted from an application.
type Candidate struct {
	Skills          []string
	YearsExperience float64
	Education       string
	CVText          string
}

// Calculator scores candidates against vacancies.
type Calculator struct{}

// New returns a stateless calculator.
func New() *Calculator { return &Calculator{} }

// Result bundles the explainable breakdown with the derived fields a worker persists.
type Result struct {
	Breakdown     models.Breakdown
	MatchedSkills []string
	MissingSkills []string
	KnockedOut    bool
}

// ValidateWeights checks the configured weights sum to 1.0 within tolerance.
func ValidateWeights(w models.Weights) error {
	if w.Skills < 0 || w.Experience < 0 || w.Education < 0 || w.TextSimilarity < 0 {
		return fmt.Errorf("weights must be non-negative")
	}
	sum := w.Sum()
	if math.Abs(sum-1.0) > 0.011 {
		return fmt.Errorf("weights must sum to 1.0 (got %.3f)", sum)
	}
	return nil
}

// Score computes the full breakdown for one candidate/job pair.
func (c *Calculator) Score(job *models.Job, cand Candidate) Result {
	skills := SkillScore(job.Requirements.RequiredSkills, cand.Skills)
	skillScore := applyNiceToHaveBonus(skills.Score, job.Requirements.NiceToHaveSkills, cand.Skills, &skills.MatchedSkills)
	experience := ExperienceScore(cand.YearsExperience, job.Requirements.MinYearsExperience)
	education := EducationScore(cand.Education, job.Requirements.MinEducation)
	similarity := TextSimilarity(cand.CVText, jobText(job))

	w := job.Weights
	final := 100 * (w.Skills*skillScore +
		w.Experience*experience +
		w.Education*education +
		w.TextSimilarity*similarity)

	return Result{
		Breakdown: models.Breakdown{
			Skills:         round4(skillScore),
			Experience:     round4(experience),
			Education:      round4(education),
			TextSimilarity: round4(similarity),
			Weights:        w,
			FinalScore:     round2(clamp100(final)),
		},
		MatchedSkills: skills.MatchedSkills,
		MissingSkills: skills.MissingSkills,
		KnockedOut:    skills.KnockedOut,
	}
}

func applyNiceToHaveBonus(base float64, niceToHave, candidate []string, matched *[]string) float64 {
	nice := NormalizeSkills(niceToHave)
	if len(nice) == 0 {
		return base
	}
	have := make(map[string]struct{}, len(candidate))
	for _, s := range NormalizeSkills(candidate) {
		have[s] = struct{}{}
	}
	seenMatched := make(map[string]struct{}, len(*matched))
	for _, m := range *matched {
		seenMatched[m] = struct{}{}
	}
	niceHits := 0
	for _, s := range nice {
		if _, ok := have[s]; ok {
			niceHits++
			if _, dup := seenMatched[s]; !dup {
				seenMatched[s] = struct{}{}
				*matched = append(*matched, s)
			}
		}
	}
	if niceHits == 0 {
		return base
	}
	bonus := 0.10 * (float64(niceHits) / float64(len(nice)))
	if base+bonus > 1.0 {
		return 1.0
	}
	return base + bonus
}

// jobText builds the comparison document from the description and skills.
func jobText(job *models.Job) string {
	var b strings.Builder
	b.WriteString(job.Title)
	b.WriteString(" ")
	b.WriteString(job.Description)
	for _, s := range job.Requirements.RequiredSkills {
		b.WriteString(" ")
		b.WriteString(s.Name)
	}
	for _, s := range job.Requirements.NiceToHaveSkills {
		b.WriteString(" ")
		b.WriteString(s)
	}
	return b.String()
}

// reverseAliases maps canonical skills back to all known alias forms.
var reverseAliases = func() map[string][]string {
	out := map[string][]string{}
	for alias, canonical := range aliases {
		out[canonical] = append(out[canonical], alias)
	}
	return out
}()

// ExtractSkillsFromText finds known job skills mentioned in free CV text using
// token boundaries so short skills like "go" or "c" never false-match "mongodb" or "react".
func ExtractSkillsFromText(text string, vocabulary []string) []string {
	lower := strings.ToLower(text)
	var found []string
	seen := map[string]struct{}{}
	for _, v := range vocabulary {
		n := NormalizeSkill(v)
		if n == "" {
			continue
		}
		if _, dup := seen[n]; dup {
			continue
		}
		if containsSkillTerm(lower, n) {
			seen[n] = struct{}{}
			found = append(found, n)
			continue
		}
		for _, alt := range reverseAliases[n] {
			if containsSkillTerm(lower, alt) {
				seen[n] = struct{}{}
				found = append(found, n)
				break
			}
		}
	}
	return found
}

func containsSkillTerm(lowerText, term string) bool {
	if term == "" {
		return false
	}
	start := 0
	for {
		idx := strings.Index(lowerText[start:], term)
		if idx < 0 {
			return false
		}
		abs := start + idx
		end := abs + len(term)

		leftOK := abs == 0
		if !leftOK {
			r, _ := utf8.DecodeLastRuneInString(lowerText[:abs])
			leftOK = !isSkillWordChar(r)
		}
		rightOK := end == len(lowerText)
		if !rightOK {
			r, _ := utf8.DecodeRuneInString(lowerText[end:])
			rightOK = !isSkillWordChar(r) && r != '+' && r != '#'
		}
		if leftOK && rightOK {
			return true
		}
		start = abs + len(term)
		if start >= len(lowerText) {
			return false
		}
	}
}

func isSkillWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

var yearsRe = regexp.MustCompile(`(?i)\b(\d+(?:\.\d+)?)\s*\+?\s*years?\b`)

// YearsFromText is a conservative "N years" extractor used for CV enrichment.
func YearsFromText(text string) float64 {
	best := 0.0
	for _, m := range yearsRe.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		if v > best && v < 60 {
			best = v
		}
	}
	return best
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func clamp100(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
