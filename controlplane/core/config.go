package core

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	"konfidence.cloud/controlplane/core/internal/broker"
)

// Bounds of core.sudo.length. The upper end is the life of a session (D-391).
const (
	minSudoLength = 5 * time.Minute
	maxSudoLength = 12 * time.Hour
	// defaultSudoLength is core.sudo.length without a value (D-451, D-793).
	defaultSudoLength = time.Hour
)

// defaultConfig holds the values of the keys that have a default (core spec §7,
// jobs spec §11).
func defaultConfig() config {
	return config{Sudo: sudoConfig{Length: defaultSudoLength}, Enrolment: enrolmentConfig{CodeLifetime: 24 * time.Hour}, Jobs: broker.DefaultConfig()}
}

// config is the core section of the configuration file, without the keys that
// the runtime owns (core spec §7).
type config struct {
	Database  databaseConfig  `yaml:"database"`
	UI        uiConfig        `yaml:"ui"`
	Setup     setupConfig     `yaml:"setup"`
	Sudo      sudoConfig      `yaml:"sudo"`
	Enrolment enrolmentConfig `yaml:"enrolment"`
	Bridge    bridgeConfig    `yaml:"bridge"`
	HTTP      httpConfig      `yaml:"http"`
	Jobs      broker.Config   `yaml:"jobs"` // jobs spec §11, D-868
}

type sudoConfig struct {
	Length time.Duration `yaml:"length"`
}

type enrolmentConfig struct {
	CodeLifetime time.Duration `yaml:"codeLifetime"`
}

type bridgeConfig struct {
	PublicAddress string `yaml:"publicAddress"`
}

type httpConfig struct {
	TrustedProxies []string `yaml:"trustedProxies"`
}

// trustedProxies parses core.http.trustedProxies. Validate has accepted every
// entry by the time the core calls it.
func (c config) trustedProxies() ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(c.HTTP.TrustedProxies))
	for i, s := range c.HTTP.TrustedProxies {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, fmt.Errorf("core.http.trustedProxies[%d]: %w", i, err)
		}
		out = append(out, p)
	}
	return out, nil
}

type setupConfig struct {
	LogLink bool `yaml:"logLink"`
}

type databaseConfig struct {
	URL      string `yaml:"url"`
	MaxConns int32  `yaml:"maxConns"`
}

type uiConfig struct {
	DevServer string `yaml:"devServer"`
}

// Validate refuses a configuration the core cannot start with. The runtime
// prefixes the section name, so each message names the full key.
func (c config) Validate() error {
	var errs []error
	if c.Database.URL == "" {
		errs = append(errs, errors.New("core.database.url: must be set"))
	}
	if c.Database.MaxConns < 0 {
		errs = append(errs, errors.New("core.database.maxConns: must not be negative"))
	}
	if c.UI.DevServer != "" {
		u, err := url.Parse(c.UI.DevServer)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("core.ui.devServer: must be an http or https URL with a host"))
		}
	}
	if c.Sudo.Length < minSudoLength || c.Sudo.Length > maxSudoLength {
		errs = append(errs, fmt.Errorf("core.sudo.length: must be between %s and %s", minSudoLength, maxSudoLength))
	}
	if c.Enrolment.CodeLifetime <= 0 {
		errs = append(errs, errors.New("core.enrolment.codeLifetime: must be greater than zero"))
	}
	host, portText, bridgeErr := net.SplitHostPort(c.Bridge.PublicAddress)
	if bridgeErr != nil || host == "" {
		errs = append(errs, errors.New("core.bridge.publicAddress: must be a host and port"))
	} else if port, err := strconv.Atoi(portText); err != nil || port < 1 || port > 65535 {
		errs = append(errs, errors.New("core.bridge.publicAddress: must be a host and port"))
	}
	if _, err := c.trustedProxies(); err != nil {
		for i, s := range c.HTTP.TrustedProxies {
			if _, perr := netip.ParsePrefix(s); perr != nil {
				errs = append(errs, fmt.Errorf("core.http.trustedProxies[%d]: %q is no CIDR such as 10.0.0.0/8", i, s))
			}
		}
	}
	// A zero or negative value stops the start, so a typo never disables a loop.
	// A slice, not a map, keeps the errors in the order of the file.
	for _, k := range []struct {
		key string
		d   time.Duration
	}{
		{"leaseTime", c.Jobs.LeaseTime},
		{"claimWait", c.Jobs.ClaimWait},
		{"claimRecheck", c.Jobs.ClaimRecheck},
		{"sweep", c.Jobs.Sweep},
		{"retention.completed", c.Jobs.Retention.Completed},
		{"retention.dead", c.Jobs.Retention.Dead},
	} {
		if k.d <= 0 {
			errs = append(errs, fmt.Errorf("core.jobs.%s: must be greater than zero", k.key))
		}
	}
	if c.Jobs.ErrorLength <= 0 {
		errs = append(errs, errors.New("core.jobs.errorLength: must be greater than zero"))
	}
	return errors.Join(errs...)
}
