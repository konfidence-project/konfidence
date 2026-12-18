import type { ReactNode } from "react";
import { AppShell, type TopBarProps } from "./AppShell";
import type { UserMenuProps } from "./UserMenu";

export type FullScreenProps = UserMenuProps & {
  topBar?: TopBarProps;
  children: ReactNode;
};

// `/<slug>` without a project (D-791): the top bar and centred content. It has no sidebar and no
// breadcrumbs.
export function FullScreen({ children, ...rest }: FullScreenProps) {
  return (
    <AppShell {...rest}>
      <div className="mx-auto flex w-full max-w-xl flex-col items-center gap-4 py-8 text-center lg:py-16">
        {children}
      </div>
    </AppShell>
  );
}
