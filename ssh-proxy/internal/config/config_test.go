package config_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/config"
)

const authorityInternalAPIAddress = "authority.example:8081"

func TestDefaultsApplyWithOnlyTheAuthorityAddress(t *testing.T) {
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
		"PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example:8081",
		"PHEMERA_SSH_PROXY__LOG__LEVEL=debug",
		"PHEMERA_SSH_PROXY__LOG__FORMAT=text",
	}

	// act
	cfg, err := config.Load(environ)

	// assert
	require.NoError(t, err)
	assert.Equal(t, config.Config{
		ListenAddress: ":2200",
		Authority:     config.Authority{InternalAPIAddress: "authority.example:8081"},
		Log:           config.Log{Level: slog.LevelDebug, Format: logging.FormatText},
	}, cfg)
}

func TestNamesAfterThePrefixIgnoreLetterCase(t *testing.T) {
	t.Parallel()

	// arrange
	environ := withAuthorityAddress(
		"PHEMERA_SSH_PROXY__log__level=debug",
		"PHEMERA_SSH_PROXY__Log__Format=text",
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
		"misspelled authority address": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDR=a:1",
			message:  "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDR: unknown setting",
		},
		"authority address without a port": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid address "authority.example", want host:port`,
		},
		"authority address without a host": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=:8081",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid address ":8081", want host:port`,
		},
		"authority address with a path": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example/api:8081",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid address "authority.example/api:8081", want host:port`,
		},
		"authority address with a user": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=user@authority.example:8081",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid address "user@authority.example:8081", want host:port`,
		},
		"authority address with a port name": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example:https",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid port in address "authority.example:https"`,
		},
		"authority address with port zero": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example:0",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid port in address "authority.example:0"`,
		},
		"authority address with a port that is too high": {
			variable: "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=authority.example:65536",
			message:  `PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: invalid port in address "authority.example:65536"`,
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

func TestAuthorityAddressIsRequired(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"unset": nil,
		"empty": {"PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS="},
	}

	for name, environ := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := config.Load(environ)

			// assert
			require.EqualError(t, err, "PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS: must be set")
		})
	}
}

func TestEveryInvalidVariableIsReported(t *testing.T) {
	t.Parallel()

	// arrange
	environ := withAuthorityAddress(
		"PHEMERA_SSH_PROXY__LOG__LEVEL=loud",
		"PHEMERA_SSH_PROXY__LOG__FORMAT=xml",
	)

	// act
	_, err := config.Load(environ)

	// assert
	require.ErrorContains(t, err, "PHEMERA_SSH_PROXY__LOG__LEVEL: ")
	require.ErrorContains(t, err, "PHEMERA_SSH_PROXY__LOG__FORMAT: ")
}

func withAuthorityAddress(variables ...string) []string {
	return append([]string{"PHEMERA_SSH_PROXY__AUTHORITY__INTERNAL_API_ADDRESS=" + authorityInternalAPIAddress}, variables...)
}

func defaultConfig() config.Config {
	return config.Config{
		ListenAddress: "127.0.0.1:2022",
		Authority:     config.Authority{InternalAPIAddress: authorityInternalAPIAddress},
		Log:           config.Log{Level: slog.LevelInfo, Format: logging.FormatJSON},
	}
}
