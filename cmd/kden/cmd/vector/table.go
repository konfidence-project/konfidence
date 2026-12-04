package vector

import (
	"fmt"
	"sort"

	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/konfidence-project/konfidence/internal/kden/apiclient"
	"github.com/konfidence-project/konfidence/internal/kden/output/pretty"
)

const emptyValuePlaceholder = "-"

func contentTable(list *apiclient.VectorContentList) *pretty.TableData {
	builder := pretty.NewTable()
	for _, c := range list.Data {
		comps := builder.Section(c.Ref).Columns("Component", "Version")
		for _, comp := range c.Components {
			comps.Row().
				String("Component", comp.ComponentName).
				String("Version", comp.Version)
		}

		if c.Config == nil {
			continue
		}

		if c.Config.Features != nil && len(*c.Config.Features) > 0 {
			feat := builder.Section("Features").Columns("Feature", "Value")
			for _, leaf := range flattenConfigMap(*c.Config.Features) {
				feat.Row().String("Feature", leaf.key).String("Value", leaf.value)
			}
		}

		if c.Config.Authored != nil && len(*c.Config.Authored) > 0 {
			auth := builder.Section("Authored").Columns("Key", "Value")
			for _, leaf := range flattenConfigMap(*c.Config.Authored) {
				auth.Row().String("Key", leaf.key).String("Value", leaf.value)
			}
		}
	}
	return builder.TableData()
}

func diffTable(diff *apiclient.VectorDiff) *pretty.TableData {
	builder := pretty.NewTable()

	comps := builder.Section("Components").Columns("Component", "Change", "Left", "Right")
	for _, c := range diff.Components {
		comps.Row().
			String("Component", c.ComponentName).
			String("Change", coloredChangeType(c.ChangeType)).
			String("Left", dashIfMissing(c.LeftVersion)).
			String("Right", dashIfMissing(c.RightVersion))
	}

	if diff.Config != nil {
		if diff.Config.Features != nil && len(*diff.Config.Features) > 0 {
			feat := builder.Section("Features").Columns("Feature", "Change", "Left", "Right")
			for _, e := range *diff.Config.Features {
				appendConfigDiffRows(feat, "Feature", e)
			}
		}

		if diff.Config.Authored != nil && len(*diff.Config.Authored) > 0 {
			auth := builder.Section("Authored").Columns("Authored Key", "Change", "Left", "Right")
			for _, e := range *diff.Config.Authored {
				appendConfigDiffRows(auth, "Authored Key", e)
			}
		}
	}

	return builder.TableData()
}

func dashIfMissing(s *string) string {
	if s == nil {
		return emptyValuePlaceholder
	}
	return *s
}

func coloredChangeType(changeType apiclient.ChangeType) string {
	value := string(changeType)
	switch changeType {
	case apiclient.Added:
		return text.Colors{text.FgGreen}.Sprint(value)
	case apiclient.Removed:
		return text.Colors{text.FgRed}.Sprint(value)
	case apiclient.Changed:
		return text.Colors{text.FgYellow}.Sprint(value)
	default:
		return value
	}
}

type configLeaf struct {
	key   string
	value string
}

func flattenConfigMap(m map[string]any) []configLeaf {
	leaves := make([]configLeaf, 0, len(m))
	for _, k := range sortedKeys(m) {
		leaves = append(leaves, flattenValue(k, m[k])...)
	}
	return leaves
}

func valueOrDash(v any) string {
	switch val := v.(type) {
	case nil:
		return emptyValuePlaceholder
	case []any:
		if len(val) == 0 {
			return emptyValuePlaceholder
		}
	case map[string]any:
		if len(val) == 0 {
			return emptyValuePlaceholder
		}
	}
	return fmt.Sprint(v)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func expandsInDiff(v any) bool {
	switch val := v.(type) {
	case map[string]any:
		return len(val) > 0
	case []any:
		return len(val) > 0
	default:
		return false
	}
}

func flattenValue(prefix string, v any) []configLeaf {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case map[string]any:
		if len(val) > 0 {
			var leaves []configLeaf
			for _, k := range sortedKeys(val) {
				leaves = append(leaves, flattenValue(prefix+"."+k, val[k])...)
			}
			return leaves
		}
	case []any:
		if len(val) > 0 {
			var leaves []configLeaf
			for i, item := range val {
				leaves = append(leaves, flattenValue(fmt.Sprintf("%s[%d]", prefix, i), item)...)
			}
			return leaves
		}
	}
	return []configLeaf{{key: prefix, value: valueOrDash(v)}}
}

func appendConfigDiffRows(section *pretty.TableBuilder, keyColumn string, e apiclient.ConfigEntryDiff) {
	if !expandsInDiff(e.LeftValue) && !expandsInDiff(e.RightValue) {
		section.Row().
			String(keyColumn, e.Key).
			String("Change", coloredChangeType(e.ChangeType)).
			String("Left", valueOrDash(e.LeftValue)).
			String("Right", valueOrDash(e.RightValue))
		return
	}

	section.Row().
		String(keyColumn, e.Key).
		String("Change", coloredChangeType(e.ChangeType)).
		String("Left", emptyValuePlaceholder).
		String("Right", emptyValuePlaceholder)

	leftLeaves := flattenValue(e.Key, e.LeftValue)
	rightLeaves := flattenValue(e.Key, e.RightValue)
	leftByKey := leafValuesByKey(leftLeaves)
	rightByKey := leafValuesByKey(rightLeaves)

	for _, path := range orderedLeafPaths(leftLeaves, rightLeaves) {
		leftValue, ok := leftByKey[path]
		if !ok {
			leftValue = emptyValuePlaceholder
		}
		rightValue, ok := rightByKey[path]
		if !ok {
			rightValue = emptyValuePlaceholder
		}
		section.Row().
			String(keyColumn, "  "+path).
			String("Change", "").
			String("Left", leftValue).
			String("Right", rightValue)
	}
}

func leafValuesByKey(leaves []configLeaf) map[string]string {
	out := make(map[string]string, len(leaves))
	for _, leaf := range leaves {
		out[leaf.key] = leaf.value
	}
	return out
}

func orderedLeafPaths(left, right []configLeaf) []string {
	paths := make([]string, 0, len(left)+len(right))
	seen := make(map[string]bool, len(left))
	for _, leaf := range left {
		seen[leaf.key] = true
		paths = append(paths, leaf.key)
	}
	for _, leaf := range right {
		if !seen[leaf.key] {
			paths = append(paths, leaf.key)
		}
	}
	return paths
}
