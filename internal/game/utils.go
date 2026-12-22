package game

import (
	"log"
	"termtyper/internal/game/stats"
	"termtyper/internal/game/typing"
	"termtyper/internal/ports"
)

func saveTestResult(context *StateContext, outcome typing.TestOutcome, testType string, testValue int, isPunctuation bool) {
	userID := context.model.session.User.Id
	if userID <= 0 {
		return
	}

	record := &ports.TestRecord{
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
		XP:            stats.XPForTest(outcome.WPM, outcome.Accuracy),
	}

	if err := context.model.stores.History.SaveTestRecord(record); err != nil {
		log.Printf("failed to save test result: %v", err)
	}
}
