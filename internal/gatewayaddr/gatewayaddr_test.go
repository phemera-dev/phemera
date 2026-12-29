package gatewayaddr_test

import (
	"testing"

	"github.com/phemera-dev/phemera/internal/gatewayaddr"
)

func TestValidate(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"localhost:1", "127.0.0.1:8443", "gateway.example:443", "gateway.example:65535",
		"[::1]:8443", "[2001:db8::1]:443",
	} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := gatewayaddr.Validate(address); err != nil {
				t.Fatalf("valid address rejected: %v", err)
			}
		})
	}

	for _, address := range []string{
		"", "gateway.example", ":8443", "0.0.0.0:8443", "[::]:8443", "::1:8443",
		"https://gateway.example:443", "gateway.example:", "gateway.example:0",
		"gateway.example:-1", "gateway.example:65536", "gateway.example:https",
		"gateway host:443", "gateway\thost:443", "gateway\rhost:443", "gateway\nhost:443",
		"gateway/host:443", "gateway?host:443", "gateway#host:443", "gateway@host:443",
		"gateway%host:443", "gateway\\host:443", "[fe80::1%eth0]:443",
	} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := gatewayaddr.Validate(address); err == nil {
				t.Fatal("invalid address accepted")
			}
		})
	}
}
