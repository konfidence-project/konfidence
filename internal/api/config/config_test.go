package config_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/konfidence-project/konfidence/internal/api/config"
)

const invalidDuration = "bad"

var _ = Describe("Config.Validate", func() {
	valid := func() config.Config {
		return config.Config{
			Server: config.ServerConfig{
				Addr: ":8090", MetricsAddr: ":9090", ReadTimeout: "10s", WriteTimeout: "10s", ShutdownTimeout: "15s", LogLevel: "info",
			},
			OIDC: config.OIDCConfig{
				Enabled:   true,
				IssuerURL: "http://localhost:5556/oauth", ClientID: "konfidence", ClientSecret: "secret",
				Scopes: "openid,customScope", RedirectURL: "http://localhost:8090/api/v1/auth/callback",
				AllowedReturnHosts: []string{"dashboard.example.com", "localhost"},
				UserInfoURL:        "http://localhost:5556/userinfo",
				JWKSURL:            "http://localhost:5556/jwks",
				JWKSCacheTTL:       "15m",
				PKCEEnabled:        true, StateExpiration: "15m",
			},
			Session: config.SessionConfig{
				StorageType:     "db-pg",
				Cookie:          config.SessionCookieConfig{Name: "kden-session", HTTPOnly: true, SameSite: "SameSiteStrictMode"},
				Expiration:      "12h",
				CleanupInterval: "15m",
			},
			Database: config.DatabaseConfig{
				Connection: "dbConn", MaxConns: 10, MinConns: 5, MaxConnLifetime: "30m", MaxConnIdleTime: "5m",
			},
		}
	}

	It("accepts a fully valid config and returns parsed durations", func() {
		parsed, err := valid().Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.Server.Addr).To(Equal(":8090"))
		Expect(parsed.Server.MetricsAddr).To(Equal(":9090"))
		Expect(parsed.Server.UIAssetPath).To(BeEmpty())
		Expect(parsed.OIDC.IssuerURL).To(Equal("http://localhost:5556/oauth"))
		Expect(parsed.OIDC.Enabled).To(BeTrue())
		Expect(parsed.OIDC.ClientID).To(Equal("konfidence"))
		Expect(parsed.OIDC.ClientSecret).To(Equal("secret"))
		Expect(parsed.OIDC.Scopes).To(ConsistOf([]string{"openid", "profile", "customScope"}))
		Expect(parsed.OIDC.RedirectURL).To(Equal("http://localhost:8090/api/v1/auth/callback"))
		Expect(parsed.OIDC.AllowedReturnHosts).To(Equal([]string{"dashboard.example.com", "localhost"}))
		Expect(parsed.OIDC.UserInfoURL).To(Equal("http://localhost:5556/userinfo"))
		Expect(parsed.OIDC.JWKSURL).To(Equal("http://localhost:5556/jwks"))
		Expect(parsed.OIDC.JWKSCacheTTL).To(Equal(15 * time.Minute))
		Expect(parsed.OIDC.PKCEEnabled).To(BeTrue())
		Expect(parsed.OIDC.StateExpiration.Minutes()).To(Equal(15.0))
		Expect(parsed.Session.Cookie.Name).To(Equal("kden-session"))
		Expect(parsed.Session.Cookie.HTTPOnly).To(BeTrue())
		Expect(parsed.Session.Cookie.Secure).To(BeFalse())
		Expect(parsed.Session.Cookie.SameSite).To(Equal("SameSiteStrictMode"))
		Expect(parsed.Server.ReadTimeout.Seconds()).To(Equal(10.0))
		Expect(parsed.Server.WriteTimeout.Seconds()).To(Equal(10.0))
		Expect(parsed.Server.ShutdownTimeout.Seconds()).To(Equal(15.0))
		Expect(parsed.Session.Expiration.Hours()).To(Equal(12.0))
		Expect(parsed.Session.CleanupInterval.Minutes()).To(Equal(15.0))
		Expect(parsed.Session.StorageType).To(Equal("db-pg"))
		Expect(parsed.Database.Connection).To(Equal("dbConn"))
		Expect(parsed.Database.MaxConns).To(Equal(int32(10)))
		Expect(parsed.Database.MinConns).To(Equal(int32(5)))
		Expect(parsed.Database.MaxConnLifetime.Minutes()).To(Equal(30.0))
		Expect(parsed.Database.MaxConnIdleTime.Minutes()).To(Equal(5.0))
	})

	It("rejects an empty addr", func() {
		c := valid()
		c.Server.Addr = ""
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("addr")))
	})

	It("rejects an empty metrics-addr", func() {
		c := valid()
		c.Server.MetricsAddr = ""
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("metrics-addr")))
	})

	It("passes the metrics-addr that disables the listener through unchanged", func() {
		c := valid()
		c.Server.MetricsAddr = "0"
		parsed, err := c.Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.Server.MetricsAddr).To(Equal("0"))
	})

	DescribeTable("rejects invalid durations",
		func(field string, mutate func(*config.Config)) {
			c := valid()
			mutate(&c)
			_, err := c.Validate()
			Expect(err).To(MatchError(ContainSubstring(field)))
		},
		Entry("read-timeout", "read-timeout", func(c *config.Config) { c.Server.ReadTimeout = invalidDuration }),
		Entry("write-timeout", "write-timeout", func(c *config.Config) { c.Server.WriteTimeout = invalidDuration }),
		Entry("shutdown-timeout", "shutdown-timeout", func(c *config.Config) { c.Server.ShutdownTimeout = invalidDuration }),
		Entry("oidc-state-expiration", "oidc-state-expiration", func(c *config.Config) { c.OIDC.StateExpiration = invalidDuration }),
		Entry("session-expiration", "session-expiration", func(c *config.Config) { c.Session.Expiration = invalidDuration }),
		Entry("session-cleanup-interval", "session-cleanup-interval", func(c *config.Config) { c.Session.CleanupInterval = invalidDuration }),
		Entry("db-max-conn-lifetime", "db-max-conn-lifetime", func(c *config.Config) { c.Database.MaxConnLifetime = invalidDuration }),
		Entry("db-max-conn-idle-time", "db-max-conn-idle-time", func(c *config.Config) { c.Database.MaxConnIdleTime = invalidDuration }),
		Entry("oidc-jwks-cache-ttl", "oidc-jwks-cache-ttl", func(c *config.Config) { c.OIDC.JWKSCacheTTL = invalidDuration }),
	)

	DescribeTable("rejects invalid database pool sizes",
		func(field string, mutate func(*config.Config)) {
			c := valid()
			mutate(&c)
			_, err := c.Validate()
			Expect(err).To(MatchError(ContainSubstring(field)))
		},
		Entry("zero max connections", "db-max-conns", func(c *config.Config) { c.Database.MaxConns = 0 }),
		Entry("negative minimum connections", "db-min-conns", func(c *config.Config) { c.Database.MinConns = -1 }),
		Entry("minimum exceeds maximum", "db-min-conns", func(c *config.Config) { c.Database.MinConns = 11 }),
	)

	It("requires a database connection for PostgreSQL session storage", func() {
		c := valid()
		c.Database.Connection = ""
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("db-connection")))
	})

	It("rejects an unknown session storage type", func() {
		c := valid()
		c.Session.StorageType = "redis"
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("session-storage-type")))
	})

	It("allows database settings to be omitted for in-memory session storage", func() {
		c := valid()
		c.Session.StorageType = "in-memory"
		c.Database = config.DatabaseConfig{}
		parsed, err := c.Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.Session.StorageType).To(Equal("in-memory"))
	})

	It("rejects an unknown log level", func() {
		c := valid()
		c.Server.LogLevel = "verbose"
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("log-level")))
	})

	DescribeTable("rejects invalid OIDC return host entries",
		func(returnHost string) {
			c := valid()
			c.OIDC.AllowedReturnHosts = []string{returnHost}
			_, err := c.Validate()
			Expect(err).To(MatchError(
				ContainSubstring("oidc-allowed-return-hosts"),
			))
		},
		Entry("empty entry", ""),
		Entry("whitespace-only entry", "   "),
		Entry("absolute HTTPS URL", "https://dashboard.example.com"),
		Entry("absolute HTTP URL", "http://localhost"),
		Entry("path", "dashboard.example.com/projects"),
		Entry("query", "dashboard.example.com?source=login"),
		Entry("fragment", "dashboard.example.com#login"),
		Entry("credentials", "user:password@dashboard.example.com"),
		Entry("port", "dashboard.example.com:8443"),
	)

	It("allows OIDC return hosts to be omitted", func() {
		c := valid()
		c.OIDC.AllowedReturnHosts = nil
		parsed, err := c.Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.OIDC.AllowedReturnHosts).To(BeEmpty())
	})

	It("trims whitespace from OIDC return hosts", func() {
		c := valid()
		c.OIDC.AllowedReturnHosts = []string{
			" dashboard.example.com ",
			" localhost ",
		}

		parsed, err := c.Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.OIDC.AllowedReturnHosts).To(Equal([]string{
			"dashboard.example.com",
			"localhost",
		}))
	})

	It("allows OIDC provider settings to be omitted when OIDC is disabled", func() {
		c := valid()
		c.OIDC.Enabled = false
		c.OIDC.IssuerURL = ""
		c.OIDC.ClientID = ""
		c.OIDC.ClientSecret = ""
		c.OIDC.RedirectURL = ""

		parsed, err := c.Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.OIDC.Enabled).To(BeFalse())
	})

	DescribeTable("rejects empty oidc and session config",
		func(field string, mutate func(*config.Config)) {
			c := valid()
			mutate(&c)
			_, err := c.Validate()
			Expect(err).To(MatchError(ContainSubstring(field)))
		},
		Entry("oidc-issuer-url", "oidc-issuer-url", func(c *config.Config) { c.OIDC.IssuerURL = "" }),
		Entry("oidc-client-id", "oidc-client-id", func(c *config.Config) { c.OIDC.ClientID = "" }),
		Entry("oidc-client-secret", "oidc-client-secret", func(c *config.Config) { c.OIDC.ClientSecret = "" }),
		Entry("oidc-redirect-url", "oidc-redirect-url", func(c *config.Config) { c.OIDC.RedirectURL = "" }),
		Entry("session-cookie-name", "session-cookie-name", func(c *config.Config) { c.Session.Cookie.Name = "" }),
	)

	It("returns parsed durations on success", func() {
		c := config.Config{
			Server: config.ServerConfig{Addr: ":8090", MetricsAddr: ":9090", ReadTimeout: "5s", WriteTimeout: "7s", ShutdownTimeout: "20s", LogLevel: "debug"},
			OIDC: config.OIDCConfig{
				Enabled:   true,
				IssuerURL: "https://idp.example.com", TokenURL: "https://idp.example.com/token",
				AuthorizationURL: "https://idp.example.com/auth", DeviceAuthURL: "https://idp.example.com/device",
				UserInfoURL: "https://idp.example.com/userinfo", JWKSURL: "https://idp.example.com/jwks",
				JWKSCacheTTL: "15m", ClientID: "konfidence", ClientSecret: "secret",
				RedirectURL:        "https://konfidence.example.com/auth/callback",
				AllowedReturnHosts: []string{"dashboard.example.com"},
				StateExpiration:    "5m",
			},
			Session: config.SessionConfig{
				StorageType:     "in-memory",
				Cookie:          config.SessionCookieConfig{Name: "custom-session", Secure: true, SameSite: "SameSiteNoneMode"},
				Expiration:      "1h",
				CleanupInterval: "15m",
			},
		}
		parsed, err := c.Validate()
		Expect(err).NotTo(HaveOccurred())
		Expect(parsed.Server.ReadTimeout.Seconds()).To(Equal(5.0))
		Expect(parsed.Server.WriteTimeout.Seconds()).To(Equal(7.0))
		Expect(parsed.Server.ShutdownTimeout.Seconds()).To(Equal(20.0))
		Expect(parsed.OIDC.PKCEEnabled).To(BeFalse())
		Expect(parsed.OIDC.TokenURL).To(Equal("https://idp.example.com/token"))
		Expect(parsed.OIDC.AuthorizationURL).To(Equal("https://idp.example.com/auth"))
		Expect(parsed.OIDC.DeviceAuthURL).To(Equal("https://idp.example.com/device"))
		Expect(parsed.OIDC.UserInfoURL).To(Equal("https://idp.example.com/userinfo"))
		Expect(parsed.OIDC.JWKSURL).To(Equal("https://idp.example.com/jwks"))
		Expect(parsed.OIDC.AllowedReturnHosts).To(Equal([]string{"dashboard.example.com"}))
		Expect(parsed.OIDC.StateExpiration.Minutes()).To(Equal(5.0))
		Expect(parsed.Session.Cookie.Name).To(Equal("custom-session"))
		Expect(parsed.Session.Cookie.HTTPOnly).To(BeFalse())
		Expect(parsed.Session.Cookie.Secure).To(BeTrue())
		Expect(parsed.Session.Cookie.SameSite).To(Equal("SameSiteNoneMode"))
		Expect(parsed.Session.Expiration.Hours()).To(Equal(1.0))
		Expect(parsed.Session.CleanupInterval.Minutes()).To(Equal(15.0))
	})

	DescribeTable("rejects non-positive JWKS cache TTL",
		func(value string) {
			c := valid()
			c.OIDC.JWKSCacheTTL = value
			_, err := c.Validate()

			Expect(err).To(MatchError("oidc-jwks-cache-ttl must be greater than zero"))
		},
		Entry("zero", "0s"),
		Entry("negative", "-1m"),
	)

	It("allows TLS cert/key to be omitted (HTTP mode)", func() {
		c := valid()
		_, err := c.Validate()
		Expect(err).ToNot(HaveOccurred())
	})

	It("rejects tls-key-file without tls-cert-file", func() {
		c := valid()
		c.Server.TLSKeyFile = "key.pem"
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("tls-cert-file")))
	})

	It("rejects tls-cert-file without tls-key-file", func() {
		c := valid()
		c.Server.TLSCertFile = "cert.pem"
		_, err := c.Validate()
		Expect(err).To(MatchError(ContainSubstring("tls-key-file")))
	})
})
