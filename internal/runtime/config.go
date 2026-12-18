package runtime

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

const coreName = "core"

// processConfig holds the top-level keys and the runtime-owned keys of the core.
type processConfig struct {
	// PublicURL is nil while publicURL is empty.
	PublicURL  *url.URL
	Identity   identityConfig
	Operations operationsConfig
	Telemetry  telemetryConfig
	// Core is set when the process runs the core.
	Core *coreConfig
	// CoreAddress is core.address, set when the process runs components but not the core.
	CoreAddress string
}

type identityConfig struct {
	Disabled bool   `yaml:"-"`
	Cert     string `yaml:"cert"`
	Key      string `yaml:"key"`
	CA       string `yaml:"ca"`
}

type operationsConfig struct {
	Address string `yaml:"address"`
}

type telemetryConfig struct {
	OTLP struct {
		Endpoint string `yaml:"endpoint"`
	} `yaml:"otlp"`
}

// coreConfig holds the keys of the core section that the runtime owns.
type coreConfig struct {
	Address   string `yaml:"address"`
	Listen    coreListen
	Upstreams map[string]upstreamConfig `yaml:"upstreams,omitempty"`
}

type coreListen struct {
	Public   listenConfig   `yaml:"public"`
	Bridge   listenConfig   `yaml:"bridge"`
	Internal internalListen `yaml:"internal"`
}

type listenConfig struct {
	Address string    `yaml:"address"`
	TLS     tlsConfig `yaml:"tls"`
}

// internalListen has no tls key: its TLS follows identity (§10).
type internalListen struct {
	Address string `yaml:"address"`
}

type tlsConfig struct {
	Disabled bool   `yaml:"-"`
	Cert     string `yaml:"cert"`
	Key      string `yaml:"key"`
}

type upstreamConfig struct {
	Address string `yaml:"address"`
}

// disabledKeyword is the scalar that stands in for a mapping of certificate files.
const disabledKeyword = "disabled"

func isDisabled(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Value == disabledKeyword
}

func (c *identityConfig) UnmarshalYAML(n *yaml.Node) error {
	if isDisabled(n) {
		*c = identityConfig{Disabled: true}
		return nil
	}
	type plain identityConfig
	return n.Load((*plain)(c), yaml.WithKnownFields())
}

func (c identityConfig) MarshalYAML() (any, error) {
	if c.Disabled {
		return disabledKeyword, nil
	}
	type plain identityConfig
	return plain(c), nil
}

func (c *tlsConfig) UnmarshalYAML(n *yaml.Node) error {
	if isDisabled(n) {
		*c = tlsConfig{Disabled: true}
		return nil
	}
	type plain tlsConfig
	return n.Load((*plain)(c), yaml.WithKnownFields())
}

func (c tlsConfig) MarshalYAML() (any, error) {
	if c.Disabled {
		return disabledKeyword, nil
	}
	type plain tlsConfig
	return plain(c), nil
}

func defaultProcessConfig() processConfig {
	return processConfig{Operations: operationsConfig{Address: ":9090"}}
}

func defaultCoreConfig() coreConfig {
	return coreConfig{Listen: coreListen{
		Public:   listenConfig{Address: ":8443"},
		Bridge:   listenConfig{Address: ":8444"},
		Internal: internalListen{Address: "127.0.0.1:8445"},
	}}
}

// coreOwnedKeys are the keys of the core section that the runtime decodes itself.
var coreOwnedKeys = []string{"address", "listen", "upstreams"}

// loadedConfig is what K-5 gets from loadConfig.
type loadedConfig struct {
	process processConfig
	// sections holds the decoded and validated section of each named component.
	sections map[string]any
}

