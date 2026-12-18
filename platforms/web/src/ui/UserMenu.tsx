import { useLingui } from "@lingui/react/macro";
import { useState } from "react";
import {
  Button,
  Header,
  Menu,
  MenuItem,
  MenuSection,
  MenuTrigger,
  Popover,
  Separator,
  type Selection,
} from "react-aria-components";
import { chooseTheme, currentTheme, type ThemeChoice } from "./theme";

export type UserMenuProps = {
  person: { name: string };
  organisations: { name: string; href: string; isCurrent: boolean }[];
  onLogout: () => void;
  // Set only for an Administrator of the current organisation (web spec §5c).
  organisationSettingsHref?: string;
  // /account/overview, with the organisation the person comes from (web spec §5e).
  accountHref?: string;
};

function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const first = words[0]?.[0] ?? "";
  const last = words.length > 1 ? (words[words.length - 1]?.[0] ?? "") : "";
  return (first + last).toUpperCase();
}

const itemClass =
  "flex cursor-default items-center justify-between rounded-md px-3 py-2 outline-none focus:bg-surface-subtle";
const plain = `${itemClass} text-compact-regular text-text-primary`;
const chosen = `${itemClass} bg-surface-selection text-compact-strong text-text-selection`;
const headerClass = "px-3 py-2 text-label-eyebrow text-text-secondary uppercase";
const lineClass = "h-px bg-border-subtle";

function Check() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      className="size-4 shrink-0 fill-none stroke-current stroke-[1.5]"
    >
      <path d="M3.5 8.5l3 3 6-7" />
    </svg>
  );
}

export function UserMenu({
  person,
  organisations,
  onLogout,
  organisationSettingsHref,
  accountHref,
}: UserMenuProps) {
  const { t } = useLingui();
  const [theme, setTheme] = useState<ThemeChoice>(currentTheme);

  const themes: { id: ThemeChoice; label: string }[] = [
    { id: "system", label: t`System` },
    { id: "light", label: t`Light` },
    { id: "dark", label: t`Dark` },
  ];

  function pick(keys: Selection) {
    if (keys === "all") return;
    const [choice] = keys;
    // A radio group never deselects; the pressed entry stays selected.
    if (choice === "system" || choice === "light" || choice === "dark") {
      chooseTheme(choice);
      setTheme(choice);
    }
  }

  return (
    <MenuTrigger>
      <Button
        aria-label={t`User menu`}
        className="flex size-8 items-center justify-center rounded-pill bg-accent-secondary text-meta-strong text-text-inverse focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus"
      >
        {initials(person.name)}
      </Button>
      <Popover className="w-72 rounded-lg border border-border-default bg-surface-default p-2 shadow-md">
        <Menu className="outline-none">
          <MenuSection>
            <Header className="px-3 py-2 text-body-strong wrap-anywhere text-text-primary">
              {person.name}
            </Header>
          </MenuSection>
          {organisations.length > 0 && (
            <>
              <Separator className={lineClass} />
              <MenuSection>
                <Header className={headerClass}>{t`Organisation`}</Header>
                {organisations.map((org) => (
                  <MenuItem
                    key={org.href}
                    id={org.href}
                    href={org.href}
                    textValue={org.name}
                    className={org.isCurrent ? chosen : plain}
                  >
                    <span className="min-w-0 wrap-anywhere">{org.name}</span>
                    {org.isCurrent && (
                      <>
                        {/* React Aria drops aria-current on a menu item. */}
                        <span className="sr-only">{t`Current organisation`}</span>
                        <Check />
                      </>
                    )}
                  </MenuItem>
                ))}
              </MenuSection>
            </>
          )}
          {(organisationSettingsHref !== undefined || accountHref !== undefined) && (
            <>
              <Separator className={lineClass} />
              <MenuSection>
                {organisationSettingsHref !== undefined && (
                  <MenuItem
                    id="organisation-settings"
                    href={organisationSettingsHref}
                    className={plain}
                  >
                    {t`Organisation settings`}
                  </MenuItem>
                )}
                {accountHref !== undefined && (
                  <MenuItem id="account-settings" href={accountHref} className={plain}>
                    {t`Account settings`}
                  </MenuItem>
                )}
              </MenuSection>
            </>
          )}
          <Separator className={lineClass} />
          <MenuSection selectionMode="single" selectedKeys={[theme]} onSelectionChange={pick}>
            <Header className={headerClass}>{t`Theme`}</Header>
            {themes.map(({ id, label }) => (
              <MenuItem
                key={id}
                id={id}
                textValue={label}
                className={theme === id ? chosen : plain}
              >
                {label}
                {theme === id && <Check />}
              </MenuItem>
            ))}
          </MenuSection>
          <Separator className={lineClass} />
          <MenuItem id="logout" onAction={onLogout} className={plain}>
            {t`Log out`}
          </MenuItem>
        </Menu>
      </Popover>
    </MenuTrigger>
  );
}
