package config_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/session-gateway/internal/config"
)

func TestDefaultsApplyWithoutVariables(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load(nil)

	// assert
	require.NoError(t, err)
	assert.Equal(t, defaultConfig(), cfg)
}

func TestVariablesOverrideDefaults(t *testing.T) {
	t.Parallel()

	// arrange
	environ := []string{
		"PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS=worker.example:2022",
		"PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example:8081",
		"PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS=:9443",
		"PHEMERA_SESSION_GATEWAY__TLS__CERT_FILE=/srv/tls/gateway.pem",
		"PHEMERA_SESSION_GATEWAY__TLS__KEY_FILE=/srv/tls/gateway-key.pem",
		"PHEMERA_SESSION_GATEWAY__LOG__LEVEL=debug",
		"PHEMERA_SESSION_GATEWAY__LOG__FORMAT=text",
	}

	// act
	cfg, err := config.Load(environ)

	// assert
	require.NoError(t, err)
	assert.Equal(t, config.Config{
		SSHProxyAddress:             "worker.example:2022",
		AuthorityInternalAPIAddress: "authority.example:8081",

		ListenAddress: ":9443",
		TLS:           config.TLS{CertFile: "/srv/tls/gateway.pem", KeyFile: "/srv/tls/gateway-key.pem"},
		Log:           config.Log{Level: slog.LevelDebug, Format: logging.FormatText},
	}, cfg)
}

func TestSSHProxyAddressAcceptsUnderscores(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load([]string{"PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS=ssh_proxy:2022"})

	// assert
	require.NoError(t, err)
	assert.Equal(t, "ssh_proxy:2022", cfg.SSHProxyAddress)
}

func TestAuthorityAddressAcceptsUnderscores(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load([]string{"PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS=authority_internal:8081"})

	// assert
	require.NoError(t, err)
	assert.Equal(t, "authority_internal:8081", cfg.AuthorityInternalAPIAddress)
}

func TestSSHProxyAddressAcceptsIPv6Zones(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load([]string{"PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS=[fe80::1%eth0]:2022"})

	// assert
	require.NoError(t, err)
	assert.Equal(t, "[fe80::1%eth0]:2022", cfg.SSHProxyAddress)
}

func TestNamesAfterThePrefixIgnoreLetterCase(t *testing.T) {
	t.Parallel()

	// arrange
	environ := []string{
		"PHEMERA_SESSION_GATEWAY__log__level=debug",
		"PHEMERA_SESSION_GATEWAY__Log__Format=text",
	}

	// act
	cfg, err := config.Load(environ)

	// assert
	require.NoError(t, err)
	assert.Equal(t, config.Log{Level: slog.LevelDebug, Format: logging.FormatText}, cfg.Log)
}

func TestPathsKeepTheirLetterCase(t *testing.T) {
	t.Parallel()

	// arrange
	environ := []string{
		"PHEMERA_SESSION_GATEWAY__TLS__CERT_FILE=/srv/TLS/Gateway.pem",
		"PHEMERA_SESSION_GATEWAY__TLS__KEY_FILE=/srv/TLS/Gateway-Key.pem",
	}

	// act
	cfg, err := config.Load(environ)

	// assert
	require.NoError(t, err)
	assert.Equal(t, config.TLS{CertFile: "/srv/TLS/Gateway.pem", KeyFile: "/srv/TLS/Gateway-Key.pem"}, cfg.TLS)
}

func TestEmptyVariableKeepsTheDefault(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load([]string{"PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS="})

	// assert
	require.NoError(t, err)
	assert.Equal(t, defaultConfig(), cfg)
}

func TestVariablesThatAreNotSettingsAreIgnored(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"without prefix":                          "LOG__LEVEL=loud",
		"the authority's setting":                 "PHEMERA_AUTHORITY__LOG__LEVEL=loud",
		"kubernetes service host":                 "PHEMERA_SESSION_GATEWAY_SERVICE_HOST=10.0.0.1",
		"single underscore after SESSION_GATEWAY": "PHEMERA_SESSION_GATEWAY_LOG__LEVEL=loud",
		"prefix in lower case":                    "phemera_session_gateway__LOG__LEVEL=loud",
	}

	for name, variable := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			cfg, err := config.Load([]string{variable})

			// assert
			require.NoError(t, err)
			assert.Equal(t, defaultConfig(), cfg)
		})
	}
}

