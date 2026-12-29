package answercache

import (
	"regexp"
	"slices"
	"strings"
)

const minWords = 2

var (
	wordPattern   = regexp.MustCompile(`\d+(?:[.,]\d+)*|[\p{L}']+|[€%]`)
	numberPattern = regexp.MustCompile(`\d{5}`)

	phrases = strings.NewReplacer(
		"’", "'",
		"send back", "return", "sending back", "return", "give back", "return", "giving back", "return",
		"run out", "expire", "get my money back", "refund", "money back", "refund",
	)
	synonyms = pairs(`ship=delivery ships=delivery shipping=delivery deliver=delivery delivers=delivery
		clothes=clothing euros=euro €=euro percent=% expires=expire returning=return returns=return
		cannot=not can't=not don't=not doesn't=not`)
	fillers = words(`a an the i you we do does is are can could would will may to for of in at be been
		please hi hello hey there already possible possibly have has`)
	personal = words(`my mine our ours bought ordered got received arrived paid charged billed today tomorrow yesterday`)
)

func Key(question string) string {
	if numberPattern.MatchString(question) {
		return ""
	}
	var key []string
	for _, w := range wordPattern.FindAllString(phrases.Replace(strings.ToLower(question)), -1) {
		if personal[w] {
			return ""
		}
		if fillers[w] {
			continue
		}
		if s, ok := synonyms[w]; ok {
			w = s
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		key = append(key, w)
	}
	slices.Sort(key)
	key = slices.Compact(key)
	if len(key) < minWords {
		return ""
	}
	return strings.Join(key, " ")
}

func words(list string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(list) {
		set[w] = true
	}
	return set
}

func pairs(list string) map[string]string {
	m := map[string]string{}
	for _, p := range strings.Fields(list) {
		word, meaning, _ := strings.Cut(p, "=")
		m[word] = meaning
	}
	return m
}