// loadConfig parses the file, expands variables in the top-level keys and in
// the sections of names only, and decodes and validates them (§11, §11.1).
// registry gives the keys that are allowed beside the top-level ones.
func loadConfig(configPath string, names []string, registry []Component) (*loadedConfig, error) {
	root, err := parseFile(configPath)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]Component, len(registry))
	for _, c := range registry {
		byName[c.name] = c
	}
	for _, name := range names {
		if _, ok := byName[name]; !ok {
			return nil, fmt.Errorf("component %q is not in the registry", name)
		}
	}

	var errs []error
	fields := make(map[string]*yaml.Node)
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i].Value, root.Content[i+1]
		switch _, known := byName[key]; {
		case key == "publicURL", key == "identity", key == "operations", key == "telemetry", known:
			fields[key] = value
		default:
			errs = append(errs, fmt.Errorf("%s: unknown key", key))
		}
	}

	runsCore := slices.Contains(names, coreName)
	dials := !runsCore && len(names) > 0

	used := []string{"publicURL", "identity", "operations", "telemetry"}
	used = append(used, names...)
	for _, key := range used {
		if n, ok := fields[key]; ok {
			expandNode(n, key, &errs)
		}
	}
	var coreAddress *yaml.Node
	if dials {
		if core := fields[coreName]; core != nil && core.Kind == yaml.MappingNode {
			coreAddress = mappingValue(core, "address")
			if coreAddress != nil {
				expandNode(coreAddress, "core.address", &errs)
			}
		}
	}
	if len(errs) > 0 {
		// A decode on a half-expanded tree would only add noise.
		return nil, errors.Join(errs...)
	}

	out := &loadedConfig{process: defaultProcessConfig(), sections: make(map[string]any)}
	p := &out.process
	if n := fields["publicURL"]; n != nil {
		u, err := decodePublicURL(n)
		errs = appendErr(errs, err)
		p.PublicURL = u
	}
	if n := fields["identity"]; n != nil {
		errs = appendErr(errs, decodeNode(n, "identity", &p.Identity))
	}
	if !p.Identity.Disabled && (p.Identity.Cert == "" || p.Identity.Key == "" || p.Identity.CA == "") {
		errs = append(errs, errors.New("identity: set cert, key, and ca, or write \"identity: disabled\""))
	}
	if n := fields["operations"]; n != nil {
		errs = appendErr(errs, decodeNode(n, "operations", &p.Operations))
	}
	if p.Operations.Address == "" {
		errs = append(errs, errors.New("operations.address: must not be empty"))
	}
	if n := fields["telemetry"]; n != nil {
		errs = appendErr(errs, decodeNode(n, "telemetry", &p.Telemetry))
	}
	if coreAddress != nil {
		p.CoreAddress = coreAddress.Value
	}

	for _, name := range names {
		c := byName[name]
		section := fields[name]
		if name == coreName {
			section, err = splitCore(section, &out.process)
			if err != nil {
				errs = append(errs, err)
			}
		} else if section != nil {
			for _, key := range []string{"address", "listen"} {
				if mappingValue(section, key) == nil {
					continue
				}
				if c.requestPath && key == "listen" {
					errs = append(errs, fmt.Errorf("%s.listen: a request-path component runs in the process of the core until split mode exists", name))
					continue
				}
				errs = append(errs, fmt.Errorf("%s.%s: only the core and request-path components own this key", name, key))
			}
		}
		value, err := c.decode(section, name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out.sections[name] = value
	}
	if p.Core != nil {
		errs = append(errs, validateCore(p.Core, p.Identity.Disabled)...)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

// splitCore decodes the keys that the runtime owns into p.Core and returns the
// section without them.
func splitCore(section *yaml.Node, p *processConfig) (*yaml.Node, error) {
	core := defaultCoreConfig()
	p.Core = &core
	if section == nil {
		return nil, nil
	}
	if section.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: must be a mapping", coreName)
	}
	owned := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	rest := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: section.Style}
	for i := 0; i+1 < len(section.Content); i += 2 {
		dst := rest
		if slices.Contains(coreOwnedKeys, section.Content[i].Value) {
			dst = owned
		}
		dst.Content = append(dst.Content, section.Content[i], section.Content[i+1])
	}
	return rest, decodeNode(owned, coreName, &core)
}

