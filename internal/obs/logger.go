// Package obs is redivisor's observability surface — for now, just a
// thin zerolog wrapper that the rest of the codebase uses instead of
// reaching into zerolog directly. Keeping the abstraction here means
// later additions (Prometheus metrics, tracing) can grow next to it
// without rippling through every package.
package obs

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/rs/zerolog"
)

// Format selects how log lines are rendered.
type Format string

const (
	// FormatJSON is the production default: one JSON object per line,
	// machine-readable and friendly to log aggregators.
	FormatJSON Format = "json"
	// FormatConsole is the development default: colourised, human-
	// readable output with timestamps.
	FormatConsole Format = "console"
)

// Config controls logger construction.
type Config struct {
	Level  string // "trace", "debug", "info", "warn", "error", "fatal"
	Format Format
	Out    io.Writer // defaults to os.Stderr
}

// New returns a configured zerolog.Logger. Unknown levels fall back to
// info; unknown formats fall back to JSON.
func New(cfg Config) zerolog.Logger {
	if cfg.Out == nil {
		cfg.Out = os.Stderr
	}

	var w io.Writer = cfg.Out
	if cfg.Format == FormatConsole {
		w = zerolog.ConsoleWriter{Out: cfg.Out, TimeFormat: "15:04:05.000"}
	}

	level, err := zerolog.ParseLevel(strings.ToLower(cfg.Level))
	if err != nil || cfg.Level == "" {
		level = zerolog.InfoLevel
	}

	return zerolog.New(w).
		Level(level).
		With().
		Timestamp().
		Str("component", "redivisor").
		Logger()
}

type ctxKey struct{}

// IntoContext returns a copy of ctx carrying l as the request-scoped
// logger. Subsequent FromContext calls return that value.
func IntoContext(ctx context.Context, l zerolog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromContext returns the logger stored in ctx by IntoContext, or a
// disabled logger when no value is present so callers never have to
// nil-check.
func FromContext(ctx context.Context) zerolog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(zerolog.Logger); ok {
		return l
	}
	return zerolog.Nop()
}
