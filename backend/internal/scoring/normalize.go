package scoring

import "strings"

// aliases maps common ways candidates write a skill to one canonical name.
var aliases = map[string]string{
	"golang":       "go",
	"go lang":      "go",
	"postgres":     "postgresql",
	"postgre":      "postgresql",
	"psql":         "postgresql",
	"mongo":        "mongodb",
	"mongo db":     "mongodb",
	"k8s":          "kubernetes",
	"js":           "javascript",
	"ts":           "typescript",
	"nodejs":       "node.js",
	"node":         "node.js",
	"reactjs":      "react",
	"react.js":     "react",
	"vuejs":        "vue",
	"vue.js":       "vue",
	"nextjs":       "next.js",
	"next js":      "next.js",
	"c sharp":      "c#",
	"csharp":       "c#",
	"dotnet":       ".net",
	"aspnet":       "asp.net",
	"rest api":     "rest",
	"restful":      "rest",
	"rest apis":    "rest",
	"microservice": "microservices",
	"msg queue":    "message queue",
	"message queue": "message queue",
	"event driven": "event-driven",
	"ci cd":        "ci/cd",
	"ci-cd":        "ci/cd",
	"machine-learning": "machine learning",
	"ml":           "machine learning",
	"ai":           "artificial intelligence",
	"db":           "database",
	"sql db":       "sql",
	"nosql db":     "nosql",
}

// NormalizeSkill canonicalises a single skill.
func NormalizeSkill(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, ".,;:!?()[]{}<>\"'`")
	s = strings.Join(strings.Fields(s), " ")
	if canonical, ok := aliases[s]; ok {
		return canonical
	}
	return s
}

// NormalizeSkills normalises and de-duplicates a skill list, preserving order.
func NormalizeSkills(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		for _, part := range splitSkills(raw) {
			n := NormalizeSkill(part)
			if n == "" {
				continue
			}
			if _, ok := seen[n]; ok {
				continue
			}
			seen[n] = struct{}{}
			out = append(out, n)
		}
	}
	return out
}

// splitSkills accepts "go, redis", "go;redis", "go|redis" and newlines.
func splitSkills(raw string) []string {
	replacer := strings.NewReplacer("|", ",", ";", ",", "\n", ",")
	return strings.Split(replacer.Replace(raw), ",")
}

// ContainsSkill reports membership after normalisation.
func ContainsSkill(skills []string, want string) bool {
	want = NormalizeSkill(want)
	for _, s := range skills {
		if NormalizeSkill(s) == want {
			return true
		}
	}
	return false
}

// Missing returns the required skills absent from the candidate's list.
func Missing(required []string, candidate []string) []string {
	have := make(map[string]struct{}, len(candidate))
	for _, c := range NormalizeSkills(candidate) {
		have[c] = struct{}{}
	}
	var missing []string
	for _, r := range required {
		n := NormalizeSkill(r)
		if _, ok := have[n]; !ok {
			missing = append(missing, n)
		}
	}
	return missing
}

// Matched returns the required skills present in the candidate's list.
func Matched(required []string, candidate []string) []string {
	have := make(map[string]struct{}, len(candidate))
	for _, c := range NormalizeSkills(candidate) {
		have[c] = struct{}{}
	}
	seen := map[string]struct{}{}
	var matched []string
	for _, r := range required {
		n := NormalizeSkill(r)
		if _, ok := have[n]; ok {
			if _, dup := seen[n]; dup {
				continue
			}
			seen[n] = struct{}{}
			matched = append(matched, n)
		}
	}
	return matched
}
