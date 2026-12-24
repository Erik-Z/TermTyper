package game

import (
	"log"
	"math"

	"termtyper/internal/game/stats"
	"termtyper/internal/game/typing"
	"termtyper/internal/ports"
)

func saveTestResult(context *StateContext, outcome typing.TestOutcome, testType string, testValue int, isPunctuation bool) {
	userID := context.model.session.User.Id
	if userID <= 0 {
		return
	}

	xp := stats.XPForTest(outcome.RawInputCount/5, outcome.Accuracy)
	if outcome.Failed {
		xp = int(math.Ceil(float64(xp) / 10.0))
	}

	if outcome.Failed {
		if err := context.model.stores.History.AddLifetimeStats(
			userID, xp,
			outcome.Duration,
			outcome.RawInputCount/5,
			outcome.RawInputCount,
			outcome.MistakesCount,
		); err != nil {
			log.Printf("failed to update lifetime stats: %v", err)
		}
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
		XP:            xp,
	}

	if err := context.model.stores.History.SaveTestRecord(record); err != nil {
		log.Printf("failed to save test result: %v", err)
	}
}
