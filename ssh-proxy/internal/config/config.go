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

	listenAddress    = "LISTEN_ADDRESS"
	authorityAddress = "AUTHORITY__ADDRESS"
	authorityCAFile  = "AUTHORITY__TLS__CA_FILE"
	logLevel         = "LOG__LEVEL"
	logFormat        = "LOG__FORMAT"
)

// Config holds the ssh-proxy's settings.
type Config struct {
	// ListenAddress is the host and port that the ssh-proxy accepts
	// connections on.
	ListenAddress string
	Authority     Authority
	Log           Log
}

// Authority holds how the ssh-proxy reaches the authority's internal API.
type Authority struct {
	// Address is the base URL of the internal API, like
	// "https://authority.example.com:8081".
	Address string
	// CAFile is the PEM file with the CA certificates that the internal
	// API's certificate must chain to. The ssh-proxy trusts no other CA for
	// it.
	CAFile string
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
		listenAddress:    "127.0.0.1:2022",
		authorityAddress: "",
		// ca.crt is the file name in a Kubernetes TLS Secret.
		authorityCAFile: "/etc/phemera/ssh-proxy/authority-ca/ca.crt",
		logLevel:        "info",
		logFormat:       string(logging.FormatJSON),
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
	check(authorityAddress, checkAuthorityAddress(values[authorityAddress]))

	level, err := parseLogLevel(values[logLevel])
	check(logLevel, err)

	format, err := parseLogFormat(values[logFormat])
	check(logFormat, err)

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}

	return Config{
		ListenAddress: values[listenAddress],
		Authority: Authority{
			Address: values[authorityAddress],
			CAFile:  values[authorityCAFile],
		},
		Log: Log{Level: level, Format: format},
	}, nil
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

// checkAuthorityAddress accepts only HTTPS, because the internal API has no
// plain HTTP mode, and nothing but a scheme, a host and a port, so the
// address can't carry credentials or a path that the calls would ignore.
func checkAuthorityAddress(value string) error {
	if value == "" {
		return errors.New("must be set")
	}

	address, err := url.Parse(value)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.Opaque != "" ||
		address.User != nil || (address.Path != "" && address.Path != "/") ||
		address.RawQuery != "" || address.ForceQuery || address.Fragment != "" {
		return fmt.Errorf("invalid authority address %q, want https://host:port", value)
	}

	port := address.Port()
	if port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return fmt.Errorf("invalid port in authority address %q", value)
		}
	}

	return nil
}

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

func parseLogLevel(value string) (slog.Level, error) {
	level, ok := logLevels[strings.ToLower(value)]
	if !ok {
		return 0, fmt.Errorf("unknown log level %q, want debug, info, warn or error", value)
	}

	return level, nil
}

func parseLogFormat(value string) (logging.Format, error) {
	switch format := logging.Format(strings.ToLower(value)); format {
	case logging.FormatJSON, logging.FormatText:
		return format, nil
	default:
		return "", fmt.Errorf("unknown log format %q, want json or text", value)
	}
}
