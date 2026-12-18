package preamble_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/preamble"
)

const maxTicketBytes = 4096 - len("phemera-session-v1 ") - 1

func TestParsePreservesTicket(t *testing.T) {
	// arrange
	const line = "phemera-session-v1 MiXeD.abc-123_+/="

	// act
	ticket, ok := preamble.Parse(line)

	// assert
	require.True(t, ok)
	assert.Equal(t, "MiXeD.abc-123_+/=", ticket)
}

func TestParseRejectsMalformedLines(t *testing.T) {
	// arrange
	cases := map[string]string{
		"empty":             "",
		"missing version":   "ticket",
		"unknown version":   "phemera-session-v2 ticket",
		"missing separator": "phemera-session-v1ticket",
		"tab separator":     "phemera-session-v1\tticket",
		"extra space":       "phemera-session-v1  ticket",
		"missing ticket":    "phemera-session-v1 ",
		"extra field":       "phemera-session-v1 ticket extra",
		"trailing newline":  "phemera-session-v1 ticket\n",
		"one byte over":     "phemera-session-v1 " + strings.Repeat("x", maxTicketBytes+1),
	}

	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			// act
			ticket, ok := preamble.Parse(line)

			// assert
			assert.False(t, ok)
			assert.Empty(t, ticket)
		})
	}
}

func TestParseWireLimit(t *testing.T) {
	// arrange
	want := strings.Repeat("x", maxTicketBytes)

	// act
	ticket, ok := preamble.Parse("phemera-session-v1 " + want)

	// assert
	require.True(t, ok)
	assert.Equal(t, want, ticket)
}

func TestValidTicket(t *testing.T) {
	// arrange
	cases := map[string]struct {
		ticket string
		want   bool
	}{
		"first printable": {"!", true},
		"last printable":  {"~", true},
		"maximum length":  {strings.Repeat("x", maxTicketBytes), true},
		"one byte over":   {strings.Repeat("x", maxTicketBytes+1), false},
		"empty":           {"", false},
		"space":           {"a b", false},
		"tab":             {"a\tb", false},
		"carriage return": {"a\rb", false},
		"newline":         {"a\nb", false},
		"null byte":       {"a\x00b", false},
		"delete":          {"a\x7fb", false},
		"non-ASCII":       {"café", false},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			// act
			valid := preamble.ValidTicket(test.ticket)

			// assert
			assert.Equal(t, test.want, valid)
		})
	}
}
