package core

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"time"
)

// Bounds of core.sudo.length. The upper end is the life of a session (D-391).
const (
	minSudoLength = 5 * time.Minute
	maxSudoLength = 12 * time.Hour
	// defaultSudoLength is core.sudo.length without a value (D-451, D-793).
	defaultSudoLength = time.Hour
)

// defaultConfig holds the values of the keys that have a default (core spec §7).
func defaultConfig() config {
	return config{Sudo: sudoConfig{Length: defaultSudoLength}}
}

// config is the core section of the configuration file, without the keys that
// the runtime owns (core spec §7).
type config struct {
	Database databaseConfig `yaml:"database"`
	UI       uiConfig       `yaml:"ui"`
	Setup    setupConfig    `yaml:"setup"`
	Sudo     sudoConfig     `yaml:"sudo"`
	HTTP     httpConfig     `yaml:"http"`
}

type sudoConfig struct {
	Length time.Duration `yaml:"length"`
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
	if _, err := c.trustedProxies(); err != nil {
		for i, s := range c.HTTP.TrustedProxies {
			if _, perr := netip.ParsePrefix(s); perr != nil {
				errs = append(errs, fmt.Errorf("core.http.trustedProxies[%d]: %q is no CIDR such as 10.0.0.0/8", i, s))
			}
		}
	}
	return errors.Join(errs...)
}
