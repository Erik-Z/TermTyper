package words

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode"
)

// seededGenerator makes a generator with a repeatable random source.
func seededGenerator(language string) *WordGenerator {
	gen := NewGenerator()
	gen.Language = language
	gen.Rand = rand.New(rand.NewPCG(7, 11))
	return &gen
}

func TestPunctuationLastWordEndsSentence(t *testing.T) {
	gen := seededGenerator("english")
	for i := 0; i < 100; i++ {
		word := gen.punctuateWord("word", "word", 9, 10)
		if last := getLastChar(word); !strings.ContainsAny(last, ".!?") {
			t.Fatalf("last word %q does not end with a sentence ender", word)
		}
	}
}

func TestPunctuationHasNoDoubledMarks(t *testing.T) {
	for _, language := range []string{"english", "english_1k", "english_450k"} {
		gen := seededGenerator(language)
		gen.Count = 200
		gen.Punctuation = true

		text := string(gen.Generate())
		for _, bad := range []string{".,", ",,"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: %q in %q", language, bad, text)
			}
		}
	}
}

func TestPunctuationCapitalizesAfterSentence(t *testing.T) {
	gen := seededGenerator("english")
	for _, previous := range []string{"word.", "word?", "word!"} {
		word := gen.punctuateWord(previous, "next", 3, 10)
		if first := []rune(word)[0]; !unicode.IsUpper(first) {
			t.Errorf("after %q got %q, want a capital", previous, word)
		}
	}
}

func TestContractionKeepsCase(t *testing.T) {
	gen := seededGenerator("english")
	for _, tc := range []struct{ in, prefix string }{
		{"It", "It"},
		{"it", "it"},
		{"IT", "IT"},
	} {
		got := gen.contract(tc.in)
		if !strings.HasPrefix(got, tc.prefix) {
			t.Errorf("contract(%q) = %q, want prefix %q", tc.in, got, tc.prefix)
		}
		if !strings.Contains(got, "'") {
			t.Errorf("contract(%q) = %q, want a contraction", tc.in, got)
		}
	}
}

func TestCodeLanguagesEmitSymbols(t *testing.T) {
	gen := seededGenerator("code_javascript")
	for i := 0; i < 1000; i++ {
		word := gen.punctuateWord("x", "word", 5, 10)
		for _, r := range word {
			if strings.ContainsRune("{}[]();=+%/<>&|*^-`", r) {
				return
			}
		}
	}
	t.Fatal("code punctuation never emitted a symbol")
}

func TestPunctuationOffAndOverride(t *testing.T) {
	gen := NewGenerator()

	if got := gen.decorateWord("", "word", 0, 1); got != "word" {
		t.Errorf("punctuation off was decorated: %q", got)
	}

	gen.Punctuation = true
	gen.Punctuate = func(previousWord, currentWord string, index, maxIndex int) string {
		return "override"
	}
	if got := gen.decorateWord("", "word", 0, 1); got != "override" {
		t.Errorf("override not used: %q", got)
	}
}

func TestGenerateWithPunctuation(t *testing.T) {
	gen := NewGenerator()
	gen.Count = 50
	gen.Punctuation = true

	result := gen.Generate()

	if len(result) == 0 {
		t.Error("Generated runes should not be empty")
	}

	resultStr := string(result)

	t.Logf("Generated text: %s", resultStr)

	hasPunctuation := false
	for _, r := range result {
		if strings.ContainsRune(".,!?;()\"", r) {
			hasPunctuation = true
			break
		}
	}

	if !hasPunctuation {
		t.Error("Generated text should contain punctuation")
	}

	openParens := strings.Count(resultStr, "(")
	closeParens := strings.Count(resultStr, ")")
	if openParens != closeParens {
		t.Errorf("Unbalanced parentheses: %d open vs %d close", openParens, closeParens)
	}

	quotes := strings.Count(resultStr, "\"")
	if quotes%2 != 0 {
		t.Errorf("Unbalanced quotes: %d quotes (should be even)", quotes)
	}

	// There should be a space before opening ( and "
	runes := []rune(resultStr)
	insideQuotes := false
	for i, r := range runes {
		if r == '"' {
			if insideQuotes {
				insideQuotes = false
			} else {
				// Opening quote - should have space before it
				if i > 0 && runes[i-1] != ' ' && runes[i-1] != '(' && runes[i-1] != ')' {
					t.Errorf("Missing space before opening quote at position %d: ...%s...", i, resultStr[max(0, i-10):min(len(resultStr), i+10)])
				}
				insideQuotes = true
			}
		}
		if r == '(' {
			if i > 0 && runes[i-1] != ' ' && runes[i-1] != '"' {
				t.Errorf("Missing space before '(' at position %d: ...%s...", i, resultStr[max(0, i-10):min(len(resultStr), i+10)])
			}
		}
	}
}

