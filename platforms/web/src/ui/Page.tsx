import { createContext, useContext, type ReactNode } from "react";
import { AppShell } from "./AppShell";
import type { Crumb } from "./Breadcrumbs";
import type { TopBarProps } from "./AppShell";
import type { MainNavigation, SettingsNavigation } from "./Navigation";
import type { StepsNavigation } from "./Steps";
import type { ProjectNavigation } from "./ProjectSidebar";
import type { UserMenuProps } from "./UserMenu";

// What the guard of the routes knows about the session. A page passes only its own content.
export type ShellContextValue = UserMenuProps & {
  navigation: MainNavigation;
  settingsNavigation: SettingsNavigation;
  // The sidebar of a project, set below a project (web spec §5d).
  projectNavigation?: ProjectNavigation;
  topBar?: TopBarProps;
  currentHref: string;
};

const ShellContext = createContext<ShellContextValue | undefined>(undefined);

export const ShellProvider = ShellContext.Provider;

// useShell gives a feature the values of the guard, such as for a full screen (D-791).
export function useShell(): ShellContextValue {
  const shell = useContext(ShellContext);
  if (!shell) throw new Error("useShell needs a ShellProvider above it");
  return shell;
}

export function Page(props: {
  title: string;
  breadcrumbs: Crumb[];
  action?: ReactNode;
  // Stands above the title, such as "Step 2 of 5".
  eyebrow?: string;
  // Replaces the navigation of the shell, such as the steps of the wizard.
  navigation?: StepsNavigation;
  section: "installation" | "settings" | "project";
  children: ReactNode;
}) {
  const shell = useContext(ShellContext);
  if (!shell) throw new Error("Page needs a ShellProvider above it");
  if (props.section === "project" && shell.projectNavigation === undefined) {
    throw new Error("a project page needs projectNavigation in the shell");
  }

  return (
    <AppShell
      navigation={
        props.navigation ??
        (props.section === "settings"
          ? shell.settingsNavigation
          : props.section === "project"
            ? shell.projectNavigation
            : shell.navigation)
      }
      topBar={shell.topBar}
      currentHref={shell.currentHref}
      breadcrumbs={props.breadcrumbs}
      person={shell.person}
      organisations={shell.organisations}
      onLogout={shell.onLogout}
      organisationSettingsHref={shell.organisationSettingsHref}
      accountHref={shell.accountHref}
    >
      <div className="flex flex-col gap-3">
        {props.eyebrow === undefined ? null : (
          <p className="-mb-2 text-label-eyebrow text-text-secondary uppercase">{props.eyebrow}</p>
        )}
        <div className="flex flex-col gap-3 lg:min-h-9 lg:flex-row lg:items-center lg:justify-between">
          <h1 className="text-heading-h1 text-text-primary">{props.title}</h1>
          {props.action === undefined ? null : (
            <div className="max-lg:*:w-full lg:shrink-0">{props.action}</div>
          )}
        </div>
        {props.children}
      </div>
    </AppShell>
  );
}
