// Package hostport validates host:port addresses without resolving or dialing them.
package hostport

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

var (
	// ErrHost indicates malformed host:port syntax or an invalid host.
	ErrHost = errors.New("want an address in host:port format with a valid host")
	// ErrPort indicates a missing, non-numeric or out-of-range port.
	ErrPort = errors.New("want a valid port")
	// ErrUnspecified indicates an unspecified IP used as a dial address.
	ErrUnspecified = errors.New("want a client-reachable host")
)

// Validate checks a non-empty host and a numeric port from 1 to 65535.
// It accepts unspecified IP addresses.
func Validate(address string) error {
	_, err := parse(address)

	return err
}

// ValidateDialAddress also rejects unspecified IP addresses.
func ValidateDialAddress(address string) error {
	ip, err := parse(address)
	if err != nil {
		return err
	}

	if ip.Unmap().IsUnspecified() {
		return ErrUnspecified
	}

	return nil
}

func parse(address string) (netip.Addr, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return netip.Addr{}, ErrHost
	}

	ip, err := netip.ParseAddr(host)
	if err == nil {
		if ip.Zone() != "" || (strings.HasPrefix(address, "[") && !ip.Is6()) {
			return netip.Addr{}, ErrHost
		}
	} else if strings.HasPrefix(address, "[") || !validHostname(host) {
		return netip.Addr{}, ErrHost
	}

	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return netip.Addr{}, ErrPort
	}

	return ip, nil
}

func validHostname(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return false
	}

	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}

		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}

	return true
}
