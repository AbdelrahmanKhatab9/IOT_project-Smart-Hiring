package scoring

import (
	"strings"
	"unicode"
)

// stopwords are ignored when computing text similarity.
var stopwords = func() map[string]struct{} {
	words := []string{
		"a", "an", "and", "are", "as", "at", "be", "been", "but", "by", "for", "from",
		"has", "have", "he", "her", "his", "i", "in", "is", "it", "its", "of", "on",
		"or", "our", "she", "that", "the", "their", "them", "they", "this", "to",
		"was", "we", "were", "will", "with", "you", "your", "years", "year", "work",
		"working", "experience", "experienced", "using", "used", "use", "plus", "etc",
	}
	m := make(map[string]struct{}, len(words))
	for _, w := range words {
		m[w] = struct{}{}
	}
	return m
}()

// Tokenize lowercases, splits on non-alphanumeric characters and removes stopwords.
func Tokenize(text string) map[string]struct{} {
	out := make(map[string]struct{})
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		tok := b.String()
		b.Reset()
		if len(tok) < 2 {
			return
		}
		if _, skip := stopwords[tok]; skip {
			return
		}
		out[tok] = struct{}{}
	}
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '#' || r == '+' {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

// TextSimilarity blends job-keyword coverage (recall) with Jaccard similarity so
// thorough, detailed CVs are not penalized for having a broader vocabulary than
// a brief job description while preserving exact=1.0 and disjoint=0.0 bounds.
func TextSimilarity(cvText, jobText string) float64 {
	a := Tokenize(cvText)
	b := Tokenize(jobText)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	small, large := a, b
	if len(small) > len(large) {
		small, large = large, small
	}
	for tok := range small {
		if _, ok := large[tok]; ok {
			inter++
		}
	}
	if inter == 0 {
		return 0
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	coverage := float64(inter) / float64(len(b))
	jaccard := float64(inter) / float64(union)
	return 0.75*coverage + 0.25*jaccard
}
