// Package config loads the ssh-proxy's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/phemera-dev/phemera/internal/logging"
)

const (
	envPrefix = "PHEMERA_SSH_PROXY__"

	listenAddress               = "LISTEN_ADDRESS"
	authorityInternalAPIAddress = "AUTHORITY__INTERNAL_API_ADDRESS"
	logLevel                    = "LOG__LEVEL"
	logFormat                   = "LOG__FORMAT"
)

// Config holds the ssh-proxy's settings.
type Config struct {
	// ListenAddress is the host and port that the ssh-proxy accepts
	// connections on.
	ListenAddress string
	Authority     Authority
	Log           Log
}

// Authority holds the settings for the ssh-proxy's calls to the authority.
type Authority struct {
	// InternalAPIAddress is the host and port of the authority's internal
	// API. Every session requires this address.
	InternalAPIAddress string
}

// Validate checks the required internal API address.
func (a Authority) Validate() error {
	if a.InternalAPIAddress == "" {
		return errors.New("an authority address is required")
	}

	return checkAddress(a.InternalAPIAddress)
}

// Log holds the logging settings.
type Log struct {
	Level  slog.Level
	Format logging.Format
}

// Load reads the settings from environ, in the form os.Environ returns. An
// empty variable counts as unset, so the setting keeps its default. The
// error names every variable that is invalid or isn't a setting.
func Load(environ []string) (Config, error) {
	values := map[string]string{
		listenAddress:               "127.0.0.1:2022",
		authorityInternalAPIAddress: "",
		logLevel:                    "info",
		logFormat:                   string(logging.FormatJSON),
	}

	var errs []error

	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")

		setting, found := strings.CutPrefix(name, envPrefix)
		if !found {
			continue
		}

		setting = strings.ToUpper(setting)

		_, known := values[setting]
		if !known {
			errs = append(errs, fmt.Errorf("%s: unknown setting", name))

			continue
		}

		if value != "" {
			values[setting] = value
		}
	}

	check := func(setting string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s%s: %w", envPrefix, setting, err))
		}
	}

	check(listenAddress, checkListenAddress(values[listenAddress]))

	authority := Authority{InternalAPIAddress: values[authorityInternalAPIAddress]}
	check(authorityInternalAPIAddress, authority.Validate())

	level, err := logging.ParseLevel(values[logLevel])
	check(logLevel, err)

	format, err := logging.ParseFormat(values[logFormat])
	check(logFormat, err)

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}

	return Config{
		ListenAddress: values[listenAddress],
		Authority:     authority,
		Log:           Log{Level: level, Format: format},
	}, nil
}

func checkAddress(value string) error {
	host, port, err := net.SplitHostPort(value)
	if err != nil || host == "" {
		return fmt.Errorf("invalid address %q, want host:port", value)
	}

	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return fmt.Errorf("invalid port in address %q", value)
	}

	// net.SplitHostPort takes a user, a path, a query and a fragment as parts of the host.
	parsed, err := url.Parse("//" + value)
	if err != nil || parsed.Host != value {
		return fmt.Errorf("invalid address %q, want host:port", value)
	}

	return nil
}

func checkListenAddress(value string) error {
	_, port, err := net.SplitHostPort(value)
	if err != nil {
		return fmt.Errorf("invalid listen address %q, want host:port", value)
	}

	_, err = strconv.ParseUint(port, 10, 16)
	if err != nil {
		return fmt.Errorf("invalid port in listen address %q", value)
	}

	return nil
}
