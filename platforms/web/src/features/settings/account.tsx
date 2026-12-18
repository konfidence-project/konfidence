import { useLingui } from "@lingui/react/macro";
import { useSearch } from "@tanstack/react-router";
import { EmptyCanvas } from "../../ui/EmptyCanvas";
import { Page, ShellProvider, useShell } from "../../ui/Page";
import { Icon } from "../../ui/Icon";

// The account settings show only Overview, as an inactive page without a request (web spec §5e, §9i).
export function AccountOverviewPage() {
  const { t } = useLingui();
  const shell = useShell();
  const search: { from?: unknown } = useSearch({ strict: false });
  const from = typeof search.from === "string" && search.from !== "" ? search.from : undefined;
  const organisation =
    from === undefined
      ? undefined
      : shell.organisations.find((candidate) => candidate.href === `/${from}`);
  const back =
    from === undefined
      ? { label: t`Back`, href: "/" }
      : { label: t`Back to ${organisation?.name ?? from}`, href: `/${from}` };

  return (
    <ShellProvider
      value={{
        ...shell,
        settingsNavigation: {
          back,
          title: t`Account settings`,
          groups: [
            {
              entries: [
                { label: t`Overview`, href: "/account/overview", icon: <Icon name="overview" /> },
              ],
            },
          ],
        },
      }}
    >
      <Page
        title={t`Overview`}
        breadcrumbs={[{ label: t`Account settings` }, { label: t`Overview` }]}
        section="settings"
      >
        <EmptyCanvas />
      </Page>
    </ShellProvider>
  );
}
