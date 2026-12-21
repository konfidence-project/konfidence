package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Config is the section "scanner" (scanner spec §11).
type Config struct {
	// Concurrency is the number of scans that run at once in one process.
	Concurrency int `yaml:"concurrency"`
	// WorkDir holds one directory per scan. The scanner deletes leftovers at start.
	WorkDir string `yaml:"workDir"`
	Limits  Limits `yaml:"limits"`
}

// Limits are the limits of one git command and of one fetch.
type Limits struct {
	ListTimeout  time.Duration `yaml:"listTimeout"`
	FetchTimeout time.Duration `yaml:"fetchTimeout"`
	// RepositorySize is a count of bytes.
	RepositorySize int64 `yaml:"repositorySize"`
	// ListSize is the most bytes a ref listing may print, as a count of bytes (D-1261).
	ListSize int64 `yaml:"listSize"`
}

// defaultConfig holds the starting values of D-530.
func defaultConfig() Config {
	return Config{
		Concurrency: 10,
		WorkDir:     filepath.Join(os.TempDir(), "konfidence-scanner"),
		Limits: Limits{
			ListTimeout:    15 * time.Second,
			FetchTimeout:   60 * time.Second,
			RepositorySize: 500 * 1000 * 1000,
			ListSize:       10 * 1000 * 1000,
		},
	}
}

// Validate refuses a value that no scan can run with.
func (c *Config) Validate() error {
	var errs []error
	if c.Concurrency < 1 {
		errs = append(errs, errors.New("concurrency must be at least 1"))
	}
	if c.WorkDir == "" {
		errs = append(errs, errors.New("workDir must not be empty"))
	}
	if c.Limits.ListTimeout <= 0 {
		errs = append(errs, errors.New("limits.listTimeout must be positive"))
	}
	if c.Limits.FetchTimeout <= 0 {
		errs = append(errs, errors.New("limits.fetchTimeout must be positive"))
	}
	if c.Limits.RepositorySize <= 0 {
		errs = append(errs, errors.New("limits.repositorySize must be positive"))
	}
	if c.Limits.ListSize <= 0 {
		errs = append(errs, errors.New("limits.listSize must be positive"))
	}
	return errors.Join(errs...)
}
