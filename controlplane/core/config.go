package core

import (
	"errors"
	"net/url"
)

// config is the core section of the configuration file, without the keys that
// the runtime owns (core spec §7).
type config struct {
	Database databaseConfig `yaml:"database"`
	UI       uiConfig       `yaml:"ui"`
	Setup    setupConfig    `yaml:"setup"`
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
	return errors.Join(errs...)
}
