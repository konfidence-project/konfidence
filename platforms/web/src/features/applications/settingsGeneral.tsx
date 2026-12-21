import { useMutation } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import {
  ApplicationService,
  UpdateApplicationRequestSchema,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import { useState, type FormEvent } from "react";
import { Alert } from "../../ui/Alert";
import { isStaleEtag, reasonOf, violations } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { Card } from "../../ui/Card";
import { StaleBanner } from "../../ui/StaleBanner";
import { TextField } from "../../ui/TextField";
import { useCurrentProject } from "../session/session";
import { invalidateApplications } from "./api";
import { SettingsShell, useApplication } from "./settingsShell";

// Name and description of the application (web spec §9n). The form copies the one of the project
// settings (frame P3).
function GeneralForm() {
  const { t } = useLingui();
  const queryClient = useQueryClient();
  const { project } = useCurrentProject();
  const { application, refetch, href } = useApplication();
  const address = `${window.location.host}${href}`;
  const update = useMutation(ApplicationService.method.updateApplication);
  // The input stays while the banner shows (web spec §9j), so it lives apart from the read.
  const [edited, setEdited] = useState<{ name: string; description: string }>();
  const [stale, setStale] = useState(false);
  const [failed, setFailed] = useState(false);
  const [taken, setTaken] = useState<string>();
  const name = edited?.name ?? application.name;
  const description = edited?.description ?? application.description;

  const found = violations(UpdateApplicationRequestSchema, {
    organisationId: project.organisationId,
    projectId: project.id,
    application: { id: application.id, name, description, etag: application.etag },
    updateMask: { paths: ["name", "description"] },
  });
  const nameInvalid = found.some(
    ({ path, ruleId }) =>
      path === "application.name" || ruleId === "application.masked_name_not_empty",
  );
  const nameError = nameInvalid
    ? name === ""
      ? t`Enter a name.`
      : t`Use lowercase letters, digits, and hyphens, and start with a letter. At most 63 characters.`
    : taken === name
      ? t`This name is taken in the project`
      : undefined;
  const descriptionError = found.some(({ path }) => path === "application.description")
    ? t`Use at most 500 characters.`
    : undefined;
  const unchanged = name === application.name && description === application.description;
  const invalid = nameInvalid || descriptionError !== undefined;

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (invalid || unchanged || update.isPending) return;
    setStale(false);
    setFailed(false);
    try {
      await update.mutateAsync({
        organisationId: project.organisationId,
        projectId: project.id,
        application: { id: application.id, name, description, etag: application.etag },
        updateMask: { paths: ["name", "description"] },
      });
      // The next save needs the new etag. The new name moves the address once the read is back.
      await invalidateApplications(queryClient);
      setEdited(undefined);
    } catch (err) {
      if (isStaleEtag(err)) setStale(true);
      else if (reasonOf(err) === "APPLICATION_NAME_TAKEN") setTaken(name);
      else setFailed(true);
    }
  }

  async function reload() {
    await refetch();
    setEdited(undefined);
    setStale(false);
  }

  return (
    <form onSubmit={(event) => void onSubmit(event)} className="flex min-w-0 flex-col gap-4">
      {stale ? <StaleBanner onReload={() => void reload()} /> : null}
      {failed ? <Alert>{t`The application was not saved. Try again.`}</Alert> : null}
      <Card title={t`Application`}>
        <TextField
          label={t`Name`}
          value={name}
          onChange={(value) => setEdited({ name: value, description })}
          error={nameError}
          autoComplete="off"
        />
        <TextField
          label={t`Description`}
          value={description}
          onChange={(value) => setEdited({ name, description: value })}
          error={descriptionError}
        />
        <div className="flex min-w-0 flex-col gap-0.5 text-meta-regular text-text-secondary">
          <span className="text-meta-strong">{t`Address`}</span>
          <span className="font-mono text-mono-meta max-sm:break-all">{address}</span>
        </div>
        <div>
          <Button type="submit" isDisabled={invalid || unchanged || update.isPending}>
            {t`Save`}
          </Button>
        </div>
      </Card>
    </form>
  );
}

export function SettingsGeneralPage() {
  const { t } = useLingui();
  return (
    <SettingsShell title={t`General`}>
      <GeneralForm />
    </SettingsShell>
  );
}
