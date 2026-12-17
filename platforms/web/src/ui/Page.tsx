import { createContext, useContext, type ReactNode } from "react";
import { AppShell } from "./AppShell";
import type { Crumb } from "./Breadcrumbs";
import type { MainNavigation, SettingsNavigation } from "./Navigation";
import type { UserMenuProps } from "./UserMenu";

// What the guard of the routes knows about the session. A page passes only its own content.
export type ShellContextValue = UserMenuProps & {
  navigation: MainNavigation;
  settingsNavigation: SettingsNavigation;
  currentHref: string;
};

const ShellContext = createContext<ShellContextValue | undefined>(undefined);

export const ShellProvider = ShellContext.Provider;

export function Page(props: {
  title: string;
  breadcrumbs: Crumb[];
  action?: ReactNode;
  section: "installation" | "settings";
  children: ReactNode;
}) {
  const shell = useContext(ShellContext);
  if (!shell) throw new Error("Page needs a ShellProvider above it");

  return (
    <AppShell
      navigation={props.section === "settings" ? shell.settingsNavigation : shell.navigation}
      currentHref={shell.currentHref}
      breadcrumbs={props.breadcrumbs}
      person={shell.person}
      organisations={shell.organisations}
      onLogout={shell.onLogout}
    >
      <div className="flex flex-col gap-6">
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