// validateCore applies the rules of §10 and §8 to the keys the runtime owns.
func validateCore(c *coreConfig, identityDisabled bool) []error {
	var errs []error
	for _, l := range []struct {
		path string
		l    listenConfig
	}{{"core.listen.public", c.Listen.Public}, {"core.listen.bridge", c.Listen.Bridge}} {
		if l.l.Address == "" {
			errs = append(errs, fmt.Errorf("%s.address: must not be empty", l.path))
		}
		if !l.l.TLS.Disabled && (l.l.TLS.Cert == "" || l.l.TLS.Key == "") {
			errs = append(errs, fmt.Errorf("%s.tls: set cert and key, or write \"tls: disabled\"", l.path))
		}
	}
	if c.Listen.Internal.Address == "" {
		errs = append(errs, errors.New("core.listen.internal.address: must not be empty"))
	} else if identityDisabled && !isLoopbackAddress(c.Listen.Internal.Address) {
		// Without identity there is no client authentication, so the port must not face the network (D-671).
		errs = append(errs, fmt.Errorf("core.listen.internal.address: %q is not a loopback address, which identity: disabled requires", c.Listen.Internal.Address))
	}
	// P1 has no request-path component outside the process of the core (§8).
	names := make([]string, 0, len(c.Upstreams))
	for name := range c.Upstreams {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		errs = append(errs, fmt.Errorf("core.upstreams.%s: no request-path component %q exists outside this process", name, name))
	}
	return errs
}

func parseFile(configPath string) (*yaml.Node, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Load(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", configPath, err)
	}
	root := &doc
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	switch root.Kind {
	case yaml.MappingNode:
		return root, nil
	case 0, yaml.DocumentNode:
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	default:
		return nil, fmt.Errorf("parse %s: the top level must be a mapping", configPath)
	}
}

func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func appendErr(errs []error, err error) []error {
	if err != nil {
		return append(errs, err)
	}
	return errs
}

