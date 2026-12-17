// Package preamble defines the ticket line sent before SSH starts
package preamble

import "strings"

const (
	// Prefix identifies the wire format and separates it from the ticket
	Prefix = "phemera-session-v1 "
	// MaxBytes includes the trailing newline.
	// must fit into browser cookie, limited to 4096 bytes
	MaxBytes = 4096
)

// Parse returns the ticket from a line without its trailing newline
func Parse(line string) (string, bool) {
	ticket, ok := strings.CutPrefix(line, Prefix)
	if !ok || !ValidTicket(ticket) {
		return "", false
	}

	return ticket, true
}

// ValidTicket reports whether the ticket fits on one printable ASCII line
func ValidTicket(ticket string) bool {
	if ticket == "" || len(ticket) > MaxBytes-len(Prefix)-1 {
		return false
	}

	for _, b := range []byte(ticket) {
		if b < '!' || b > '~' {
			return false
		}
	}

	return true
}
