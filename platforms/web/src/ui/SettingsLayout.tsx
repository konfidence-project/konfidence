import type { ReactNode } from "react";
import { AppShell, type TopBarProps } from "./AppShell";
import type { Crumb } from "./Breadcrumbs";
import type { SettingsNavigation } from "./Navigation";
import type { UserMenuProps } from "./UserMenu";

export type SettingsLayoutProps = UserMenuProps & {
  // The back link, its place from web spec §5e, the title, and the sections.
  settings: SettingsNavigation;
  currentHref: string;
  breadcrumbs?: Crumb[];
  topBar?: TopBarProps;
  children: ReactNode;
};

// The settings of an organisation, a project, or the account: top bar, back link, title, sections.
export function SettingsLayout({ settings, ...rest }: SettingsLayoutProps) {
  return <AppShell {...rest} navigation={settings} />;
}
