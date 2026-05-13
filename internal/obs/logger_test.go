package obs

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestNewJSONLogger(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := New(Config{Level: "info", Format: FormatJSON, Out: &buf})
	l.Info().Str("k", "v").Msg("hello")

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, buf.String())
	}
	if got["message"] != "hello" || got["k"] != "v" {
		t.Errorf("unexpected JSON: %v", got)
	}
}

func TestNewConsoleLogger(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := New(Config{Format: FormatConsole, Out: &buf})
	l.Info().Msg("hi")

	if !strings.Contains(buf.String(), "hi") {
		t.Errorf("console output missing message: %q", buf.String())
	}
}

func TestNewRespectsLevel(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := New(Config{Level: "warn", Format: FormatJSON, Out: &buf})

	l.Debug().Msg("debug")
	l.Info().Msg("info")
	if buf.Len() != 0 {
		t.Errorf("expected nothing at warn level, got %q", buf.String())
	}
	l.Warn().Msg("warn")
	if !strings.Contains(buf.String(), "warn") {
		t.Errorf("expected warn message, got %q", buf.String())
	}
}

func TestContextRoundTrip(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	l := New(Config{Format: FormatJSON, Out: &buf})
	ctx := IntoContext(context.Background(), l)

	got := FromContext(ctx)
	got.Info().Msg("via ctx")

	if !strings.Contains(buf.String(), "via ctx") {
		t.Errorf("expected logger to write via ctx, got %q", buf.String())
	}
}

func TestFromContextDefault(t *testing.T) {
	t.Parallel()

	// Without IntoContext the logger is a Nop — writes go nowhere but
	// the API never panics.
	l := FromContext(context.Background())
	if l.GetLevel() != zerolog.Disabled {
		t.Errorf("expected disabled logger, got level %s", l.GetLevel())
	}
}
