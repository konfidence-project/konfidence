import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useLingui } from "@lingui/react/macro";
import { SourceRole } from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { Link as AriaLink } from "react-aria-components";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { RingGraph } from "../../ui/RingGraph";
import { useApplicationsCrumbs } from "../session/project";
import { useProjectPermissions } from "../session/session";
import {
  useAllLandscapeGroups,
  useAllLandscapes,
  useAllRepositories,
  useScanNow,
  useScanPolling,
} from "./api";
import { ScanCauseLine, ScanPill } from "./scanState";
import { ApplicationLoader, useApplication } from "./settingsShell";
import { countLandscapes } from "./targets";

const dateFormat = new Intl.DateTimeFormat("en-GB", { dateStyle: "medium" });

const secondaryLink =
  "inline-flex items-center justify-center whitespace-nowrap rounded-md border border-border-default bg-surface-default px-4 py-[9px] text-compact-strong text-text-primary shadow-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus";

function Tabs() {
  const { t } = useLingui();
  return (
    <div
      role="tablist"
      aria-label={t`Application`}
      className="flex gap-6 border-b border-border-subtle"
    >
      <span
        role="tab"
        aria-selected="true"
        className="-mb-px border-b-2 border-accent-primary pb-2 text-compact-strong text-text-primary"
      >
        {t`Overview`}
      </span>
      <span
        role="tab"
        aria-selected="false"
        aria-disabled="true"
        className="pb-2 text-compact-regular text-text-disabled"
      >
        {t`Releases`}
      </span>
    </div>
  );
}

function SourcesCard() {
  const { t } = useLingui();
  const { application, refetch } = useApplication();
  const canEdit = useProjectPermissions().includes("application.edit");
  const repositories = useAllRepositories();
  const { scan, failed, disabled } = useScanNow(application, refetch);
  useScanPolling(application, refetch);
  return (
    <Card
      title={t`Sources`}
      action={
        canEdit ? (
          <Button
            variant={disabled ? "secondary" : "plain"}
            isDisabled={disabled}
            onPress={() => void scan()}
          >
            {t`Scan now`}
          </Button>
        ) : undefined
      }
    >
      {failed ? <Alert>{t`The scan did not start. Try again.`}</Alert> : null}
      <ul className="flex flex-col gap-3">
        {application.sources.map((source, index) => {
          const isChart = source.role === SourceRole.CHART;
          const rank = application.sources
            .slice(0, index + 1)
            .filter((other) => other.role !== SourceRole.CHART).length;
          const role = isChart ? t`Chart` : t`Values ${rank}`;
          const url =
            repositories.data?.find(({ id }) => id === source.repositoryId)?.url ??
            source.repositoryId;
          const ref =
            source.ref.case === "tagPattern"
              ? t`tag pattern ${source.ref.value}`
              : source.ref.case === "branch"
                ? source.ref.value
                : "";
          return (
            <li key={index} className="flex flex-col gap-1">
              <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-3">
                <span className="shrink-0 text-compact-regular text-text-secondary">{role}</span>
                <span className="min-w-0 truncate font-mono text-mono-meta text-text-primary">
                  {url.replace(/^https?:\/\//, "")} · {ref}
                </span>
                <span className="shrink-0 sm:ml-auto">
                  <ScanPill state={source.scanState} />
                </span>
              </div>
              <ScanCauseLine state={source.scanState} />
            </li>
          );
        })}
      </ul>
    </Card>
  );
}

function RingsCard() {
  const { t } = useLingui();
  const { application } = useApplication();
  const groups = useAllLandscapeGroups();
  const landscapes = useAllLandscapes();
  if (groups.isPending || landscapes.isPending) {
    return (
      <Card title={t`Rings`}>
        <Progress label={t`Loading`} />
      </Card>
    );
  }
  const graph = application.graph;
  const names = (graph?.rings ?? []).map((ring) => ring.name);
  const rings = (graph?.rings ?? []).map((ring) => {
    const after = new Set(
      (graph?.edges ?? []).filter((edge) => edge.toRing === ring.name).map((edge) => edge.fromRing),
    );
    return {
      name: ring.name,
      landscapes: countLandscapes(
        [
          ...ring.landscapeGroupIds.map((id) => ({ kind: "group" as const, id })),
          ...ring.landscapeIds.map((id) => ({ kind: "landscape" as const, id })),
        ],
        groups.data ?? [],
        landscapes.data ?? [],
      ),
      after: names.filter((name) => after.has(name)),
    };
  });
  return (
    <Card title={t`Rings`} subtitle={t`No rollout has reached a ring yet`} inlineSubtitle>
      <RingGraph rings={rings} plain />
    </Card>
  );
}

function Overview() {
  const { t } = useLingui();
  const { application, href } = useApplication();
  const canEdit = useProjectPermissions().includes("application.edit");
  const crumbs = useApplicationsCrumbs({ label: application.name });
  const created =
    application.createTime === undefined
      ? ""
      : dateFormat.format(timestampDate(application.createTime));
  return (
    <Page
      title={application.name}
      breadcrumbs={crumbs}
      section="project"
      action={
        canEdit ? (
          <AriaLink href={`${href}/settings/general`} className={secondaryLink}>
            {t`Settings`}
          </AriaLink>
        ) : undefined
      }
    >
      {application.description === "" && created === "" ? null : (
        <p className="text-body-regular text-text-secondary">
          {[application.description, created === "" ? "" : t`created ${created}`]
            .filter((part) => part !== "")
            .join(" · ")}
        </p>
      )}
      <Tabs />
      <RingsCard />
      <div className="grid gap-4 lg:grid-cols-2">
        <SourcesCard />
        <Card title={t`Releases`}>
          <p className="text-body-regular text-text-secondary">{t`No releases yet`}</p>
        </Card>
      </div>
    </Page>
  );
}

// The overview of an application (web spec §9m, frames A7 and AT2).
export function OverviewPage() {
  return (
    <ApplicationLoader>
      <Overview />
    </ApplicationLoader>
  );
}
