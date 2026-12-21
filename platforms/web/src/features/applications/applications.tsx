import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { keepPreviousData, useQueryClient } from "@tanstack/react-query";
import {
  ApplicationService,
  type Application,
  type Draft,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { useParams } from "@tanstack/react-router";
import { useState } from "react";
import { Link as AriaLink } from "react-aria-components";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { ConfirmDialog } from "../../ui/ConfirmDialog";
import { EmptyState } from "../../ui/EmptyState";
import { Link } from "../../ui/Link";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { formatResourceSegment } from "../../ui/resourceSegment";
import { pageSize, Table, usePageTokens, useShownIndex } from "../../ui/Table";
import { projectHref, useProjectCrumbs } from "../session/project";
import { useCurrentProject, useProjectPermissions } from "../session/session";
import { invalidateApplications } from "./api";
import { readDraft } from "./draftBody";

const dateFormat = new Intl.DateTimeFormat("en-GB", { dateStyle: "medium" });

// The segments of the wizard steps, in step order (web spec §6).
const stepSegments = ["application", "sources", "landscapes", "rollout-graph", "review"];

// Links that stand where a button would, with the look of a primary button.
const primaryLink =
  "inline-flex items-center justify-center whitespace-nowrap rounded-md bg-linear-to-r from-accent-primary to-accent-primary-hover px-4 py-[9px] text-compact-strong text-text-on-accent shadow-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus";

const secondaryLink =
  "inline-flex items-center justify-center whitespace-nowrap rounded-md border border-border-default bg-surface-default px-4 py-[9px] text-compact-strong text-text-primary shadow-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus";

// The Applications page (web spec §9k).
export function ApplicationsPage() {
  const { t } = useLingui();
  const queryClient = useQueryClient();
  const { project } = useCurrentProject();
  const canEdit = useProjectPermissions().includes("application.edit");
  const crumbs = useProjectCrumbs(t`Applications`);
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const applicationsHref = projectHref(slug, project.name, project.id, "applications");
  const tokens = usePageTokens();
  const list = useQuery(
    ApplicationService.method.listApplications,
    {
      organisationId: project.organisationId,
      projectId: project.id,
      pageSize,
      pageToken: tokens.token,
    },
    { placeholderData: keepPreviousData },
  );
  const discard = useMutation(ApplicationService.method.discardDraft);
  const [confirming, setConfirming] = useState(false);
  const [failed, setFailed] = useState(false);
  const shownIndex = useShownIndex(
    tokens.index,
    list.data !== undefined && !list.isPlaceholderData,
  );

  async function onDiscard() {
    setFailed(false);
    try {
      await discard.mutateAsync({ organisationId: project.organisationId, projectId: project.id });
      await invalidateApplications(queryClient);
    } catch {
      setFailed(true);
    }
    setConfirming(false);
  }

  const addLink = canEdit ? (
    <AriaLink href={`${applicationsHref}/new`} className={primaryLink}>
      {t`Add an application`}
    </AriaLink>
  ) : undefined;

  const applications = list.data?.applications ?? [];
  // The draft shows on the first page only, and only to a person who may continue it.
  const draft = canEdit && shownIndex === 0 ? list.data?.draft : undefined;
  const empty = applications.length === 0 && draft === undefined && shownIndex === 0;

  let body;
  if (list.data === undefined) {
    body =
      list.error === null ? (
        <Progress label={t`Loading`} />
      ) : (
        <div className="flex flex-col items-start gap-3">
          <Alert>{t`Something went wrong. Try again.`}</Alert>
          <Button onPress={() => void list.refetch()}>{t`Try again`}</Button>
        </div>
      );
  } else if (empty) {
    body = <EmptyState title={t`No applications`} action={addLink} />;
  } else {
    body = (
      <Table
        label={t`Applications`}
        columns={[
          {
            id: "name",
            header: t`Name`,
            share: 24,
            cell: (row: Application) => (
              <Link
                variant="name"
                href={`${applicationsHref}/${formatResourceSegment(row.name, row.id)}`}
              >
                {row.name}
              </Link>
            ),
          },
          {
            id: "description",
            header: t`Description`,
            share: 40,
            tone: "secondary",
            cell: (row) => row.description,
          },
          {
            id: "created",
            header: t`Created`,
            share: 16,
            tone: "secondary",
            labelWhenStacked: true,
            cell: (row) =>
              row.createTime === undefined ? "—" : dateFormat.format(timestampDate(row.createTime)),
          },
        ]}
        rows={applications}
        rowKey={(row) => row.id}
        leadingRow={
          draft === undefined ? undefined : (
            <DraftRow
              draft={draft}
              applicationsHref={applicationsHref}
              onDiscard={() => setConfirming(true)}
            />
          )
        }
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
    <Page
      title={t`Applications`}
      breadcrumbs={crumbs}
      section="project"
      action={empty ? undefined : addLink}
    >
      {failed ? <Alert>{t`Something went wrong. Try again.`}</Alert> : null}
      {body}
      {confirming ? (
        <ConfirmDialog
          title={t`Discard draft?`}
          actionLabel={t`Discard draft`}
          onConfirm={() => void onDiscard()}
          onCancel={() => setConfirming(false)}
          isPending={discard.isPending}
        >
          <p className="text-body-regular text-text-secondary">
            {t`The input of the draft is lost.`}
          </p>
        </ConfirmDialog>
      ) : null}
    </Page>
  );
}

function DraftRow(props: { draft: Draft; applicationsHref: string; onDiscard: () => void }) {
  const { t } = useLingui();
  const body = readDraft(props.draft.body);
  const name = body?.application.name || t`Unnamed application`;
  const step = Math.min(Math.max(props.draft.step, 1), stepSegments.length);
  return (
    <div className="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between lg:gap-4">
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="text-body-strong text-text-primary">{name}</span>
        <span className="text-body-regular text-text-secondary">
          {t`Draft · step ${step} of 5 · only you see it`}
        </span>
      </div>
      <div className="flex items-center gap-2">
        <Button variant="plain" onPress={props.onDiscard}>
          {t`Discard`}
        </Button>
        {body === undefined ? null : (
          <AriaLink
            href={`${props.applicationsHref}/new/${stepSegments[step - 1]}`}
            className={secondaryLink}
          >
            {t`Continue`}
          </AriaLink>
        )}
      </div>
    </div>
  );
}
