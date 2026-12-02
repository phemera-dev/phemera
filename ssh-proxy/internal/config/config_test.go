package config_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/config"
)

func TestDefaultsApplyWithoutVariables(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load(withAuthorityAddress())

	// assert
	require.NoError(t, err)
	assert.Equal(t, defaultConfig(), cfg)
}

func TestVariablesOverrideDefaults(t *testing.T) {
	t.Parallel()

	// arrange
	environ := []string{
		"PHEMERA_SSH_PROXY__LISTEN_ADDRESS=:2200",
		"PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://authority.example.com:9091",
		"PHEMERA_SSH_PROXY__AUTHORITY__TLS__CA_FILE=/srv/tls/ca.pem",
		"PHEMERA_SSH_PROXY__LOG__LEVEL=debug",
		"PHEMERA_SSH_PROXY__LOG__FORMAT=text",
	}

	// act
	cfg, err := config.Load(environ)

	// assert
	require.NoError(t, err)
	assert.Equal(t, config.Config{
		ListenAddress: ":2200",
		Authority: config.Authority{
			Address: "https://authority.example.com:9091",
			CAFile:  "/srv/tls/ca.pem",
		},
		Log: config.Log{Level: slog.LevelDebug, Format: logging.FormatText},
	}, cfg)
}

func TestNamesAfterThePrefixAndValuesIgnoreLetterCase(t *testing.T) {
	t.Parallel()

	// arrange
	environ := withAuthorityAddress(
		"PHEMERA_SSH_PROXY__log__level=DEBUG",
		"PHEMERA_SSH_PROXY__Log__Format=Text",
	)

	// act
	cfg, err := config.Load(environ)

	// assert
	require.NoError(t, err)
	assert.Equal(t, config.Log{Level: slog.LevelDebug, Format: logging.FormatText}, cfg.Log)
}

func TestEmptyVariableKeepsTheDefault(t *testing.T) {
	t.Parallel()

	// act
	cfg, err := config.Load(withAuthorityAddress("PHEMERA_SSH_PROXY__LISTEN_ADDRESS="))

	// assert
	require.NoError(t, err)
	assert.Equal(t, defaultConfig(), cfg)
}

func TestVariablesThatAreNotSettingsAreIgnored(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"without prefix":                    "LOG__LEVEL=loud",
		"the authority's setting":           "PHEMERA_AUTHORITY__LOG__LEVEL=loud",
		"kubernetes service host":           "PHEMERA_SSH_PROXY_SERVICE_HOST=10.0.0.1",
		"single underscore after SSH_PROXY": "PHEMERA_SSH_PROXY_LOG__LEVEL=loud",
		"prefix in lower case":              "phemera_ssh_proxy__LOG__LEVEL=loud",
	}

	for name, variable := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			cfg, err := config.Load(withAuthorityAddress(variable))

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
			variable: "PHEMERA_SSH_PROXY__LOG__LEVL=debug",
			message:  "PHEMERA_SSH_PROXY__LOG__LEVL: unknown setting",
		},
		"listen address without a port": {
			variable: "PHEMERA_SSH_PROXY__LISTEN_ADDRESS=localhost",
			message:  `PHEMERA_SSH_PROXY__LISTEN_ADDRESS: invalid listen address "localhost", want host:port`,
		},
		"listen address with a port name": {
			variable: "PHEMERA_SSH_PROXY__LISTEN_ADDRESS=:ssh",
			message:  `PHEMERA_SSH_PROXY__LISTEN_ADDRESS: invalid port in listen address ":ssh"`,
		},
		"listen address with a port that is too high": {
			variable: "PHEMERA_SSH_PROXY__LISTEN_ADDRESS=:65536",
			message:  `PHEMERA_SSH_PROXY__LISTEN_ADDRESS: invalid port in listen address ":65536"`,
		},
		"authority address over plain HTTP": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=http://authority.example.com:9091",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid authority address "http://authority.example.com:9091", want https://host:port`,
		},
		"authority address without a scheme": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=authority.example.com:9091",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid authority address "authority.example.com:9091", want https://host:port`,
		},
		"authority address without a host": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://:9091",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid authority address "https://:9091", want https://host:port`,
		},
		"authority address with a user": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://user@authority.example.com",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid authority address "https://user@authority.example.com", want https://host:port`,
		},
		"authority address with a path": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://authority.example.com/api",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid authority address "https://authority.example.com/api", want https://host:port`,
		},
		"authority address with a query": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://authority.example.com?a=b",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid authority address "https://authority.example.com?a=b", want https://host:port`,
		},
		"authority address with a port that is too high": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://authority.example.com:65536",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid port in authority address "https://authority.example.com:65536"`,
		},
		"authority address with port 0": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=https://authority.example.com:0",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: invalid port in authority address "https://authority.example.com:0"`,
		},
		"log level": {
			variable: "PHEMERA_SSH_PROXY__LOG__LEVEL=loud",
			message:  `PHEMERA_SSH_PROXY__LOG__LEVEL: unknown log level "loud", want debug, info, warn or error`,
		},
		"log format": {
			variable: "PHEMERA_SSH_PROXY__LOG__FORMAT=xml",
			message:  `PHEMERA_SSH_PROXY__LOG__FORMAT: unknown log format "xml", want json or text`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := config.Load(withAuthorityAddress(test.variable))

			// assert
			require.EqualError(t, err, test.message)
		})
	}
}

func TestEveryInvalidVariableIsReported(t *testing.T) {
	t.Parallel()

	// arrange
	environ := []string{
		"PHEMERA_SSH_PROXY__LOG__LEVEL=loud",
		"PHEMERA_SSH_PROXY__LOG__FORMAT=xml",
	}

	// act
	_, err := config.Load(environ)

	// assert
	require.ErrorContains(t, err, "PHEMERA_SSH_PROXY__LOG__LEVEL: ")
	require.ErrorContains(t, err, "PHEMERA_SSH_PROXY__LOG__FORMAT: ")
	require.ErrorContains(t, err, "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: must be set")
}

func TestMissingAuthorityAddressFailsWithItsName(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"unset": nil,
		"empty": {"PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS="},
	}

	for name, environ := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := config.Load(environ)

			// assert
			require.EqualError(t, err, "PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS: must be set")
		})
	}
}

func TestAuthorityAddressMayEndWithASlashAndOmitThePort(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"trailing slash": "https://authority.example.com:9091/",
		"no port":        "https://authority.example.com",
		"IPv6 host":      "https://[::1]:9091",
	}

	for name, address := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			cfg, err := config.Load([]string{"PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=" + address})

			// assert
			require.NoError(t, err)
			assert.Equal(t, address, cfg.Authority.Address)
		})
	}
}

const testAuthorityAddress = "https://authority.example.com:8081"

// withAuthorityAddress returns environ with the one setting that has no
// default.
func withAuthorityAddress(environ ...string) []string {
	return append([]string{"PHEMERA_SSH_PROXY__AUTHORITY__ADDRESS=" + testAuthorityAddress}, environ...)
}

func defaultConfig() config.Config {
	return config.Config{
		ListenAddress: "127.0.0.1:2022",
		Authority: config.Authority{
			Address: testAuthorityAddress,
			CAFile:  "/etc/phemera/ssh-proxy/authority-ca/ca.crt",
		},
		Log: config.Log{Level: slog.LevelInfo, Format: logging.FormatJSON},
	}
}
