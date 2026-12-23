package words

import (
	"embed"
	"encoding/json"
	"io/fs"
	"math/rand/v2"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const DefaultLanguage = "english"

//go:embed embeds/languages/*.json
var languageFiles embed.FS

type WordList struct {
	Name  string   `json:"name"`
	Words []string `json:"words"`
}

var languages = loadLanguages()

var plainWords = lowercaseWords(languages)

func lowercaseWords(lists map[string]WordList) map[string][]string {
	plain := make(map[string][]string, len(lists))
	for name, list := range lists {
		for _, word := range list.Words {
			if word == strings.ToLower(word) {
				plain[name] = append(plain[name], word)
			}
		}
	}
	return plain
}

func loadLanguages() map[string]WordList {
	paths, err := fs.Glob(languageFiles, "embeds/languages/*.json")
	if err != nil {
		panic(err)
	}

	lists := make(map[string]WordList, len(paths))
	for _, path := range paths {
		data, err := languageFiles.ReadFile(path)
		if err != nil {
			panic(err)
		}

		var list WordList
		if err := json.Unmarshal(data, &list); err != nil {
			panic("words: " + path + ": " + err.Error())
		}
		if list.Name == "" {
			list.Name = strings.TrimSuffix(filepath.Base(path), ".json")
		}
		if len(list.Words) == 0 {
			panic("words: " + path + " has no words")
		}

		lists[list.Name] = list
	}
	return lists
}

func Languages() []string {
	names := make([]string, 0, len(languages))
	for name := range languages {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := names[i], names[j]
		if coreA, coreB := isCoreList(a), isCoreList(b); coreA != coreB {
			return coreA
		}
		la, lb := len(languages[a].Words), len(languages[b].Words)
		if la != lb {
			return la < lb
		}
		return a < b
	})
	return names
}

func isCoreList(name string) bool {
	if name == "english" {
		return true
	}
	rest, ok := strings.CutPrefix(name, "english_")
	if !ok || !strings.HasSuffix(rest, "k") {
		return false
	}
	digits := strings.TrimSuffix(rest, "k")
	if digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

type WordGenerator struct {
	Count       int
	Punctuation bool
	Language    string
	currentPool []string
}

func NewGenerator() WordGenerator {
	return WordGenerator{
		Count:    300,
		Language: DefaultLanguage,
	}
}

func (gen *WordGenerator) pool() []string {
	name := gen.Language
	list, ok := languages[name]
	if !ok {
		name = DefaultLanguage
		list = languages[name]
	}
	if gen.Punctuation {
		return list.Words
	}
	// Without punctuation the test is plain words: proper nouns, acronyms and
	// the pronoun "I" would show capital letters the player never types.
	if plain := plainWords[name]; len(plain) > 0 {
		return plain
	}
	return list.Words
}

func (gen *WordGenerator) Generate() []rune {
	pool := append([]string(nil), gen.pool()...)
	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })

	wordsNeeded := gen.Count
	if gen.Punctuation {
		wordsNeeded = int(float64(gen.Count) * 0.8)
	}

	amount := min(wordsNeeded, len(pool))
	words := pool[0:amount]
	gen.currentPool = pool

	if !gen.Punctuation {
		return []rune(strings.Join(words, " "))
	}

	return gen.generateWithPunctuation(words)
}

func (gen *WordGenerator) generateWithPunctuation(words []string) []rune {
	var result []rune
	sentenceStart := true

	for i, word := range words {
		currentWord := word
		if sentenceStart {
			currentWord = capitalizeFirst(word)
			sentenceStart = false
		}

		result = append(result, []rune(currentWord)...)

		if i == len(words)-1 {
			result = append(result, '.')
			break
		}

		nextPunct := gen.getNextPunctuation(i, len(words))
		result = append(result, nextPunct...)

		if containsEndPunct(nextPunct) {
			sentenceStart = true
		}
	}

	return result
}

func (gen *WordGenerator) getNextPunctuation(currentIdx, totalWords int) []rune {
	remaining := totalWords - currentIdx - 1

	if remaining <= 0 {
		return []rune{'.'}
	}

	roll := rand.Float64()

	switch {
	case roll < 0.15 && remaining > 5:
		return gen.generateParenthesis()
	case roll < 0.25 && remaining > 3:
		return gen.generateQuotedPhrase()
	case roll < 0.35:
		return []rune{';', ' '}
	case roll < 0.45:
		return []rune{',', ' '}
	case roll < 0.55 && remaining > 1:
		return []rune{'.', ' '}
	case roll < 0.65 && remaining > 1:
		return []rune{'!', ' '}
	case roll < 0.75 && remaining > 1:
		return []rune{'?', ' '}
	default:
		return []rune{' '}
	}
}

func (gen *WordGenerator) generateParenthesis() []rune {
	var words []rune
	words = append(words, ' ')
	words = append(words, '(')
	wordCount := rand.IntN(3) + 1
	for i := 0; i < wordCount; i++ {
		if i > 0 {
			words = append(words, ' ')
		}
		words = append(words, []rune(gen.randomWord())...)
	}
	words = append(words, ')')
	words = append(words, ' ')
	return words
}

func (gen *WordGenerator) generateQuotedPhrase() []rune {
	var words []rune
	words = append(words, ' ')
	words = append(words, '"')
	wordCount := rand.IntN(4) + 1
	for i := 0; i < wordCount; i++ {
		if i > 0 {
			words = append(words, ' ')
		}
		words = append(words, []rune(gen.randomWord())...)
	}
	words = append(words, '"')
	words = append(words, ' ')
	return words
}

func (gen *WordGenerator) randomWord() string {
	if len(gen.currentPool) == 0 {
		return ""
	}
	return gen.currentPool[rand.IntN(len(gen.currentPool))]
}

func containsEndPunct(r []rune) bool {
	for _, c := range r {
		if c == '.' || c == '!' || c == '?' {
			return true
		}
	}
	return false
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}
