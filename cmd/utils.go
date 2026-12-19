package cmd

import (
	"log"
	"termtyper/database"
	"termtyper/typing"
)

func averageStringLen(strings []string) int {
	var totalLen int = 0
	var cnt int = 0

	for _, str := range strings {
		currentLen := len([]rune(dropAnsiCodes(str)))
		totalLen += currentLen
		cnt += 1
	}

	if cnt == 0 {
		cnt = 1
	}

	return totalLen / cnt
}

func averageLineLen(lines []string) int {
	linesLen := len(lines)
	if linesLen > 1 {
		lines = lines[:linesLen-1]
	}

	return averageStringLen(lines)
}

func saveTestResult(context *StateContext, outcome typing.TestOutcome, testType string, testValue int, isPunctuation bool) {
	userID := context.model.session.User.Id
	if userID <= 0 {
		return
	}

	record := &database.TestRecord{
		UserID:        userID,
		TestType:      testType,
		TestValue:     testValue,
		Duration:      outcome.Duration.Seconds(),
		WPM:           outcome.WPM,
		WordsTyped:    outcome.RawInputCount / 5,
		Accuracy:      outcome.Accuracy,
		IsPunctuation: isPunctuation,
		RawChars:      outcome.RawInputCount,
		MistakesCount: outcome.MistakesCount,
	}

	if err := context.model.stores.History.SaveTestRecord(record); err != nil {
		log.Printf("failed to save test result: %v", err)
	}
}
