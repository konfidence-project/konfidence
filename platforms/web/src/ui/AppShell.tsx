import { useLingui } from "@lingui/react/macro";
import { useEffect, useState, type ReactNode } from "react";
import { Button, Dialog, DialogTrigger, Modal, ModalOverlay } from "react-aria-components";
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
import { UserMenu, type UserMenuProps } from "./UserMenu";

export type { MainNavigation, NavEntry, SettingsNavigation };

export type AppShellProps = NavigationProps &
  UserMenuProps & {
    breadcrumbs: Crumb[];
    children: ReactNode;
  };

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

  const nav = <Navigation navigation={props.navigation} currentHref={props.currentHref} />;
  return (
    <div className="flex min-h-screen flex-col bg-surface-canvas text-body-regular text-text-primary">
      <BrandLine />
      <header className="flex h-[52px] shrink-0 items-center justify-between border-b border-border-subtle bg-surface-default px-4 lg:px-5">
        <div className="flex items-center gap-3">
          <DialogTrigger isOpen={isNavOpen} onOpenChange={setNavOpen}>
            <Button aria-label={t`Open navigation`} className={`${iconButton} lg:hidden`}>
              <Icon path="M3 5h14M3 10h14M3 15h14" />
            </Button>
            <ModalOverlay isDismissable className="fixed inset-0 z-20 lg:hidden">
              <Modal className="h-full w-56 border-r border-border-subtle bg-surface-default shadow-md">
                <Dialog aria-label={t`Navigation`} className="flex h-full flex-col outline-none">
                  <div className="mt-1 flex h-[52px] shrink-0 items-center gap-3 border-b border-border-subtle px-4">
                    <Button
                      slot="close"
                      aria-label={t`Close navigation`}
                      className={`${iconButton} shrink-0`}
                    >
                      <Icon path="M5 5l10 10M15 5L5 15" />
                    </Button>
                    <Logo className="h-5" />
                  </div>
                  <div className="min-h-0 flex-1 overflow-y-auto">{nav}</div>
                </Dialog>
              </Modal>
            </ModalOverlay>
          </DialogTrigger>
          <Logo className="h-5" />
        </div>
        <UserMenu
          person={props.person}
          organisations={props.organisations}
          onLogout={props.onLogout}
        />
      </header>
      <div className="flex flex-1">
        {/* Sticky and one screen high, so Settings stays in view beside a long page. */}
        <aside className="sticky top-0 hidden h-[calc(100dvh-56px)] w-56 shrink-0 overflow-y-auto border-r border-border-subtle bg-surface-default lg:block">
          {nav}
        </aside>
        <div className="flex min-w-0 flex-1 flex-col gap-3 p-4 lg:px-8 lg:py-6">
          <Breadcrumbs items={props.breadcrumbs} />
          <main>{props.children}</main>
        </div>
      </div>
    </div>
  );
}
