// Package logger constructs a zerolog logger configured per our conventions:
// JSON output to stdout, ISO timestamps, level from $LOG_LEVEL.
package logger

import (
	"os"
	"strings"

	"github.com/rs/zerolog"
)

// New returns a configured logger. service is added as a permanent field.
func New(service string) zerolog.Logger {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	lvl := zerolog.InfoLevel
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		if p, err := zerolog.ParseLevel(strings.ToLower(v)); err == nil {
			lvl = p
		}
	}
	zerolog.SetGlobalLevel(lvl)
	return zerolog.New(os.Stdout).With().
		Timestamp().
		Str("service", service).
		Logger()
}
