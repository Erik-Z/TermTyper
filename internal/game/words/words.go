package words

import (
	"embed"
	"encoding/json"
	"io/fs"
	"math/rand/v2"
	"path/filepath"
	"regexp"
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

type PunctuateFunc func(previousWord, currentWord string, index, maxIndex int) string

type WordGenerator struct {
	Count       int
	Punctuation bool
	Language    string

	Punctuate PunctuateFunc
	Rand      *rand.Rand
}

func NewGenerator() WordGenerator {
	return WordGenerator{
		Count:    300,
		Language: DefaultLanguage,
	}
}

func (gen *WordGenerator) languageName() string {
	if _, ok := languages[gen.Language]; ok {
		return gen.Language
	}
	return DefaultLanguage
}

func (gen *WordGenerator) pool() []string {
	name := gen.languageName()
	list := languages[name]
	if gen.Punctuation {
		return list.Words
	}

	if plain := plainWords[name]; len(plain) > 0 {
		return plain
	}
	return list.Words
}

func (gen *WordGenerator) random() float64 {
	if gen.Rand != nil {
		return gen.Rand.Float64()
	}
	return rand.Float64()
}

func (gen *WordGenerator) randomIntN(n int) int {
	if n <= 0 {
		return 0
	}
	if gen.Rand != nil {
		return gen.Rand.IntN(n)
	}
	return rand.IntN(n)
}

func (gen *WordGenerator) shuffle(words []string) {
	swap := func(i, j int) { words[i], words[j] = words[j], words[i] }
	if gen.Rand != nil {
		gen.Rand.Shuffle(len(words), swap)
		return
	}
	rand.Shuffle(len(words), swap)
}

func (gen *WordGenerator) randomElementFromArray(words []string) string {
	if len(words) == 0 {
		return ""
	}
	return words[gen.randomIntN(len(words))]
}

func (gen *WordGenerator) Generate() []rune {
	pool := append([]string(nil), gen.pool()...)
	gen.shuffle(pool)

	wordsNeeded := gen.Count
	if gen.Punctuation {
		wordsNeeded = int(float64(gen.Count) * 0.8)
	}
	amount := min(wordsNeeded, len(pool))

	words := make([]string, amount)
	previous := ""
	for i := range words {
		word := gen.decorateWord(previous, pool[i], i, amount)
		words[i] = word
		previous = word
	}
	return []rune(strings.Join(words, " "))
}

func (gen *WordGenerator) decorateWord(previousWord, word string, index, maxIndex int) string {
	if !gen.Punctuation {
		return word
	}
	return gen.punctuateWord(previousWord, word, index, maxIndex)
}

func (gen *WordGenerator) punctuateWord(previousWord, currentWord string, index, maxIndex int) string {
	if gen.Punctuate != nil {
		return gen.Punctuate(previousWord, currentWord, index, maxIndex)
	}

	lastChar := getLastChar(previousWord)
	word := currentWord

	language := gen.Language
	if language == "" {
		language = DefaultLanguage
	}
	currentLanguage := language
	if base, _, ok := strings.Cut(language, "_"); ok {
		currentLanguage = base
	}

	switch {
	case index == 0 || shouldCapitalize(lastChar):
		if currentLanguage != "code" {
			word = capitalizeFirstLetterOfEachWord(word)
		}

	case (gen.random() < 0.1 && lastChar != "." && lastChar != "," && index != maxIndex-2) || index == maxIndex-1:
		if roll := gen.random(); roll <= 0.8 {
			word += "."
		} else if roll <= 0.9 {
			word += "?"
		} else {
			word += "!"
		}

	case gen.random() < 0.01:
		word = `"` + word + `"`

	case gen.random() < 0.011:
		word = "'" + word + "'"

	case gen.random() < 0.012:
		word = gen.wrapWord(language, currentLanguage, word)

	case gen.random() < 0.013:
		if !strings.ContainsAny(lastChar, ",.;:") {
			word += ":"
		}

	case gen.random() < 0.014:
		if previousWord != "-" {
			word = "-"
		}

	case gen.random() < 0.015:
		word += ";"

	case gen.random() < 0.2 && lastChar != ",":
		word += ","

	case gen.random() < 0.25 && currentLanguage == "code":
		word = gen.randomElementFromArray(codeSymbolsFor(language))

	case gen.random() < 0.5 && currentLanguage == "english":
		word = gen.contract(word)
	}

	return word
}

func (gen *WordGenerator) wrapWord(language, currentLanguage, word string) string {
	if currentLanguage != "code" {
		return "(" + word + ")"
	}
	pairs := [][2]string{{"(", ")"}, {"{", "}"}, {"[", "]"}, {"<", ">"}}
	if language == "code_javascript" {
		pairs = append(pairs, [2]string{"`", "`"})
	}
	pair := pairs[gen.randomIntN(len(pairs))]
	return pair[0] + word + pair[1]
}

var codeSymbols = []string{"{", "}", "[", "]", "(", ")", ";", "=", "+", "%", "/"}

var codeSymbolsExtended = append(append([]string{}, codeSymbols...),
	"/*", "*/", "//", "!=", "==", "<=", ">=", "||", "&&", "<<", ">>",
	"%=", "&=", "*=", "++", "+=", "--", "-=", "/=", "^=", "|=")

var codeSymbolsJavaScript = append(append([]string{}, codeSymbols...), "`")

func codeSymbolsFor(language string) []string {
	switch {
	case language == "code_javascript":
		return codeSymbolsJavaScript
	case language == "code_arduino", strings.HasPrefix(language, "code_c") && language != "code_css":
		return codeSymbolsExtended
	default:
		return codeSymbols
	}
}

type contraction struct {
	pattern      *regexp.Regexp
	replacements []string
}

func newContraction(base string, replacements ...string) contraction {
	return contraction{
		pattern:      regexp.MustCompile(`(?i)^(\W*)` + regexp.QuoteMeta(base) + `(\W*)$`),
		replacements: replacements,
	}
}

var englishContractions = []contraction{
	newContraction("are", "aren't"),
	newContraction("can", "can't"),
	newContraction("could", "couldn't"),
	newContraction("did", "didn't"),
	newContraction("does", "doesn't"),
	newContraction("do", "don't"),
	newContraction("had", "hadn't"),
	newContraction("has", "hasn't"),
	newContraction("have", "haven't"),
	newContraction("is", "isn't"),
	newContraction("it", "it's", "it'll"),
	newContraction("i", "i'm", "i'll", "i've", "i'd"),
	newContraction("you", "you'll", "you're", "you've", "you'd"),
	newContraction("that", "that's", "that'll", "that'd"),
	newContraction("must", "mustn't", "must've"),
	newContraction("there", "there's", "there'll", "there'd"),
	newContraction("he", "he's", "he'll", "he'd"),
	newContraction("she", "she's", "she'll", "she'd"),
	newContraction("we", "we're", "we'll", "we'd"),
	newContraction("they", "they're", "they'll", "they'd"),
	newContraction("should", "shouldn't", "should've"),
	newContraction("was", "wasn't"),
	newContraction("were", "weren't"),
	newContraction("will", "won't"),
	newContraction("would", "wouldn't", "would've"),
	newContraction("going", "goin'"),
}

func (gen *WordGenerator) contract(word string) string {
	for _, c := range englishContractions {
		match := c.pattern.FindStringSubmatch(word)
		if match == nil {
			continue
		}
		replacement := gen.randomElementFromArray(c.replacements)
		if first, _ := utf8.DecodeRuneInString(word); unicode.IsUpper(first) {
			replacement = capitalizeFirstLetter(replacement)
			if len(word) > 1 && word == strings.ToUpper(word) {
				replacement = strings.ToUpper(replacement)
			}
		}
		return match[1] + replacement + match[2]
	}
	return word
}

func getLastChar(s string) string {
	if s == "" {
		return ""
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return string(r)
}

var sentenceEndPattern = regexp.MustCompile(`[?!.]`)

func shouldCapitalize(lastChar string) bool {
	return sentenceEndPattern.MatchString(lastChar)
}

func capitalizeFirstLetter(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

func capitalizeFirstLetterOfEachWord(s string) string {
	words := strings.Split(s, " ")
	for i, word := range words {
		words[i] = capitalizeFirstLetter(word)
	}
	return strings.Join(words, " ")
}
