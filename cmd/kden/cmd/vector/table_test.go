package vector

import (
	"fmt"

	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/konfidence-project/konfidence/internal/kden/apiclient"
	"github.com/konfidence-project/konfidence/internal/kden/output/pretty"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const testVectorContentRef = "registry.example.com//test/vector:1.0.0"

var _ = Describe("vector content table mappings", func() {
	It("maps one content ref to a components section", func() {
		content := apiclient.VectorContent{
			Ref: testVectorContentRef,
			Components: []apiclient.VectorComponent{
				{ComponentName: "comp-a", Version: "1.0.0"},
				{ComponentName: "comp-b", Version: "2.0.0"},
			},
		}

		result := contentTable(&apiclient.VectorContentList{Data: []apiclient.VectorContent{content}})

		Expect(result.Sections).To(HaveLen(1))
		Expect(result.Sections[0].Heading).To(Equal(content.Ref))
		Expect(result.Sections[0].Rows).To(Equal([]pretty.Row{
			{content.Components[0].ComponentName, content.Components[0].Version},
			{content.Components[1].ComponentName, content.Components[1].Version},
		}))
	})

	It("renders a ref with no components as an empty section", func() {
		content := apiclient.VectorContent{Ref: testVectorContentRef}

		result := contentTable(&apiclient.VectorContentList{Data: []apiclient.VectorContent{content}})

		Expect(result.Sections).To(HaveLen(1))
		Expect(result.Sections[0].Heading).To(Equal(content.Ref))
		Expect(result.Sections[0].Rows).To(BeEmpty())
	})

	It("maps each ref to its own section", func() {
		first := apiclient.VectorContent{
			Ref:        "registry.example.com//test/vector-a:1.0.0",
			Components: []apiclient.VectorComponent{{ComponentName: "a", Version: "1.0.0"}},
		}
		second := apiclient.VectorContent{
			Ref:        "registry.example.com//test/vector-b:2.0.0",
			Components: []apiclient.VectorComponent{{ComponentName: "b", Version: "2.0.0"}},
		}

		result := contentTable(&apiclient.VectorContentList{Data: []apiclient.VectorContent{first, second}})

		Expect(result.Sections).To(HaveLen(2))
		Expect(result.Sections[0].Heading).To(Equal(first.Ref))
		Expect(result.Sections[1].Heading).To(Equal(second.Ref))
	})

	It("adds Features and Authored sections when config is present", func() {
		features := map[string]any{"dark-mode": true}
		authored := map[string]any{"replicaCount": float64(3)}
		content := apiclient.VectorContent{
			Ref:        testVectorContentRef,
			Components: []apiclient.VectorComponent{{ComponentName: "comp-a", Version: "1.0.0"}},
			Config: &apiclient.VectorConfig{
				Features: &features,
				Authored: &authored,
			},
		}

		result := contentTable(&apiclient.VectorContentList{Data: []apiclient.VectorContent{content}})

		Expect(result.Sections).To(HaveLen(3))
		Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
			{"dark-mode", fmt.Sprint(features["dark-mode"])},
		}))
		Expect(result.Sections[2].Rows).To(Equal([]pretty.Row{
			{"replicaCount", fmt.Sprint(authored["replicaCount"])},
		}))
	})

	It("omits empty config sections", func() {
		features := map[string]any{}
		content := apiclient.VectorContent{
			Ref:    testVectorContentRef,
			Config: &apiclient.VectorConfig{Features: &features},
		}

		result := contentTable(&apiclient.VectorContentList{Data: []apiclient.VectorContent{content}})

		Expect(result.Sections).To(HaveLen(1))
	})

	It("flattens nested maps and arrays into separate rows", func() {
		features := map[string]any{
			"regions": []any{"eu", "us"},
			"rollout": map[string]any{
				"percentage": float64(25),
				"fallback":   map[string]any{"enabled": true},
			},
			"routes": []any{
				map[string]any{"name": "a", "weight": float64(70)},
			},
		}
		content := apiclient.VectorContent{
			Ref:    testVectorContentRef,
			Config: &apiclient.VectorConfig{Features: &features},
		}

		result := contentTable(&apiclient.VectorContentList{Data: []apiclient.VectorContent{content}})

		Expect(result.Sections).To(HaveLen(2))
		Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
			{"regions[0]", "eu"},
			{"regions[1]", "us"},
			{"rollout.fallback.enabled", "true"},
			{"rollout.percentage", "25"},
			{"routes[0].name", "a"},
			{"routes[0].weight", "70"},
		}))
	})
})

