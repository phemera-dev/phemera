package logging_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/logging"
)

func TestNewWritesJSON(t *testing.T) {
	t.Parallel()

	// arrange
	var out bytes.Buffer

	logger := logging.New(&out, slog.LevelInfo, logging.FormatJSON)

	// act
	logger.Info("started", "address", "127.0.0.1:8080")

	// assert
	var line map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &line))
	assert.Equal(t, "started", line["msg"])
	assert.Equal(t, "127.0.0.1:8080", line["address"])
}

func TestNewWritesText(t *testing.T) {
	t.Parallel()

	// arrange
	var out bytes.Buffer

	logger := logging.New(&out, slog.LevelInfo, logging.FormatText)

	// act
	logger.Info("started", "address", "127.0.0.1:8080")

	// assert
	assert.Contains(t, out.String(), `msg=started address=127.0.0.1:8080`)
}

func TestNewDropsLinesBelowTheLevel(t *testing.T) {
	t.Parallel()

	// arrange
	var out bytes.Buffer

	logger := logging.New(&out, slog.LevelWarn, logging.FormatJSON)

	// act
	logger.Info("started")

	// assert
	assert.Empty(t, out.String())
}

func TestFromContextReturnsTheLoggerFromNewContext(t *testing.T) {
	t.Parallel()

	// arrange
	logger := logging.New(&bytes.Buffer{}, slog.LevelInfo, logging.FormatJSON)
	ctx := logging.NewContext(t.Context(), logger)

	// act
	got := logging.FromContext(ctx)

	// assert
	assert.Same(t, logger, got)
}

func TestFromContextFallsBackToTheDefault(t *testing.T) {
	t.Parallel()

	// act
	got := logging.FromContext(t.Context())

	// assert
	assert.Same(t, slog.Default(), got)
}

func TestParseLevelReturnsTheLevelWithThatName(t *testing.T) {
	t.Parallel()

	tests := map[string]slog.Level{
		"debug": slog.LevelDebug,
		"info":  slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"error": slog.LevelError,
	}

	for value, want := range tests {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			// act
			level, err := logging.ParseLevel(value)

			// assert
			require.NoError(t, err)
			assert.Equal(t, want, level)
		})
	}
}

func TestParseLevelIgnoresLetterCase(t *testing.T) {
	t.Parallel()

	// act
	level, err := logging.ParseLevel("DEBUG")

	// assert
	require.NoError(t, err)
	assert.Equal(t, slog.LevelDebug, level)
}

func TestParseLevelRejectsAnUnknownName(t *testing.T) {
	t.Parallel()

	// act
	_, err := logging.ParseLevel("loud")

	// assert
	require.EqualError(t, err, `unknown log level "loud", want debug, info, warn or error`)
}

func TestParseFormatReturnsTheFormatWithThatName(t *testing.T) {
	t.Parallel()

	tests := map[string]logging.Format{
		"json": logging.FormatJSON,
		"text": logging.FormatText,
	}

	for value, want := range tests {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			// act
			format, err := logging.ParseFormat(value)

			// assert
			require.NoError(t, err)
			assert.Equal(t, want, format)
		})
	}
}

func TestParseFormatIgnoresLetterCase(t *testing.T) {
	t.Parallel()

	// act
	format, err := logging.ParseFormat("Text")

	// assert
	require.NoError(t, err)
	assert.Equal(t, logging.FormatText, format)
}

func TestParseFormatRejectsAnUnknownName(t *testing.T) {
	t.Parallel()

	// act
	_, err := logging.ParseFormat("xml")

	// assert
	require.EqualError(t, err, `unknown log format "xml", want json or text`)
}