func TestGenerateWithoutPunctuation(t *testing.T) {
	gen := NewGenerator()
	gen.Count = 50
	gen.Punctuation = false

	result := gen.Generate()

	for _, r := range result {
		if strings.ContainsRune(".,!?;()\"", r) {
			t.Errorf("Generated text should not contain punctuation when Punctuation is false, found: %c", r)
		}
	}
}

func TestGenerateWithoutPunctuationHasNoCapitals(t *testing.T) {
	for _, language := range Languages() {
		gen := NewGenerator()
		gen.Language = language
		gen.Count = 50

		text := string(gen.Generate())
		for _, r := range text {
			if unicode.IsUpper(r) {
				t.Fatalf("%s: uppercase %q in %q", language, r, text)
			}
		}
	}
}

func TestPlainPoolDropsCapitalizedWords(t *testing.T) {
	gen := NewGenerator()
	gen.Language = "english"

	for _, word := range gen.pool() {
		if word != strings.ToLower(word) {
			t.Errorf("plain pool has capitalized word %q", word)
		}
	}

	gen.Punctuation = true
	found := false
	for _, word := range gen.pool() {
		if word == "I" {
			found = true
			break
		}
	}
	if !found {
		t.Error("punctuated pool should keep the pronoun I")
	}
}

func TestCapitalizationAfterEndPunct(t *testing.T) {
	gen := NewGenerator()
	gen.Count = 100
	gen.Punctuation = true

	result := gen.Generate()
	resultStr := string(result)

	t.Logf("Generated text: %s", resultStr)

	runes := []rune(resultStr)
	for i := 0; i < len(runes)-1; i++ {
		if runes[i] == '.' || runes[i] == '!' || runes[i] == '?' {
			// Next non-space, non-quote character should be uppercase
			for j := i + 1; j < len(runes); j++ {
				if runes[j] == '"' {
					// Skip opening quote
					continue
				}
				if runes[j] != ' ' {
					if runes[j] >= 'a' && runes[j] <= 'z' {
						t.Errorf("Word after sentence-ending punctuation should be capitalized: found %c at position %d (context: ...%s...)", runes[j], j, resultStr[max(0, i-5):min(len(resultStr), i+10)])
					}
					break
				}
			}
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func TestLanguagesLoaded(t *testing.T) {
	names := Languages()
	if len(names) < 10 {
		t.Fatalf("languages = %d, want the embedded set", len(names))
	}
	for _, name := range names {
		if len(languages[name].Words) == 0 {
			t.Errorf("language %q has no words", name)
		}
	}
}

func TestLanguagesAreOrdered(t *testing.T) {
	names := Languages()
	if names[0] != "english" {
		t.Errorf("first language = %q, want english", names[0])
	}

	index := func(name string) int {
		for i, n := range names {
			if n == name {
				return i
			}
		}
		return -1
	}

	numbered := []string{"english_1k", "english_5k", "english_10k", "english_25k", "english_450k"}
	for i := 0; i < len(numbered)-1; i++ {
		if index(numbered[i]) > index(numbered[i+1]) {
			t.Errorf("%q listed after %q: %v", numbered[i], numbered[i+1], names)
		}
	}

	// Every core list comes before the special-purpose ones.
	seenSpecial := false
	for _, name := range names {
		if !isCoreList(name) {
			seenSpecial = true
		} else if seenSpecial {
			t.Errorf("core list %q is interleaved with the special lists: %v", name, names)
		}
	}
}

func TestGenerateUsesSelectedLanguage(t *testing.T) {
	gen := NewGenerator()
	gen.Language = "english_1k"
	gen.Count = 25

	pool := make(map[string]bool)
	for _, w := range languages["english_1k"].Words {
		pool[w] = true
	}

	for _, word := range strings.Fields(string(gen.Generate())) {
		if !pool[word] {
			t.Errorf("word %q is not in english_1k", word)
		}
	}
}

func TestUnknownLanguageFallsBack(t *testing.T) {
	gen := NewGenerator()
	gen.Language = "klingon"
	gen.Count = 10

	if got := string(gen.Generate()); got == "" {
		t.Error("unknown language should fall back to the default pool")
	}
}
