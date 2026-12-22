package sshbackend

import (
	"context"
	"time"

	"github.com/getsentry/sentry-go"
)

// RecoverSession reports a panic in one SSH session without killing the
// server.
func RecoverSession() {
	if r := recover(); r != nil {
		sentry.CurrentHub().Recover(r)
		sentry.Flush(2 * time.Second)
	}
}

// TraceSession starts a span for one SSH session and returns its finish
// function.
func TraceSession(remote string) func() {
	span := sentry.StartSpan(context.Background(), "ssh.session", sentry.WithDescription(remote))
	return span.Finish
}