func TestInvalidVariableFailsWithItsNameAndTheReason(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		variable string
		message  string
	}{
		"unknown setting": {
			variable: "PHEMERA_SESSION_GATEWAY__LOG__LEVL=debug",
			message:  "PHEMERA_SESSION_GATEWAY__LOG__LEVL: unknown setting",
		},
		"unknown setting without a value": {
			variable: "PHEMERA_SESSION_GATEWAY__TLS__DISABLED=",
			message:  "PHEMERA_SESSION_GATEWAY__TLS__DISABLED: unknown setting",
		},
		"misspelled authority address": {
			variable: "PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDR=a:1",
			message:  "PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDR: unknown setting",
		},
		"authority address without a host": {
			variable: "PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS=:8081",
			message:  `PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS: invalid authority address ":8081", want host:port`,
		},
		"authority address with malformed IPv6": {
			variable: "PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS=[invalid:host]:8081",
			message:  `PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS: invalid authority address "[invalid:host]:8081", want host:port`,
		},
		"authority address with IPv6 zone": {
			variable: "PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS=[fe80::1%eth0]:8081",
			message:  `PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS: invalid authority address "[fe80::1%eth0]:8081", want host:port`,
		},
		"authority address with port zero": {
			variable: "PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS=authority:0",
			message:  `PHEMERA_SESSION_GATEWAY__AUTHORITY__INTERNAL_API_ADDRESS: invalid port in authority address "authority:0"`,
		},
		"worker address without a host": {
			variable: "PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS=:2022",
			message:  `PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS: invalid ssh-proxy address ":2022", want host:port`,
		},
		"worker address with malformed IPv6": {
			variable: "PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS=[invalid:host]:2022",
			message:  `PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS: invalid ssh-proxy address "[invalid:host]:2022", want host:port`,
		},
		"worker address with port zero": {
			variable: "PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS=worker:0",
			message:  `PHEMERA_SESSION_GATEWAY__SSH_PROXY_ADDRESS: invalid port in ssh-proxy address "worker:0"`,
		},
		"listen address without a port": {
			variable: "PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS=localhost",
			message:  `PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS: invalid listen address "localhost", want host:port`,
		},
		"listen address with a port name": {
			variable: "PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS=:https",
			message:  `PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS: invalid port in listen address ":https"`,
		},
		"listen address with a port that is too high": {
			variable: "PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS=:65536",
			message:  `PHEMERA_SESSION_GATEWAY__LISTEN_ADDRESS: invalid port in listen address ":65536"`,
		},
		"log level": {
			variable: "PHEMERA_SESSION_GATEWAY__LOG__LEVEL=loud",
			message:  `PHEMERA_SESSION_GATEWAY__LOG__LEVEL: unknown log level "loud", want debug, info, warn or error`,
		},
		"log format": {
			variable: "PHEMERA_SESSION_GATEWAY__LOG__FORMAT=xml",
			message:  `PHEMERA_SESSION_GATEWAY__LOG__FORMAT: unknown log format "xml", want json or text`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := config.Load([]string{test.variable})

			// assert
			require.EqualError(t, err, test.message)
		})
	}
}

func TestEveryInvalidVariableIsReported(t *testing.T) {
	t.Parallel()

	// arrange
	environ := []string{
		"PHEMERA_SESSION_GATEWAY__LOG__LEVL=debug",
		"PHEMERA_SESSION_GATEWAY__LOG__LEVEL=loud",
		"PHEMERA_SESSION_GATEWAY__LOG__FORMAT=xml",
	}

	// act
	_, err := config.Load(environ)

	// assert
	require.ErrorContains(t, err, "PHEMERA_SESSION_GATEWAY__LOG__LEVL: ")
	require.ErrorContains(t, err, "PHEMERA_SESSION_GATEWAY__LOG__LEVEL: ")
	require.ErrorContains(t, err, "PHEMERA_SESSION_GATEWAY__LOG__FORMAT: ")
}

func defaultConfig() config.Config {
	return config.Config{
		AuthorityInternalAPIAddress: "127.0.0.1:8081",
		SSHProxyAddress:             "127.0.0.1:2022",

		ListenAddress: "127.0.0.1:8443",
		TLS: config.TLS{
			CertFile: "/etc/phemera/session-gateway/tls/tls.crt",
			KeyFile:  "/etc/phemera/session-gateway/tls/tls.key",
		},
		Log: config.Log{Level: slog.LevelInfo, Format: logging.FormatJSON},
	}
}
