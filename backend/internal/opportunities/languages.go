package opportunities

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// wordList is the question and buying words of one language. They only sort a
// search into a bucket (a question deserves an article; a buying search ranks
// a little higher); a search in a language not listed here still gets the
// language-free long-search bucket. Hinglish (Hindi in Latin letters) is its
// own entry because Indian searchers type it.
type wordList struct {
	// Questions are matched at the start of the search, or anywhere when
	// Anywhere is set (Hindi puts the question word late: "shoes kaise kharide").
	Questions  []string
	Anywhere   bool
	Commercial []string
}

var wordLists = map[string]wordList{
	"en": {
		Questions:  []string{"how", "what", "why", "when", "where", "which", "who", "can", "does", "is", "are", "should", "will"},
		Commercial: []string{"best", "vs", "versus", "compare", "comparison", "review", "reviews", "price", "pricing", "cost", "buy", "cheap", "alternative", "alternatives", "top"},
	},
	"hi": {
		Questions:  []string{"क्या", "कैसे", "क्यों", "कब", "कहाँ", "कहां", "कौन", "कितना", "कितने", "कितनी"},
		Anywhere:   true,
		Commercial: []string{"खरीदें", "कीमत", "दाम", "सबसे अच्छा", "तुलना", "समीक्षा"},
	},
	"hi-latn": {
		Questions:  []string{"kya", "kaise", "kyun", "kyon", "kab", "kahan", "kaun", "kitna", "kitne", "kitni"},
		Anywhere:   true,
		Commercial: []string{"kharide", "kharidein", "price", "daam", "sabse accha", "sasta", "best"},
	},
	"es": {
		Questions:  []string{"qué", "que", "cómo", "como", "por qué", "cuándo", "cuando", "dónde", "donde", "cuál", "cual", "quién", "cuánto", "cuanto"},
		Commercial: []string{"mejor", "mejores", "comprar", "precio", "comparar", "opiniones", "barato"},
	},
	"fr": {
		Questions:  []string{"comment", "pourquoi", "quand", "où", "quel", "quelle", "quels", "quelles", "qui", "combien", "est-ce que", "que"},
		Commercial: []string{"meilleur", "meilleurs", "acheter", "prix", "comparatif", "avis", "pas cher"},
	},
	"de": {
		Questions:  []string{"wie", "was", "warum", "wann", "wo", "welche", "welcher", "wer", "wieviel", "wie viel"},
		Commercial: []string{"beste", "besten", "kaufen", "preis", "vergleich", "test", "günstig"},
	},
	"pt": {
		Questions:  []string{"como", "o que", "por que", "quando", "onde", "qual", "quais", "quem", "quanto"},
		Commercial: []string{"melhor", "melhores", "comprar", "preço", "comparar", "avaliações", "barato"},
	},
}

// indiaLocation is DataForSEO's location code for India.
const indiaLocation = 2356

// LanguagesFor picks the word lists that fit a website's market: its own
// language, plus Hindi in both scripts for India. An unknown language returns
// none, so only the long-search bucket applies.
func LanguagesFor(languageCode string, locationCode int) []string {
	primary := strings.ToLower(strings.TrimSpace(languageCode))
	if i := strings.IndexAny(primary, "-_"); i >= 0 {
		primary = primary[:i]
	}
	var out []string
	add := func(code string) {
		if _, ok := wordLists[code]; ok && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	add(primary)
	if primary == "hi" || locationCode == indiaLocation {
		add("hi")
		add("hi-latn")
		add("en")
	}
	return out
}

// Classifier sorts searches into the question and buying buckets with RE2
// patterns built from the word lists of the chosen languages.
type Classifier struct {
	question   *regexp.Regexp
	commercial *regexp.Regexp
}

// NewClassifier builds the patterns for languages (see LanguagesFor).
func NewClassifier(languages []string) Classifier {
	var start, anywhere, commercial []string
	for _, code := range languages {
		list, ok := wordLists[code]
		if !ok {
			continue
		}
		target := &start
		if list.Anywhere {
			target = &anywhere
		}
		for _, w := range list.Questions {
			*target = append(*target, regexp.QuoteMeta(w))
		}
		for _, w := range list.Commercial {
			commercial = append(commercial, regexp.QuoteMeta(w))
		}
	}
	// A word counts only between spaces or punctuation: \b is ASCII-only in RE2.
	edge := func(words []string, anchored bool) *regexp.Regexp {
		if len(words) == 0 {
			return nil
		}
		lead := `(?:^|[\s\p{P}])`
		if anchored {
			lead = `^`
		}
		return regexp.MustCompile(`(?i)` + lead + `(?:` + strings.Join(words, "|") + `)(?:$|[\s\p{P}])`)
	}
	c := Classifier{commercial: edge(commercial, false)}
	startRe, anyRe := edge(start, true), edge(anywhere, false)
	switch {
	case startRe != nil && anyRe != nil:
		c.question = regexp.MustCompile(startRe.String() + `|` + anyRe.String())
	case startRe != nil:
		c.question = startRe
	default:
		c.question = anyRe
	}
	return c
}

// IsQuestion reports whether the search starts with (or, for Hindi, holds) a
// question word, or ends in a question mark.
func (c Classifier) IsQuestion(query string) bool {
	if strings.HasSuffix(strings.TrimSpace(query), "?") {
		return true
	}
	return c.question != nil && c.question.MatchString(query)
}

// IsCommercial reports whether the search holds a buying or comparing word.
func (c Classifier) IsCommercial(query string) bool {
	return c.commercial != nil && c.commercial.MatchString(query)
}

// longQueryWords is the word count from which a search counts as a long,
// conversational one. It works for any language that separates words by spaces.
const longQueryWords = 8

// IsLong reports whether the search is long enough to read like a question
// typed to an AI assistant.
func IsLong(query string) bool { return len(strings.Fields(query)) >= longQueryWords }

// BrandTerms are the names the site's own brand searches hold: the project's
// name and the domain's own label ("example" for www.example.co.uk). Branded
// searches are left out of every opportunity.
func BrandTerms(name, domain string) []string {
	var terms []string
	if name = strings.TrimSpace(name); name != "" {
		terms = append(terms, name)
	}
	if label := domainLabel(domain); label != "" && !slices.ContainsFunc(terms, func(t string) bool { return strings.EqualFold(t, label) }) {
		terms = append(terms, label)
	}
	return terms
}

var secondLevel = []string{"co", "com", "org", "net", "gov", "edu", "ac", "or", "ne", "go"}

func domainLabel(domain string) string {
	host := HostOf(domain)
	parts := strings.Split(host, ".")
	switch {
	case len(parts) < 2:
		return ""
	case len(parts) >= 3 && len(parts[len(parts)-1]) == 2 && slices.Contains(secondLevel, parts[len(parts)-2]):
		return parts[len(parts)-3]
	default:
		return parts[len(parts)-2]
	}
}

// HostOf returns the lower-case host of a domain or URL without "www." or a
// port, or "" when there is none.
func HostOf(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if !strings.Contains(value, "://") {
		value = "https://" + value
	}
	u, err := url.Parse(value)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), "www.")
}

// SiteKey identifies a website inside a workspace for the once-ever free run:
// its host, or its project id when it has no domain.
func SiteKey(p Project) string {
	if host := HostOf(p.Domain); host != "" {
		return host
	}
	return "project:" + p.ID
}

// onHost reports whether host is domain or one of its subdomains.
func onHost(host, domain string) bool {
	return host != "" && domain != "" && (host == domain || strings.HasSuffix(host, "."+domain))
}
