import { useLingui } from "@lingui/react/macro";
import type { ReactNode } from "react";
import { Link } from "react-aria-components";

export type NavEntry = { label: string; href: string; icon?: ReactNode };

export type NavigationProps = {
  navigation: { deliver: NavEntry[]; observe: NavEntry[]; insight: NavEntry[]; settings: NavEntry };
  currentHref: string;
};

function Entry(props: { entry: NavEntry; currentHref: string }) {
  const current = props.entry.href === props.currentHref;
  return (
    <Link
      href={props.entry.href}
      aria-current={current ? "page" : undefined}
      className={`relative flex h-9 shrink-0 items-center gap-2.5 rounded-md px-3 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-border-focus ${
        current
          ? "bg-surface-selection text-compact-strong text-text-selection before:absolute before:left-0 before:h-5 before:w-[3px] before:rounded-xs before:bg-accent-primary"
          : "text-compact-regular text-text-secondary"
      }`}
    >
      {props.entry.icon}
      {props.entry.label}
    </Link>
  );
}

function Group(props: { title: string; entries: NavEntry[]; currentHref: string }) {
  // A group without entries stays hidden, so the caller decides what a person may see.
  if (props.entries.length === 0) return null;
  return (
    <section className="flex flex-col gap-0.5">
      <h2 className="px-3 pt-3 pb-1 text-label-eyebrow text-text-secondary uppercase">
        {props.title}
      </h2>
      {props.entries.map((entry) => (
        <Entry key={entry.href} entry={entry} currentHref={props.currentHref} />
      ))}
    </section>
  );
}

export function Navigation({ navigation, currentHref }: NavigationProps) {
  const { t } = useLingui();
  return (
    <nav aria-label={t`Main navigation`} className="flex h-full flex-col gap-0.5 px-3 pt-2 pb-4">
      <Group title={t`Deliver`} entries={navigation.deliver} currentHref={currentHref} />
      <Group title={t`Observe`} entries={navigation.observe} currentHref={currentHref} />
      <Group title={t`Insight`} entries={navigation.insight} currentHref={currentHref} />
      <div className="mt-auto border-t border-border-subtle pt-2">
        <Entry entry={navigation.settings} currentHref={currentHref} />
      </div>
    </nav>
  );
}
