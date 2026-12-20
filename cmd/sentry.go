package cmd

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/getsentry/sentry-go"
)

func InitSentry() func() {
	dsn := os.Getenv("SENTRY_DSN")
	if dsn == "" {
		return func() {}
	}

	environment := envOr("SENTRY_ENVIRONMENT", "development")
	err := sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      environment,
		Release:          "termtyper@" + Version,
		AttachStacktrace: true,
		EnableTracing:    true,
		TracesSampleRate: traceSampleRate(environment),
	})
	if err != nil {
		log.Printf("sentry init failed: %v", err)
		return func() {}
	}

	return func() { sentry.Flush(2 * time.Second) }
}

func CaptureError(err error) {
	if err == nil {
		return
	}
	sentry.CaptureException(err)
	sentry.Flush(2 * time.Second)
}

func RecoverSession() {
	if r := recover(); r != nil {
		sentry.CurrentHub().Recover(r)
		sentry.Flush(2 * time.Second)
	}
}

func TraceSession(remote string) func() {
	span := sentry.StartSpan(context.Background(), "ssh.session", sentry.WithDescription(remote))
	return span.Finish
}

func traceSampleRate(environment string) float64 {
	if raw := os.Getenv("SENTRY_TRACES_SAMPLE_RATE"); raw != "" {
		if rate, err := strconv.ParseFloat(raw, 64); err == nil && rate >= 0 && rate <= 1 {
			return rate
		}
	}
	if environment == "production" {
		return 0.1
	}
	return 1.0
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
