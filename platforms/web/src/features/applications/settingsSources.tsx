import { useTransport } from "@connectrpc/connect-query";
import { createClient } from "@connectrpc/connect";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import {
  ApplicationService,
  SourceKind,
  SourceRole,
  type Application,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import {
  ScanStatus,
  type ScanState,
  type Repository,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { RepositoryService } from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { useEffect, useMemo, useRef, useState } from "react";
import { Alert } from "../../ui/Alert";
import { isNotFound, isStaleEtag } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { Progress } from "../../ui/Progress";
import { StaleBanner } from "../../ui/StaleBanner";
import { useCurrentProject, useProjectPermissions } from "../session/session";
import {
  invalidateApplications,
  invalidateCredentials,
  invalidateRepositories,
  useAllCredentials,
  useAllRepositories,
  useScanNow,
  useScanPolling,
} from "./api";
import { emptyDraft, type DraftSource } from "./draftBody";
import { checkSources } from "./rules";
import { saveRepositories, shareCredential } from "./saveRepositories";
import { SettingsShell, useApplication } from "./settingsShell";
import { ScanCauseLine, ScanPill } from "./scanState";
import { SourceFields, sourceErrors, ValuesSourcesCard } from "./sourceFields";

function storedSources(application: Application, repositories: Repository[]): DraftSource[] {
  return application.sources.map((source) => {
    const repository = repositories.find(({ id }) => id === source.repositoryId);
    return {
      role: source.role === SourceRole.CHART ? "CHART" : "VALUES",
      url: repository?.url ?? "",
      repositoryId: source.repositoryId,
      credentialId: repository?.credentialId ?? "",
      ref:
        source.ref.case === "tagPattern"
          ? { kind: "TAG_PATTERN", value: source.ref.value }
          : { kind: "BRANCH", value: source.ref.case === "branch" ? source.ref.value : "" },
      paths: [...source.paths],
    };
  });
}

function sourceMessage(source: DraftSource) {
  return {
    role: source.role === "CHART" ? SourceRole.CHART : SourceRole.VALUES,
    kind: SourceKind.GIT,
    repositoryId: source.repositoryId,
    ref:
      source.ref.kind === "BRANCH"
        ? { case: "branch" as const, value: source.ref.value }
        : { case: "tagPattern" as const, value: source.ref.value },
    paths: source.paths,
  };
}

// The row above "Kind" in the card "Chart source" (web spec §9p).
function ChartScanRow(props: { state: ScanState | undefined; newCredential: boolean }) {
  const { t } = useLingui();
  const { application, refetch } = useApplication();
  const canEdit = useProjectPermissions().includes("application.edit");
  const { scan, failed, disabled } = useScanNow(application, refetch);
  const state = props.state;
  const scanning = state?.status === ScanStatus.SCANNING;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-col items-start gap-2 sm:flex-row sm:items-center sm:gap-3">
        <ScanPill state={state} />
        {scanning && props.newCredential ? (
          <span className="min-w-0 text-compact-regular text-text-secondary sm:flex-1">
            {t`Scanning with the new credential`}
          </span>
        ) : (
          <ScanCauseLine state={state} className="min-w-0 sm:flex-1" />
        )}
        {canEdit ? (
          // Figma shows the disabled button with its fill, and the enabled one as text only.
          <span className="sm:ml-auto">
            <Button
              variant={disabled ? "secondary" : "plain"}
              isDisabled={disabled}
              onPress={() => void scan()}
            >
              {t`Scan now`}
            </Button>
          </span>
        ) : null}
      </div>
      {failed ? <Alert>{t`The scan did not start. Try again.`}</Alert> : null}
    </div>
  );
}

function SourcesForm() {
  const { t } = useLingui();
  const queryClient = useQueryClient();
  const transport = useTransport();
  const { project } = useCurrentProject();
  const { application, refetch } = useApplication();
  const repositories = useAllRepositories();
  const credentials = useAllCredentials();
  const client = useMemo(() => createClient(ApplicationService, transport), [transport]);
  const repositoryClient = useMemo(() => createClient(RepositoryService, transport), [transport]);
  // The input stays while the banner shows (web spec §9j), so it lives apart from the read.
  const [edited, setEdited] = useState<DraftSource[]>();
  const [attempted, setAttempted] = useState(false);
  // Each card reports its own open form, so one closing never hides the other.
  const [creatingChart, setCreatingChart] = useState(false);
  const [creatingValues, setCreatingValues] = useState(false);
  const [saving, setSaving] = useState(false);
  const [stale, setStale] = useState(false);
  const [failure, setFailure] = useState<string>();
  // Set after a save that moved the chart repository to another credential, until its scan ends.
  const sawScan = useRef(false);
  const [newCredential, setNewCredential] = useState(false);
  useScanPolling(application, refetch);
  const chartScanning =
    application.sources.find((source) => source.role === SourceRole.CHART)?.scanState?.status ===
    ScanStatus.SCANNING;
  useEffect(() => {
    if (!chartScanning) setNewCredential((flag) => (flag && sawScan.current ? false : flag));
    sawScan.current = chartScanning;
  }, [chartScanning]);

  if (repositories.isError || credentials.isError) {
    return <Alert>{t`Something went wrong. Try again.`}</Alert>;
  }
  if (repositories.data === undefined || credentials.data === undefined) {
    return <Progress label={t`Loading`} />;
  }
  const known = repositories.data;
  const stored = storedSources(application, known);
  const sources = edited ?? stored;
  const unchanged = JSON.stringify(sources) === JSON.stringify(stored);
  const errors = attempted ? checkSources({ ...emptyDraft(), sources }) : {};
  const chart = sources.findIndex((source) => source.role === "CHART");

  function change(next: DraftSource[]) {
    setEdited(shareCredential(sources, next));
    setFailure(undefined);
  }

  async function onSave() {
    setAttempted(true);
    setStale(false);
    setFailure(undefined);
    if (Object.keys(checkSources({ ...emptyDraft(), sources })).length > 0) return;
    setSaving(true);
    try {
      const saved = await saveRepositories({
        client: repositoryClient,
        organisationId: project.organisationId,
        projectId: project.id,
        repositories: known,
        sources,
      });
      if (saved.mismatched.length > 0) {
        // The core stored another credential. The field shows it, and the page stays open.
        setEdited(saved.sources);
        return;
      }
      const chartAt = saved.sources.findIndex((source) => source.role === "CHART");
      const chartBefore = known.find(({ id }) => id === saved.sources[chartAt]?.repositoryId);
      const moved =
        chartBefore !== undefined &&
        chartBefore.credentialId !== saved.sources[chartAt]?.credentialId;
      await client.replaceSources({
        organisationId: project.organisationId,
        projectId: project.id,
        applicationId: application.id,
        sources: saved.sources.map(sourceMessage),
        etag: application.etag,
      });
      await Promise.all([invalidateApplications(queryClient), invalidateCredentials(queryClient)]);
      setEdited(undefined);
      setAttempted(false);
      if (moved) setNewCredential(true);
    } catch (err) {
      if (isStaleEtag(err)) setStale(true);
      else if (isNotFound(err)) {
        setFailure(t`A repository no longer exists. Check the sources.`);
      } else setFailure(t`The sources were not saved. Try again.`);
    } finally {
      // A repository may exist by now, so the next save finds it.
      await invalidateRepositories(queryClient);
      setSaving(false);
    }
  }

  async function reload() {
    await Promise.all([refetch(), invalidateRepositories(queryClient)]);
    setEdited(undefined);
    setAttempted(false);
    setStale(false);
  }

  function discard() {
    setEdited(undefined);
    setAttempted(false);
    setStale(false);
    setFailure(undefined);
  }

  const idle = unchanged || saving;
  return (
    <div className="flex min-w-0 flex-col gap-4">
      {stale ? <StaleBanner onReload={() => void reload()} /> : null}
      {failure === undefined ? null : <Alert>{failure}</Alert>}
      {chart < 0 ? null : (
        <Card title={t`Chart source`}>
          <ChartScanRow
            state={
              application.sources.find((source) => source.role === SourceRole.CHART)?.scanState
            }
            newCredential={newCredential}
          />
          <SourceFields
            source={sources[chart]!}
            onChange={(next) => change(sources.map((source, i) => (i === chart ? next : source)))}
            credentials={credentials.data}
            repositories={known}
            errors={sourceErrors(errors, chart)}
            onCreatingChange={setCreatingChart}
          />
        </Card>
      )}
      <ValuesSourcesCard
        sources={sources}
        onChange={change}
        credentials={credentials.data}
        repositories={known}
        errors={errors}
        onCreatingChange={setCreatingValues}
        scanStates={application.sources.map((source) => ({
          repositoryId: source.repositoryId,
          state: source.scanState,
        }))}
      />
      <div className="flex items-center gap-3">
        <Button isDisabled={idle || creatingChart || creatingValues} onPress={() => void onSave()}>
          {t`Save changes`}
        </Button>
        <Button variant="plain" isDisabled={idle} onPress={discard}>
          {t`Discard`}
        </Button>
        {unchanged ? (
          <span className="text-compact-regular text-text-secondary">{t`No unsaved changes`}</span>
        ) : null}
      </div>
    </div>
  );
}

// The sources of an application (web spec §9n, frame A9).
export function SettingsSourcesPage() {
  const { t } = useLingui();
  return (
    <SettingsShell title={t`Sources`}>
      <SourcesForm />
    </SettingsShell>
  );
}
