interface TabItem<Value extends string = string> {
  /** Unique within the tab list; also part of the tab and panel element IDs. */
  value: Value;
  label: string;
}

export type { TabItem };
