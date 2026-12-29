// Package gatewayaddr validates client-reachable session-gateway addresses.
package gatewayaddr

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Validate checks the host:port syntax without resolving the host or dialing it.
func Validate(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || strings.ContainsAny(host, " /?#@\t\r\n%\\") {
		return errors.New("want a gateway address in host:port format")
	}

	ip, _ := netip.ParseAddr(host)
	if ip.IsUnspecified() {
		return errors.New("want a client-reachable gateway host")
	}

	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return errors.New("want a valid gateway port")
	}

	return nil
}
