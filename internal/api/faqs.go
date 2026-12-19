package api

import (
	"sort"
	"strings"
	"unicode"

	"alcovia-tools/internal/store"
)

// hSearchFAQs searches the FAQ knowledge base. Internal-only entries are
// visible to coaches only. Duplicate questions are collapsed to their most
// recently updated answer, and results are ordered by relevance.
func hSearchFAQs(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		query, terr := requiredString(args, "query")
		if terr != nil {
			return nil, terr
		}

		allFAQs := st.FAQs()
		visible := make([]store.FAQ, 0, len(allFAQs))
		for _, faq := range allFAQs {
			if faq.Audience == "internal" && a.Role != RoleCoach {
				continue
			}
			visible = append(visible, faq)
		}
		faqs := dedupeFAQs(visible)

		queryNorm := normalizeText(query)
		tokens := searchTokens(query)
		if len(tokens) == 0 {
			return map[string]any{"results": []store.FAQ{}}, nil
		}

		matches := make([]faqMatch, 0, len(faqs))
		for _, faq := range faqs {
			m := scoreFAQ(faq, queryNorm, tokens)
			if m.matched == len(tokens) || (m.matched >= 2 && m.matchedInQuestion > 0) {
				matches = append(matches, m)
			}
		}
		sort.SliceStable(matches, func(i, j int) bool {
			if matches[i].score != matches[j].score {
				return matches[i].score > matches[j].score
			}
			if matches[i].faq.UpdatedAt != matches[j].faq.UpdatedAt {
				return matches[i].faq.UpdatedAt > matches[j].faq.UpdatedAt
			}
			return matches[i].faq.ID < matches[j].faq.ID
		})

		results := make([]store.FAQ, len(matches))
		for i, m := range matches {
			results[i] = m.faq
		}
		return map[string]any{"results": results}, nil
	}
}

type faqMatch struct {
	faq               store.FAQ
	score             int
	matched           int
	matchedInQuestion int
}

func scoreFAQ(faq store.FAQ, queryNorm string, tokens []string) faqMatch {
	question := normalizeText(faq.Question)
	answer := normalizeText(faq.Answer)
	category := normalizeText(faq.Category)
	questionWords := stemmedSet(question)
	answerWords := stemmedSet(answer)
	categoryWords := stemmedSet(category)

	m := faqMatch{faq: faq}
	if queryNorm != "" && strings.Contains(question, queryNorm) {
		m.score += 20
	}
	if queryNorm != "" && strings.Contains(answer, queryNorm) {
		m.score += 5
	}

	for _, token := range tokens {
		switch {
		case setMatches(questionWords, token):
			m.score += 6
			m.matched++
			m.matchedInQuestion++
		case setMatches(answerWords, token):
			m.score += 2
			m.matched++
		case setMatches(categoryWords, token):
			m.score++
			m.matched++
		}
	}
	if m.matched == len(tokens) {
		m.score += 5
	}
	return m
}

// dedupeFAQs keeps the newest answer for each distinct question.
func dedupeFAQs(faqs []store.FAQ) []store.FAQ {
	byQuestion := make(map[string]store.FAQ, len(faqs))
	order := make([]string, 0, len(faqs))
	for _, faq := range faqs {
		key := normalizeText(faq.Question)
		existing, seen := byQuestion[key]
		if !seen {
			order = append(order, key)
			byQuestion[key] = faq
			continue
		}
		if faq.UpdatedAt > existing.UpdatedAt {
			byQuestion[key] = faq
		}
	}

	out := make([]store.FAQ, 0, len(order))
	for _, key := range order {
		out = append(out, byQuestion[key])
	}
	return out
}

var stopWords = map[string]bool{
	"a": true, "an": true, "the": true, "is": true, "are": true,
	"was": true, "were": true, "be": true, "been": true, "being": true,
	"do": true, "does": true, "did": true, "how": true, "what": true,
	"when": true, "where": true, "who": true, "whom": true, "why": true,
	"i": true, "my": true, "me": true, "we": true, "our": true,
	"you": true, "your": true, "it": true, "its": true, "to": true,
	"of": true, "for": true, "and": true, "or": true, "in": true,
	"on": true, "at": true, "by": true, "with": true, "about": true,
	"from": true, "can": true, "could": true, "would": true, "should": true,
	"will": true, "shall": true, "may": true, "might": true, "must": true,
	"please": true, "tell": true, "give": true, "get": true, "have": true,
	"has": true, "had": true, "there": true, "this": true, "that": true,
	"these": true, "those": true, "as": true, "if": true, "then": true,
	"than": true, "so": true, "not": true, "no": true, "yes": true,
	"because": true, "due": true, "also": true, "just": true, "only": true,
	"very": true, "really": true,
}

var tokenSynonyms = map[string]string{
	"length":   "long",
	"duration": "long",
	"longer":   "long",
	"cost":     "fee",
	"price":    "fee",
	"pricing":  "fee",
	"pay":      "payment",
	"paying":   "payment",
}

func searchTokens(query string) []string {
	words := strings.Fields(normalizeText(query))
	out := make([]string, 0, len(words))
	seen := make(map[string]bool, len(words))
	for _, word := range words {
		if stopWords[word] {
			continue
		}
		addToken(&out, seen, word)
	}
	if len(out) == 0 {
		// A query made only of stop words still deserves a literal attempt.
		for _, word := range words {
			addToken(&out, seen, word)
		}
	}
	return out
}

func addToken(out *[]string, seen map[string]bool, word string) {
	token := stemToken(word)
	if synonym, ok := tokenSynonyms[token]; ok {
		token = synonym
	}
	if len(token) < 2 || seen[token] {
		return
	}
	seen[token] = true
	*out = append(*out, token)
}

func stemmedSet(text string) []string {
	words := strings.Fields(text)
	out := make([]string, 0, len(words))
	for _, word := range words {
		token := stemToken(word)
		if synonym, ok := tokenSynonyms[token]; ok {
			token = synonym
		}
		if token != "" {
			out = append(out, token)
		}
	}
	return out
}

func setMatches(words []string, token string) bool {
	for _, word := range words {
		if tokenMatches(word, token) {
			return true
		}
	}
	return false
}

func tokenMatches(word, token string) bool {
	if word == token {
		return true
	}
	if len(word) >= 4 && strings.HasPrefix(token, word) {
		return true
	}
	return len(token) >= 4 && strings.HasPrefix(word, token)
}

// stemToken strips common English inflections so that "session" and "sessions",
// or "reschedule" and "rescheduled", compare equal.
func stemToken(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		word = word[:len(word)-3] + "y"
	case len(word) > 5 && strings.HasSuffix(word, "ing"):
		word = word[:len(word)-3]
	case len(word) > 4 && strings.HasSuffix(word, "ed"):
		word = word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
		word = word[:len(word)-1]
	}
	if len(word) > 4 && strings.HasSuffix(word, "e") {
		word = word[:len(word)-1]
	}
	return word
}

func normalizeText(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}
