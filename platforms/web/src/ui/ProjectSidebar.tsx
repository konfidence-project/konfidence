import { useLingui } from "@lingui/react/macro";
import { Icon } from "./Icon";
import { Group } from "./Navigation";

// The caller owns the paths. The sidebar owns the entries of web spec §5d, in their order. It has
// no Projects entry and no Approvals (D-788, D-790).
export type ProjectNavigation = {
  projectHrefs: {
    applications: string;
    fleetOverview: string;
    landscapes: string;
    landscapeGroups: string;
    metrics: string;
    audit: string;
    settings: string;
  };
};

export function ProjectSidebar(props: { navigation: ProjectNavigation; currentHref: string }) {
  const { t } = useLingui();
  const { projectHrefs: h } = props.navigation;
  const { currentHref } = props;
  return (
    <nav aria-label={t`Project navigation`} className="flex h-full flex-col gap-0.5 px-3 pt-2 pb-4">
      <Group
        entries={[
          { label: t`Applications`, href: h.applications, icon: <Icon name="applications" /> },
        ]}
        currentHref={currentHref}
      />
      <Group
        title={t`Fleet`}
        entries={[
          { label: t`Overview`, href: h.fleetOverview, icon: <Icon name="fleet" /> },
          { label: t`Landscapes`, href: h.landscapes, icon: <Icon name="server" /> },
          {
            label: t`Landscape groups`,
            href: h.landscapeGroups,
            icon: <Icon name="clusterGroup" />,
          },
        ]}
        currentHref={currentHref}
      />
      <Group
        title={t`Insights`}
        entries={[
          { label: t`Metrics`, href: h.metrics, icon: <Icon name="chart" /> },
          { label: t`Audit`, href: h.audit, icon: <Icon name="audit" /> },
        ]}
        currentHref={currentHref}
      />
      <div className="mt-auto border-t border-border-subtle pt-2">
        <Group
          entries={[
            { label: t`Project settings`, href: h.settings, icon: <Icon name="settings" /> },
          ]}
          currentHref={currentHref}
        />
      </div>
    </nav>
  );
}
