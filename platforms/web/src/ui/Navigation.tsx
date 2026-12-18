import { useLingui } from "@lingui/react/macro";
import type { ReactNode } from "react";
import { Link } from "react-aria-components";

export type NavEntry = { label: string; href: string; icon?: ReactNode };

export type MainNavigation = {
  installation?: NavEntry[];
  deliver: NavEntry[];
  observe: NavEntry[];
  insight: NavEntry[];
  settings: NavEntry;
};

// A settings page replaces the main navigation with a link back, its title, and its pages.
export type SettingsNavigation = {
  back: { label: string; href: string };
  title: string;
  groups: { title?: string; entries: NavEntry[] }[];
};

export type NavigationProps = {
  navigation: MainNavigation | SettingsNavigation;
  currentHref: string;
};

function Entry(props: { entry: NavEntry; currentHref: string }) {
  const exact = props.entry.href === props.currentHref;
  // A page below an entry, such as one organisation, keeps that entry selected.
  const current = exact || props.currentHref.startsWith(`${props.entry.href}/`);
  return (
    <Link
      href={props.entry.href}
      aria-current={exact ? "page" : current ? "true" : undefined}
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

export function Group(props: { title?: string; entries: NavEntry[]; currentHref: string }) {
  // A group without entries stays hidden, so the caller decides what a person may see.
  if (props.entries.length === 0) return null;
  return (
    <section className="flex flex-col gap-0.5">
      {props.title === undefined ? null : (
        <h2 className="px-3 pt-3 pb-1 text-label-eyebrow text-text-secondary uppercase">
          {props.title}
        </h2>
      )}
      {props.entries.map((entry) => (
        <Entry key={entry.href} entry={entry} currentHref={props.currentHref} />
      ))}
    </section>
  );
}

function SettingsNav(props: { navigation: SettingsNavigation; currentHref: string }) {
  const { t } = useLingui();
  const { back, title, groups } = props.navigation;
  return (
    <nav
      aria-label={t`Settings navigation`}
      className="flex h-full flex-col gap-0.5 px-3 pt-2 pb-4"
    >
      <Link
        href={back.href}
        className="flex h-[34px] shrink-0 items-center gap-2 px-3 text-compact-regular text-text-link focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-border-focus"
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 20 20"
          className="size-4 fill-none stroke-current stroke-[1.5]"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M16 10H4M9 5l-5 5 5 5" />
        </svg>
        {back.label}
      </Link>
      <h2 className="flex h-[35px] items-center px-3 text-heading-h3 text-text-primary">{title}</h2>
      {groups.map((group, index) => (
        <Group
          key={group.title ?? index}
          title={group.title}
          entries={group.entries}
          currentHref={props.currentHref}
        />
      ))}
    </nav>
  );
}

export function Navigation({ navigation, currentHref }: NavigationProps) {
  const { t } = useLingui();
  if ("back" in navigation) {
    return <SettingsNav navigation={navigation} currentHref={currentHref} />;
  }
  return (
    <nav aria-label={t`Main navigation`} className="flex h-full flex-col gap-0.5 px-3 pt-2 pb-4">
      <Group
        title={t`Installation`}
        entries={navigation.installation ?? []}
        currentHref={currentHref}
      />
      <Group title={t`Deliver`} entries={navigation.deliver} currentHref={currentHref} />
      <Group title={t`Observe`} entries={navigation.observe} currentHref={currentHref} />
      <Group title={t`Insight`} entries={navigation.insight} currentHref={currentHref} />
      <div className="mt-auto border-t border-border-subtle pt-2">
        <Entry entry={navigation.settings} currentHref={currentHref} />
      </div>
    </nav>
  );
}
