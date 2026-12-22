# Tabs and TabPanel

Import both and `createTabs` from `@konfidence/design-system/components`. They
build on Skeleton's `useTabs` (Zag tabs machine). `createTabs` returns the
selection state; pass it to `Tabs`, which renders the ARIA tab list, and to one
`TabPanel` per tab. Because the state travels as a prop rather than through a
shared root element, the tab bar can sit in a fixed area such as a SidePanel
toolbar while the panels scroll elsewhere.

```svelte
<script lang="ts">
  import { TabPanel, Tabs, createTabs } from "@konfidence/design-system/components";
  import type { TabItem } from "@konfidence/design-system/components";

  type StageTab = "overview" | "vector" | "artifacts";
  const items: TabItem<StageTab>[] = [
    { label: "Overview", value: "overview" },
    { label: "Vector", value: "vector" },
    { label: "Artifacts", value: "artifacts" },
  ];
  let tab = $state<StageTab>("overview");
  const tabs = createTabs(() => ({
    id: "stage-tabs",
    value: tab,
    onValueChange: (next) => (tab = next),
  }));
</script>

<Tabs {tabs} ariaLabel="Stage details" {items} />
{#each items as item (item.value)}
  <TabPanel {tabs} value={item.value}>…</TabPanel>
{/each}
```

## Behavior

- Call `createTabs` while a component initialises; the state lives as long as
  that component. `id` must be unique in the document.
- The selection is controlled: `Tabs` reports clicks and keyboard moves through
  `onValueChange` and shows whatever `value` the options return.
- Only the selected tab is in the Tab sequence. Left and Right arrows move to the
  previous and next tab and wrap; Home and End move to the first and last tab.
  Moving focus selects the tab (automatic activation).
- Every `TabPanel` renders its `tabpanel` element; unselected ones are hidden.
  A panel mounts its content only while its tab is selected, so load data
  lazily inside the content when needed.
- The bar never wraps. When the tabs do not fit, it scrolls horizontally without
  a visible scrollbar, and focusing a tab scrolls it into view.
- The bar draws its own bottom divider and has no horizontal padding; align it
  with the surrounding content through `class`.
