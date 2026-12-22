import { useTabs } from "@skeletonlabs/skeleton-svelte";

type TabsApi = ReturnType<ReturnType<typeof useTabs>>;

interface TabsOptions<Value extends string> {
  /** Unique in the document; scopes the tab and panel element IDs. */
  id: string;
  value: Value;
  /** Called on click and, with automatic activation, on arrow, Home and End keys. */
  onValueChange: (value: Value) => void;
}

/** Key under which `Tabs` and `TabPanel` read the Skeleton tabs API. */
const TABS_API: unique symbol = Symbol("tabs-api");

/**
 * Controlled selection shared by one `Tabs` bar and its `TabPanel`s. Passed to both as a prop,
 * so they can sit in separate subtrees, such as a SidePanel toolbar and its scrolling body.
 */
interface TabsState<Value extends string = string> {
  readonly value: Value;
  readonly [TABS_API]: () => TabsApi;
}

/**
 * Creates the state for one tab bar on Skeleton's `useTabs`. Call it while a component
 * initialises; the state lives as long as that component.
 */
const createTabs = <Value extends string>(options: () => TabsOptions<Value>): TabsState<Value> => {
  const api = useTabs(() => {
    const { id, value, onValueChange } = options();
    return {
      id,
      onValueChange: (details) => {
        if (details.value !== null) {
          onValueChange(details.value as Value);
        }
      },
      value,
    };
  });
  return {
    [TABS_API]: api,
    get value() {
      return options().value;
    },
  };
};

export { createTabs, TABS_API };
export type { TabsState };
