import { createConnectQueryKey, useMutation } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "@tanstack/react-router";
import { ProjectService } from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { useState, type FormEvent } from "react";
import { Alert } from "../../ui/Alert";
import { isStaleEtag } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { Page } from "../../ui/Page";
import { StaleBanner } from "../../ui/StaleBanner";
import { TextField } from "../../ui/TextField";
import { useCurrentProject } from "../session/session";
import { projectHref, useProjectCrumbs } from "../session/project";

const maxName = 100;
const maxDescription = 500;

// Name and description of the project (web spec §9e).
export function GeneralPage() {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const { project, refetch } = useCurrentProject();
  const crumbs = useProjectCrumbs(t`General`);
  const updateProject = useMutation(ProjectService.method.updateProject);
  // The input stays while the banner shows (web spec §9j), so it lives apart from the read.
  const [draft, setDraft] = useState<{ name: string; description: string }>();
  const [stale, setStale] = useState(false);
  const [failed, setFailed] = useState(false);
  const name = draft?.name ?? project.name;
  const description = draft?.description ?? project.description;

  const nameError =
    name.trim() === "" || name.length > maxName
      ? t`Enter a name of 1 to 100 characters.`
      : undefined;
  const descriptionError =
    description.length > maxDescription
      ? t`Enter a description of at most 500 characters.`
      : undefined;
  const unchanged = name === project.name && description === project.description;
  const invalid = nameError !== undefined || descriptionError !== undefined;

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (invalid || unchanged || updateProject.isPending) return;
    setStale(false);
    setFailed(false);
    try {
      const saved = await updateProject.mutateAsync({
        project: {
          id: project.id,
          organisationId: project.organisationId,
          name,
          description,
          etag: project.etag,
        },
        updateMask: { paths: ["name", "description"] },
      });
      // The next save needs the new etag, and the switcher the new name.
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: createConnectQueryKey({
            schema: ProjectService.method.listProjects,
            cardinality: undefined,
          }),
        }),
        queryClient.invalidateQueries({
          queryKey: createConnectQueryKey({
            schema: ProjectService.method.getProject,
            cardinality: undefined,
          }),
        }),
      ]);
      setDraft(undefined);
      const renamed = saved.project;
      if (renamed !== undefined && renamed.name !== project.name) {
        router.history.replace(projectHref(slug, renamed.name, renamed.id, "settings/general"));
      }
    } catch (err) {
      if (isStaleEtag(err)) setStale(true);
      else setFailed(true);
    }
  }

  async function reload() {
    await refetch();
    setDraft(undefined);
    setStale(false);
  }

  return (
    <Page title={t`General`} breadcrumbs={crumbs} section="settings">
      <form
        onSubmit={(event) => void onSubmit(event)}
        className="flex max-w-[720px] flex-col gap-4"
      >
        {stale ? <StaleBanner onReload={() => void reload()} /> : null}
        {failed ? <Alert>{t`The project was not saved. Try again.`}</Alert> : null}
        <TextField
          label={t`Name`}
          value={name}
          onChange={(value) => setDraft({ name: value, description })}
          error={nameError}
        />
        <TextField
          label={t`Description`}
          value={description}
          onChange={(value) => setDraft({ name, description: value })}
          error={descriptionError}
        />
        <div>
          <Button type="submit" isDisabled={invalid || unchanged || updateProject.isPending}>
            {t`Save`}
          </Button>
        </div>
      </form>
    </Page>
  );
}
