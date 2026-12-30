package hostport_test

import (
	"testing"

	"github.com/phemera-dev/phemera/internal/hostport"
)

func TestValidateAcceptsLocalAddresses(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"ssh_proxy:2022", "authority_internal:8081", "[fe80::1%eth0]:2022", "[fe80::1%eth0.42]:2022"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.Validate(address); err != nil {
				t.Fatalf("valid address rejected: %v", err)
			}
		})
	}
}

func TestValidateDialAddressRejectsUnderscores(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"ssh_proxy:2022", "authority_internal:8081"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.ValidateDialAddress(address); err == nil {
				t.Fatal("invalid dial address accepted")
			}
		})
	}
}

func TestValidateRejectsInvalidZones(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"[fe80::1%]:2022", "[fe80::1%eth 0]:2022", "[fe80::1%eth/0]:2022", "[fe80::1%eth\x1b]:2022", "[fe80::1%eth%0]:2022"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.Validate(address); err == nil {
				t.Fatal("invalid zone accepted")
			}
		})
	}
}

func TestValidateDialAddressAcceptsValidAddresses(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"localhost:1", "127.0.0.1:8443", "gateway.example:443", "gateway.example:65535",
		"[::1]:8443", "gateway.example.:443", "[::ffff:127.0.0.1]:443", "[2001:db8::1]:443",
	} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.ValidateDialAddress(address); err != nil {
				t.Fatalf("valid address rejected: %v", err)
			}
		})
	}
}

func TestValidateDialAddressRejectsInvalidAddresses(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"", "gateway.example", ":8443", "0.0.0.0:8443", "[::]:8443", "::1:8443",
		"https://gateway.example:443", "gateway.example:", "gateway.example:0",
		"gateway.example:-1", "gateway.example:65536", "gateway.example:https",
		"gateway host:443", "gateway\thost:443", "gateway\rhost:443", "gateway\nhost:443",
		"gateway/host:443", "gateway?host:443", "gateway#host:443", "gateway@host:443",
		"gateway%host:443", "gateway\\host:443", "[fe80::1%eth0]:443", "[invalid:host]:443", "[gateway.example]:443", "[127.0.0.1]:443", "[::ffff:0.0.0.0]:443", "bad..host:443", "-host:443", "host\x1b:443", "host:443\n",
	} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.ValidateDialAddress(address); err == nil {
				t.Fatal("invalid address accepted")
			}
		})
	}
}

func TestValidateAcceptsUnspecifiedHosts(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"0.0.0.0:443", "[::]:443", "[::ffff:0.0.0.0]:443"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.Validate(address); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestValidateRejectsMalformedAddresses(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"[bad:host]:443", "host:0"} {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			if err := hostport.Validate(address); err == nil {
				t.Fatal("invalid address accepted")
			}
		})
	}
}
