package runtime

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// expandString replaces ${NAME} and ${NAME:-default}. "$${" yields a literal
// "${". A variable with a default falls back to it when it is unset or empty.
func expandString(s string) (string, error) {
	var out strings.Builder
	var errs []error
	for i := 0; i < len(s); {
		rest := s[i:]
		switch {
		case strings.HasPrefix(rest, "$${"):
			out.WriteString("${")
			i += 3
		case strings.HasPrefix(rest, "${"):
			end := strings.IndexByte(rest, '}')
			if end < 0 {
				errs = append(errs, errors.New("unterminated ${"))
				out.WriteString(rest)
				i = len(s)
				continue
			}
			body := rest[2:end]
			name, def, hasDefault := strings.Cut(body, ":-")
			i += end + 1
			if !variableName.MatchString(name) {
				errs = append(errs, fmt.Errorf("%s is no variable name", strconv.Quote(name)))
				continue
			}
			value, set := os.LookupEnv(name)
			switch {
			case hasDefault && value == "":
				out.WriteString(def)
			case set:
				out.WriteString(value)
			default:
				errs = append(errs, fmt.Errorf("environment variable %s is not set", name))
			}
		default:
			out.WriteByte(s[i])
			i++
		}
	}
	return out.String(), errors.Join(errs...)
}

// expandNode expands every scalar below n in place, and appends one error per
// problem with the full key path.
func expandNode(n *yaml.Node, path string, errs *[]error) {
	switch n.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for i, child := range n.Content {
			expandNode(child, fmt.Sprintf("%s[%d]", path, i), errs)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			expandNode(n.Content[i+1], path+"."+n.Content[i].Value, errs)
		}
	case yaml.ScalarNode:
		if !strings.Contains(n.Value, "${") {
			return
		}
		expanded, err := expandString(n.Value)
		if err != nil {
			*errs = append(*errs, fmt.Errorf("%s: %w", path, err))
			return
		}
		n.Value = expanded
		if n.Style == 0 {
			// A plain scalar resolves its type again, so "${N:-4}" decodes as an int.
			n.Tag = ""
		}
	}
}