// decodeNode decodes n into out, which holds the defaults, and rejects an
// unknown key with its full path.
func decodeNode(n *yaml.Node, path string, out any) error {
	if err := checkKnown(n, reflect.TypeOf(out), path); err != nil {
		return err
	}
	if err := n.Load(out, yaml.WithKnownFields()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// decodeSection decodes a section into a copy of defaults, then calls Validate.
func decodeSection[C any](n *yaml.Node, path string, defaults C) (C, error) {
	cfg := defaults
	if n != nil {
		if err := decodeNode(n, path, &cfg); err != nil {
			return defaults, err
		}
	}
	if v, ok := any(&cfg).(interface{ Validate() error }); ok {
		if err := v.Validate(); err != nil {
			return defaults, fmt.Errorf("%s: %w", path, err)
		}
	}
	return cfg, nil
}

var unmarshalerType = reflect.TypeFor[yaml.Unmarshaler]()

// checkKnown walks n along t and names the first key that t does not have.
// The decoder reports a line, and an operator wants the key path.
func checkKnown(n *yaml.Node, t reflect.Type, path string) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	// The two types that also take "disabled" still hold known keys as a mapping.
	ownKeys := t == reflect.TypeFor[tlsConfig]() || t == reflect.TypeFor[identityConfig]()
	if !ownKeys && reflect.PointerTo(t).Implements(unmarshalerType) {
		return nil
	}
	switch {
	case t.Kind() == reflect.Struct && n.Kind == yaml.MappingNode:
		fields := yamlFields(t)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			sub := path + "." + key
			ft, ok := fields[key]
			if !ok {
				return fmt.Errorf("%s: unknown key", sub)
			}
			if err := checkKnown(n.Content[i+1], ft, sub); err != nil {
				return err
			}
		}
	case t.Kind() == reflect.Map && n.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if err := checkKnown(n.Content[i+1], t.Elem(), path+"."+n.Content[i].Value); err != nil {
				return err
			}
		}
	case (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && n.Kind == yaml.SequenceNode:
		for i, child := range n.Content {
			if err := checkKnown(child, t.Elem(), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// yamlFields maps the yaml key of each field of t to its type.
func yamlFields(t reflect.Type) map[string]reflect.Type {
	out := make(map[string]reflect.Type)
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		switch {
		case name == "-" && opts == "":
			continue
		case slices.Contains(strings.Split(opts, ","), "inline"):
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				for k, v := range yamlFields(ft) {
					out[k] = v
				}
				continue
			}
		case name == "":
			name = strings.ToLower(f.Name)
		}
		out[name] = f.Type
	}
	return out
}

// ValidateConfig expands, decodes, and validates every section of the registry.
func ValidateConfig(configPath string, registry []Component) error {
	names := make([]string, len(registry))
	for i, c := range registry {
		names[i] = c.name
	}
	_, err := loadConfig(configPath, names, registry)
	return err
}

// WriteDefaults writes every section of the registry with its defaults, as YAML.
func WriteDefaults(w io.Writer, registry []Component) error {
	var b strings.Builder
	process := defaultProcessConfig()
	for _, top := range []struct {
		key   string
		value any
	}{{"identity", identityConfig{}}, {"operations", process.Operations}, {"telemetry", process.Telemetry}} {
		out, err := yaml.Dump(map[string]any{top.key: top.value})
		if err != nil {
			return fmt.Errorf("write defaults of %s: %w", top.key, err)
		}
		b.Write(out)
	}
	for _, c := range registry {
		b.WriteString("\n" + c.name + ":\n")
		var parts [][]byte
		if c.name == coreName {
			core := defaultCoreConfig()
			// Dump the owned keys one by one so they stay in a readable order.
			for _, kv := range []struct {
				key   string
				value any
			}{{"address", core.Address}, {"listen", core.Listen}} {
				out, err := yaml.Dump(map[string]any{kv.key: kv.value})
				if err != nil {
					return fmt.Errorf("write defaults of core.%s: %w", kv.key, err)
				}
				parts = append(parts, out)
			}
		}
		own, err := c.defaults()
		if err != nil {
			return fmt.Errorf("write defaults of %s: %w", c.name, err)
		}
		if strings.TrimSpace(string(own)) != "{}" {
			parts = append(parts, own)
		}
		for _, part := range parts {
			for line := range strings.SplitSeq(strings.TrimRight(string(part), "\n"), "\n") {
				b.WriteString("  " + line + "\n")
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// LoadSection expands, decodes, and validates one section, for a command that starts no process.
func LoadSection[C any](configPath, name string, defaults C) (C, error) {
	root, err := parseFile(configPath)
	if err != nil {
		return defaults, err
	}
	section := mappingValue(root, name)
	var errs []error
	if section != nil {
		expandNode(section, name, &errs)
	}
	if len(errs) > 0 {
		return defaults, errors.Join(errs...)
	}
	if name == coreName {
		// The runtime decodes these keys itself; a command that reads only the
		// section of the component must not trip over them.
		section, err = splitCore(section, &processConfig{})
		if err != nil {
			return defaults, err
		}
	}
	return decodeSection(section, name, defaults)
}

// decodePublicURL checks the expanded top-level key publicURL.
func decodePublicURL(n *yaml.Node) (*url.URL, error) {
	if n.Kind != yaml.ScalarNode {
		return nil, errors.New("publicURL: must be a string")
	}
	return parsePublicURL(n.Value)
}

// LoadPublicURL expands and checks publicURL, for a command that starts no process.
// It returns nil while the key is empty.
func LoadPublicURL(configPath string) (*url.URL, error) {
	root, err := parseFile(configPath)
	if err != nil {
		return nil, err
	}
	n := mappingValue(root, "publicURL")
	if n == nil {
		return nil, nil
	}
	var errs []error
	expandNode(n, "publicURL", &errs)
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return decodePublicURL(n)
}

// isLoopbackAddress reports whether a host:port names 127.0.0.0/8 or ::1.
// A name is refused, also localhost, because the resolver and the host file
// decide its address (D-743). An empty host listens on every interface and is
// refused.
func isLoopbackAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