var _ = Describe("vector diff table mappings", func() {
	leftVersion := "1.0.0"
	rightVersion := "2.0.0"

	It("maps component diffs with left and right versions", func() {
		component := apiclient.VectorComponentDiff{
			ComponentName: "comp-a",
			ChangeType:    apiclient.Changed,
			LeftVersion:   &leftVersion,
			RightVersion:  &rightVersion,
		}

		result := diffTable(&apiclient.VectorDiff{Components: []apiclient.VectorComponentDiff{component}})

		Expect(result.Sections).To(HaveLen(1))
		Expect(result.Sections[0].Rows).To(Equal([]pretty.Row{
			{component.ComponentName, coloredChangeType(component.ChangeType), *component.LeftVersion, *component.RightVersion},
		}))
	})

	It("renders a dash for the absent side of a removed component", func() {
		component := apiclient.VectorComponentDiff{
			ComponentName: "comp-b",
			ChangeType:    apiclient.Removed,
			LeftVersion:   &leftVersion,
		}

		result := diffTable(&apiclient.VectorDiff{Components: []apiclient.VectorComponentDiff{component}})

		Expect(result.Sections[0].Rows).To(Equal([]pretty.Row{
			{component.ComponentName, coloredChangeType(component.ChangeType), *component.LeftVersion, emptyValuePlaceholder},
		}))
	})

	It("renders a dash for the absent side of an added component", func() {
		component := apiclient.VectorComponentDiff{
			ComponentName: "comp-c",
			ChangeType:    apiclient.Added,
			RightVersion:  &rightVersion,
		}

		result := diffTable(&apiclient.VectorDiff{Components: []apiclient.VectorComponentDiff{component}})

		Expect(result.Sections[0].Rows).To(Equal([]pretty.Row{
			{component.ComponentName, coloredChangeType(component.ChangeType), emptyValuePlaceholder, *component.RightVersion},
		}))
	})

	It("adds both Features and Authored sections for config diffs", func() {
		feature := apiclient.ConfigEntryDiff{Key: "dark-mode", ChangeType: apiclient.Changed, LeftValue: false, RightValue: true}
		authored := apiclient.ConfigEntryDiff{Key: "replica-count", ChangeType: apiclient.Changed, LeftValue: float64(3), RightValue: float64(5)}

		result := diffTable(&apiclient.VectorDiff{
			Components: []apiclient.VectorComponentDiff{},
			Config: &apiclient.VectorConfigDiff{
				Features: &[]apiclient.ConfigEntryDiff{feature},
				Authored: &[]apiclient.ConfigEntryDiff{authored},
			},
		})

		Expect(result.Sections).To(HaveLen(3))
		Expect(result.Sections[1].Heading).To(Equal("Features"))
		Expect(result.Sections[2].Heading).To(Equal("Authored"))
		Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
			{feature.Key, coloredChangeType(feature.ChangeType), fmt.Sprint(feature.LeftValue), fmt.Sprint(feature.RightValue)},
		}))
		Expect(result.Sections[2].Rows).To(Equal([]pretty.Row{
			{authored.Key, coloredChangeType(authored.ChangeType), fmt.Sprint(authored.LeftValue), fmt.Sprint(authored.RightValue)},
		}))
	})

	DescribeTable("renders a non-expanding config diff value as a single row",
		func(entry apiclient.ConfigEntryDiff, expectedKey, expectedLeft, expectedRight string) {
			result := diffTable(&apiclient.VectorDiff{
				Config: &apiclient.VectorConfigDiff{Features: &[]apiclient.ConfigEntryDiff{entry}},
			})

			Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
				{expectedKey, coloredChangeType(entry.ChangeType), expectedLeft, expectedRight},
			}))
		},
		Entry("changed scalar shows both sides",
			apiclient.ConfigEntryDiff{Key: "dark-mode", ChangeType: apiclient.Changed, LeftValue: false, RightValue: true},
			"dark-mode", "false", "true"),
		Entry("added value shows a dash on the absent left side",
			apiclient.ConfigEntryDiff{Key: "new-flag", ChangeType: apiclient.Added, RightValue: true},
			"new-flag", emptyValuePlaceholder, "true"),
		Entry("empty array does not expand",
			apiclient.ConfigEntryDiff{Key: "tags", ChangeType: apiclient.Changed, LeftValue: []any{}, RightValue: []any{}},
			"tags", emptyValuePlaceholder, emptyValuePlaceholder),
		Entry("empty map does not expand",
			apiclient.ConfigEntryDiff{Key: "labels", ChangeType: apiclient.Changed, LeftValue: map[string]any{}, RightValue: map[string]any{}},
			"labels", emptyValuePlaceholder, emptyValuePlaceholder),
	)

	It("expands a changed array into indexed child rows", func() {
		entry := apiclient.ConfigEntryDiff{
			Key:        "tags",
			ChangeType: apiclient.Changed,
			LeftValue:  []any{"demo", "old"},
			RightValue: []any{"demo"},
		}

		result := diffTable(&apiclient.VectorDiff{
			Config: &apiclient.VectorConfigDiff{Features: &[]apiclient.ConfigEntryDiff{entry}},
		})

		Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
			{"tags", coloredChangeType(apiclient.Changed), emptyValuePlaceholder, emptyValuePlaceholder},
			{"  tags[0]", "", "demo", "demo"},
			{"  tags[1]", "", "old", emptyValuePlaceholder},
		}))
	})

	It("expands a changed map into parent and child rows", func() {
		entry := apiclient.ConfigEntryDiff{
			Key:        "rollout",
			ChangeType: apiclient.Changed,
			LeftValue:  map[string]any{"percentage": float64(25), "zones": []any{"eu-1"}},
			RightValue: map[string]any{"percentage": float64(50), "zones": []any{"eu-1", "eu-2"}},
		}

		result := diffTable(&apiclient.VectorDiff{
			Config: &apiclient.VectorConfigDiff{Features: &[]apiclient.ConfigEntryDiff{entry}},
		})

		Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
			{"rollout", coloredChangeType(apiclient.Changed), emptyValuePlaceholder, emptyValuePlaceholder},
			{"  rollout.percentage", "", "25", "50"},
			{"  rollout.zones[0]", "", "eu-1", "eu-1"},
			{"  rollout.zones[1]", "", emptyValuePlaceholder, "eu-2"},
		}))
	})

	It("expands a removed map without duplicating the parent row", func() {
		entry := apiclient.ConfigEntryDiff{
			Key:        "trafficSplit",
			ChangeType: apiclient.Removed,
			LeftValue:  map[string]any{"canary": float64(20), "stable": float64(80)},
		}

		result := diffTable(&apiclient.VectorDiff{
			Config: &apiclient.VectorConfigDiff{Features: &[]apiclient.ConfigEntryDiff{entry}},
		})

		Expect(result.Sections[1].Rows).To(Equal([]pretty.Row{
			{"trafficSplit", coloredChangeType(apiclient.Removed), emptyValuePlaceholder, emptyValuePlaceholder},
			{"  trafficSplit.canary", "", "20", emptyValuePlaceholder},
			{"  trafficSplit.stable", "", "80", emptyValuePlaceholder},
		}))
	})

	It("omits config sections when config is nil", func() {
		component := apiclient.VectorComponentDiff{
			ComponentName: "comp-a",
			ChangeType:    apiclient.Unchanged,
			LeftVersion:   &leftVersion,
			RightVersion:  &leftVersion,
		}

		result := diffTable(&apiclient.VectorDiff{Components: []apiclient.VectorComponentDiff{component}})

		Expect(result.Sections).To(HaveLen(1))
	})
})

var _ = Describe("coloredChangeType", func() {
	BeforeEach(func() {
		text.EnableColors()
		DeferCleanup(text.DisableColors)
	})

	DescribeTable("colors each change type",
		func(changeType apiclient.ChangeType, expected string) {
			Expect(coloredChangeType(changeType)).To(Equal(expected))
		},
		Entry("added is green", apiclient.Added, text.Colors{text.FgGreen}.Sprint("added")),
		Entry("removed is red", apiclient.Removed, text.Colors{text.FgRed}.Sprint("removed")),
		Entry("changed is yellow", apiclient.Changed, text.Colors{text.FgYellow}.Sprint("changed")),
		Entry("unchanged is uncolored", apiclient.Unchanged, "unchanged"),
	)
})

var _ = DescribeTable("rendering a leaf config value",
	func(input any, expected string) {
		Expect(valueOrDash(input)).To(Equal(expected))
	},
	Entry("string scalar", "blue-green", "blue-green"),
	Entry("number scalar", float64(3), "3"),
	Entry("bool scalar", true, "true"),
	Entry("empty array", []any{}, emptyValuePlaceholder),
	Entry("empty map", map[string]any{}, emptyValuePlaceholder),
	Entry("nil", nil, emptyValuePlaceholder),
)
