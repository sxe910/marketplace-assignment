package search

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
)

// MinQueryLen is the shortest normalized query worth sending to the database.
const MinQueryLen = 2

// MatchSQL is the WHERE condition for a search. q is the placeholder of the
// normalized query (e.g. "$3"); name_normalized is in the same form, so the
// query needs no LIKE escaping (Normalize leaves only letters, digits and
// single spaces). Both branches can use the GIN trigram index:
//   - LIKE '%q%'  finds partial names ("elden" → "Elden Ring …")
//   - q <% name   finds typos ("witcer" → "The Witcher 3 …"). This is
//     word_similarity(q, name) >= pg_trgm.word_similarity_threshold, which
//     migration 00001 sets to 0.3 for the database.
func MatchSQL(q string) string {
	return fmt.Sprintf("(p.name_normalized LIKE '%%' || %[1]s || '%%' OR %[1]s <%% p.name_normalized)", q)
}

// ScoreSQL ranks matches: a word that starts with the query counts most, then
// how well the query matches part of the name (typos), then the whole name,
// plus a small popularity boost (popularity is 0-1000, so at most +0.1) that
// only breaks near-ties.
func ScoreSQL(q string) string {
	return fmt.Sprintf(`(
		CASE WHEN p.name_normalized LIKE %[1]s || '%%' OR p.name_normalized LIKE '%% ' || %[1]s || '%%' THEN 3 ELSE 0 END
		+ 2 * word_similarity(%[1]s, p.name_normalized)
		+ similarity(%[1]s, p.name_normalized)
		+ p.popularity / 10000.0)`, q)
}

// Highlight returns the [start, end) ranges of name that match the query, in
// UTF-16 code units, so a browser can slice the string directly. A query word
// matches the start of a name word, compared after normalization (case and
// accents ignored). Typo matches have no exact span and are not highlighted.
func Highlight(name, query string) [][2]int {
	tokens := strings.Fields(Normalize(query))
	if len(tokens) == 0 {
		return nil
	}

	type word struct {
		start int // UTF-16 offset
		runes []rune
	}
	var words []word
	var cur []rune
	start, pos := 0, 0
	flush := func() {
		if len(cur) > 0 {
			words = append(words, word{start, cur})
			cur = nil
		}
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if len(cur) == 0 {
				start = pos
			}
			cur = append(cur, r)
		} else {
			flush()
		}
		pos += utf16.RuneLen(r)
	}
	flush()

	var out [][2]int
	for _, w := range words {
		norm := []rune(Normalize(string(w.runes)))
		best := 0
		for _, t := range tokens {
			tr := []rune(t)
			if len(tr) > best && len(tr) <= len(norm) && string(norm[:len(tr)]) == t {
				best = len(tr)
			}
		}
		if best == 0 {
			continue
		}
		// Normalize keeps one rune per letter (accents are dropped from
		// precomposed letters), so the first `best` runes of the original
		// word are the matched prefix.
		end := w.start
		for _, r := range w.runes[:min(best, len(w.runes))] {
			end += utf16.RuneLen(r)
		}
		out = append(out, [2]int{w.start, end})
	}
	return out
}

// Listing names look like "Elden Ring Steam Key GLOBAL". BaseTitle drops the
// platform/region suffix, so "Did you mean…" suggests a search for the game
// rather than one specific edition.
var listingSuffix = regexp.MustCompile(`(?i)\s+(Steam|GOG\.COM|Epic Games|EA App|Ubisoft Connect|Battle\.net|Xbox Live|PSN|Nintendo eShop)\s+(Key|Gift Card)\b.*$`)

func BaseTitle(name string) string {
	return strings.TrimSpace(listingSuffix.ReplaceAllString(name, ""))
}
