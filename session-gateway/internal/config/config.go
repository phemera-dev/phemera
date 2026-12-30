// Package config loads the session-gateway's settings from environment
// variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"

	"github.com/phemera-dev/phemera/internal/hostport"
	"github.com/phemera-dev/phemera/internal/logging"
)

const (
	envPrefix = "PHEMERA_SESSION_GATEWAY__"

	sshProxyAddress             = "SSH_PROXY_ADDRESS"
	authorityInternalAPIAddress = "AUTHORITY__INTERNAL_API_ADDRESS"

	listenAddress = "LISTEN_ADDRESS"
	tlsCertFile   = "TLS__CERT_FILE"
	tlsKeyFile    = "TLS__KEY_FILE"
	logLevel      = "LOG__LEVEL"
	logFormat     = "LOG__FORMAT"
)

// Config holds the session-gateway's settings.
type Config struct {
	SSHProxyAddress             string
	AuthorityInternalAPIAddress string

	// ListenAddress is the host and port that the session-gateway serves
	// HTTPS on.
	ListenAddress string
	TLS           TLS
	Log           Log
}

// TLS holds where the session-gateway finds its certificate.
type TLS struct {
	CertFile string
	KeyFile  string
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
	// tls.crt and tls.key are the file names in a Kubernetes TLS Secret.
	values := map[string]string{
		authorityInternalAPIAddress: "127.0.0.1:8081",
		sshProxyAddress:             "127.0.0.1:2022",

		listenAddress: "127.0.0.1:8443",
		tlsCertFile:   "/etc/phemera/session-gateway/tls/tls.crt",
		tlsKeyFile:    "/etc/phemera/session-gateway/tls/tls.key",
		logLevel:      "info",
		logFormat:     string(logging.FormatJSON),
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

	check(sshProxyAddress, checkProxyAddress(values[sshProxyAddress]))
	check(authorityInternalAPIAddress, checkAuthorityAddress(values[authorityInternalAPIAddress]))
	check(listenAddress, checkListenAddress(values[listenAddress]))

	level, err := logging.ParseLevel(values[logLevel])
	check(logLevel, err)

	format, err := logging.ParseFormat(values[logFormat])
	check(logFormat, err)

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}

	return Config{
		SSHProxyAddress:             values[sshProxyAddress],
		AuthorityInternalAPIAddress: values[authorityInternalAPIAddress],

		ListenAddress: values[listenAddress],
		TLS:           TLS{CertFile: values[tlsCertFile], KeyFile: values[tlsKeyFile]},
		Log:           Log{Level: level, Format: format},
	}, nil
}

func checkAuthorityAddress(value string) error {
	err := hostport.Validate(value)
	switch {
	case errors.Is(err, hostport.ErrHost), err == nil && strings.Contains(value, "%"):
		// The authority address is used in an HTTP URL, not a raw TCP dial.
		return fmt.Errorf("invalid authority address %q, want host:port", value)
	case errors.Is(err, hostport.ErrPort):
		return fmt.Errorf("invalid port in authority address %q", value)
	default:
		return err
	}
}

func checkProxyAddress(value string) error {
	err := hostport.Validate(value)
	switch {
	case errors.Is(err, hostport.ErrHost):
		return fmt.Errorf("invalid ssh-proxy address %q, want host:port", value)
	case errors.Is(err, hostport.ErrPort):
		return fmt.Errorf("invalid port in ssh-proxy address %q", value)
	default:
		return err
	}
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
