import { useLingui } from "@lingui/react/macro";
import { useEffect, useState, type ReactNode } from "react";
import { Button, Dialog, DialogTrigger, Link, Modal, ModalOverlay } from "react-aria-components";
import { BrandLine } from "./BrandLine";
import { Breadcrumbs, type Crumb } from "./Breadcrumbs";
import { Logo } from "./Logo";
import {
  Navigation,
  type MainNavigation,
  type NavEntry,
  type NavigationProps,
  type SettingsNavigation,
} from "./Navigation";
import { ProjectSidebar, type ProjectNavigation } from "./ProjectSidebar";
import { ProjectSwitcher, type ProjectSwitcherProps } from "./ProjectSwitcher";
import { SudoIndicator, type SudoIndicatorProps } from "./SudoIndicator";
import { UserMenu, type UserMenuProps } from "./UserMenu";

export type { MainNavigation, NavEntry, ProjectNavigation, SettingsNavigation };

// What the top bar shows beyond the logo, the disabled controls, and the avatar (web spec §5c).
export type TopBarProps = {
  // The landing project. Without it, the logo opens nothing.
  logoHref?: string;
  switcher?: ProjectSwitcherProps;
  // Only in sudo mode.
  sudo?: SudoIndicatorProps;
};

export type AppShellProps = UserMenuProps & {
  // Without navigation, the page is a full screen: no sidebar and no button for it.
  navigation?: NavigationProps["navigation"] | ProjectNavigation;
  currentHref?: string;
  breadcrumbs?: Crumb[];
  topBar?: TopBarProps;
  children: ReactNode;
};

const disabledControl =
  "flex h-8 items-center gap-2 rounded-md px-2 text-compact-regular text-text-disabled";

const iconButton =
  "flex rounded-xs text-text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus";

function Icon(props: { path: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      className="size-5 fill-none stroke-current stroke-[1.5]"
      strokeLinecap="round"
    >
      <path d={props.path} />
    </svg>
  );
}

// The frame of every page after login (web spec §5b). It shows only what its caller passes.
export function AppShell(props: AppShellProps) {
  const { t } = useLingui();
  const [isNavOpen, setNavOpen] = useState(false);

  // From 1024 px on, the sidebar replaces the modal. CSS alone would hide the modal and leave the
  // page behind it blocked.
  useEffect(() => {
    if (!isNavOpen) return;
    const wide = window.matchMedia("(min-width: 1024px)");
    const close = () => {
      if (wide.matches) setNavOpen(false);
    };
    wide.addEventListener("change", close);
    return () => wide.removeEventListener("change", close);
  }, [isNavOpen]);

  const currentHref = props.currentHref ?? "";
  const navigation = props.navigation;
  const nav =
    navigation === undefined ? null : "projectHrefs" in navigation ? (
      <ProjectSidebar navigation={navigation} currentHref={currentHref} />
    ) : (
      <Navigation navigation={navigation} currentHref={currentHref} />
    );
  const topBar = props.topBar;
  const logo = <Logo className="h-5" />;
  return (
    <div className="flex min-h-screen flex-col bg-surface-canvas text-body-regular text-text-primary">
      <BrandLine />
      <header className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b border-border-subtle bg-surface-default px-4 py-2 lg:px-5">
        {nav === null ? null : (
          <DialogTrigger isOpen={isNavOpen} onOpenChange={setNavOpen}>
            <Button aria-label={t`Open navigation`} className={`${iconButton} lg:hidden`}>
              <Icon path="M3 5h14M3 10h14M3 15h14" />
            </Button>
            <ModalOverlay isDismissable className="fixed inset-0 z-20 lg:hidden">
              <Modal className="h-full w-56 max-w-full border-r border-border-subtle bg-surface-default shadow-md">
                <Dialog aria-label={t`Navigation`} className="flex h-full flex-col outline-none">
                  <div className="mt-1 flex h-[52px] shrink-0 items-center gap-3 border-b border-border-subtle px-4">
                    <Button
                      slot="close"
                      aria-label={t`Close navigation`}
                      className={`${iconButton} shrink-0`}
                    >
                      <Icon path="M5 5l10 10M15 5L5 15" />
                    </Button>
                    {logo}
                  </div>
                  <div className="min-h-0 flex-1 overflow-y-auto">{nav}</div>
                </Dialog>
              </Modal>
            </ModalOverlay>
          </DialogTrigger>
        )}
        {topBar?.logoHref === undefined ? (
          logo
        ) : (
          <Link
            href={topBar.logoHref}
            className="flex rounded-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus"
          >
            {logo}
          </Link>
        )}
        {/* Below 640 px these controls wrap into a second row, so 320 px needs no sideways scroll. */}
        <div className="order-last flex w-full min-w-0 flex-wrap items-center gap-2 sm:order-none sm:w-auto sm:flex-1">
          {topBar?.switcher === undefined ? null : <ProjectSwitcher {...topBar.switcher} />}
          <Button isDisabled aria-label={t`Search`} className={disabledControl}>
            <Icon path="M9 15A6 6 0 1 0 9 3a6 6 0 0 0 0 12zM13.5 13.5L17 17" />
            <span className="hidden md:inline">{t`Search`}</span>
          </Button>
          <Button isDisabled aria-label={t`Approvals`} className={disabledControl}>
            <Icon path="M4 10.5l4 4 8-9" />
            <span className="hidden md:inline">{t`Approvals`}</span>
          </Button>
          {topBar?.sudo === undefined ? null : <SudoIndicator {...topBar.sudo} />}
        </div>
        <div className="ml-auto">
          <UserMenu
            person={props.person}
            organisations={props.organisations}
            onLogout={props.onLogout}
            organisationSettingsHref={props.organisationSettingsHref}
            accountHref={props.accountHref}
          />
        </div>
      </header>
      <div className="flex flex-1">
        {/* Sticky and one screen high, so Settings stays in view beside a long page. */}
        {nav === null ? null : (
          <aside className="sticky top-0 hidden h-[calc(100dvh-56px)] w-56 shrink-0 overflow-y-auto border-r border-border-subtle bg-surface-default lg:block">
            {nav}
          </aside>
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-3 p-4 lg:px-8 lg:py-6">
          <Breadcrumbs items={props.breadcrumbs ?? []} />
          <main>{props.children}</main>
        </div>
      </div>
    </div>
  );
}
