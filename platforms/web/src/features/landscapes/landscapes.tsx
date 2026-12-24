import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { keepPreviousData } from "@tanstack/react-query";
import {
  ConnectionMode,
  EnrolmentState,
  LandscapeService,
  type Landscape,
} from "kden-api/konfidence/landscape/v1alpha1/landscape_service_pb";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EmptyState } from "../../ui/EmptyState";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { pageSize, Table, usePageTokens, useShownIndex } from "../../ui/Table";
import { useProjectCrumbs } from "../session/project";
import { useCurrentProject } from "../session/session";

// Landscapes belong to the organisation, even when opened from a project sidebar.
export function LandscapesPage() {
  const { t } = useLingui();
  const { project } = useCurrentProject();
  const crumbs = useProjectCrumbs(t`Landscapes`);
  const tokens = usePageTokens();
  const list = useQuery(
    LandscapeService.method.listLandscapes,
    { organisationId: project.organisationId, pageSize, pageToken: tokens.token },
    { placeholderData: keepPreviousData },
  );
  const shownIndex = useShownIndex(
    tokens.index,
    list.data !== undefined && !list.isPlaceholderData,
  );

  let body;
  if (list.data === undefined) {
    body =
      list.error === null ? (
        <Progress label={t`Loading`} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <Alert>{t`The landscapes could not be loaded. Reload the page to try again.`}</Alert>
          <Button onPress={() => void list.refetch()}>{t`Try again`}</Button>
        </div>
      );
  } else if (list.data.landscapes.length === 0 && shownIndex === 0) {
    body = <EmptyState title={t`No landscapes yet`} />;
  } else {
    body = (
      <Table
        label={t`Landscapes`}
        columns={[
          {
            id: "name",
            header: t`Name`,
            share: 25,
            tone: "name",
            cell: (row: Landscape) => row.name,
          },
          {
            id: "labels",
            header: t`Labels`,
            share: 35,
            tone: "secondary",
            labelWhenStacked: true,
            cell: (row) =>
              Object.entries(row.labels)
                .map(([key, value]) => `${key}=${value}`)
                .join(", ") || "—",
          },
          {
            id: "connectionMode",
            header: t`Connection mode`,
            share: 20,
            labelWhenStacked: true,
            cell: (row) => {
              switch (row.connectionMode) {
                case ConnectionMode.ONLINE:
                  return t`Online`;
                case ConnectionMode.AIRGAPPED:
                  return t`Airgapped`;
                case ConnectionMode.OFFLINE:
                  return t`Offline`;
                default:
                  return "—";
              }
            },
          },
          {
            id: "enrolmentState",
            header: t`Enrolment status`,
            share: 20,
            labelWhenStacked: true,
            cell: (row) => {
              switch (row.enrolmentState) {
                case EnrolmentState.PENDING:
                  return t`Pending`;
                case EnrolmentState.ENROLLED:
                  return t`Enrolled`;
                case EnrolmentState.REMOVED:
                  return t`Removed`;
                default:
                  return "—";
              }
            },
          },
        ]}
        rows={list.data.landscapes}
        rowKey={(row) => row.id}
        pager={{
          index: shownIndex,
          total: list.data.totalSize,
          hasNext: list.data.nextPageToken !== "",
          onPrevious: tokens.previous,
          onNext: () => tokens.next(list.data?.nextPageToken ?? ""),
        }}
      />
    );
  }

  return (
    <Page title={t`Landscapes`} breadcrumbs={crumbs} section="project">
      {body}
    </Page>
  );
}
