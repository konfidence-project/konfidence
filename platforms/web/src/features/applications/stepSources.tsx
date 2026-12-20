import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { RepositoryService } from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { useMemo, useState } from "react";
import { Alert } from "../../ui/Alert";
import { isStaleEtag } from "../../ui/apiError";
import { Progress } from "../../ui/Progress";
import { StaleBanner } from "../../ui/StaleBanner";
import { useCurrentProject } from "../session/session";
import { invalidateRepositories, useAllCredentials, useAllRepositories } from "./api";
import { checkSources } from "./rules";
import { saveRepositories } from "./saveRepositories";
import { ChartSourceCard, sourceErrors, ValuesSourcesCard } from "./sourceFields";
import { useWizard, WizardStep } from "./wizard";

// Step 2 of the wizard (web spec §9l.2, frames A2 and A3). Continue creates or updates the
// repositories, and the draft then keeps their IDs.
export function StepSources() {
  const { t } = useLingui();
  const wizard = useWizard();
  const transport = useTransport();
  const queryClient = useQueryClient();
  const { project } = useCurrentProject();
  const client = useMemo(() => createClient(RepositoryService, transport), [transport]);
  const credentials = useAllCredentials();
  const repositories = useAllRepositories();
  // Each card reports its own open form, so one closing never hides the other.
  const [creatingChart, setCreatingChart] = useState(false);
  const [creatingValues, setCreatingValues] = useState(false);
  const [stale, setStale] = useState(false);
  const [failed, setFailed] = useState(false);

  if (credentials.isError || repositories.isError) {
    return (
      <WizardStep continueDisabled>
        <Alert>{t`The repositories could not be loaded. Reload the page to try again.`}</Alert>
      </WizardStep>
    );
  }
  if (!credentials.data || !repositories.data) {
    return (
      <WizardStep continueDisabled>
        <Progress label={t`Loading`} />
      </WizardStep>
    );
  }
  const credentialList = credentials.data;
  const repositoryList = repositories.data;
  const { draft, errors } = wizard;
  const chartIndex = draft.sources.findIndex((source) => source.role === "CHART");
  const chart = draft.sources[chartIndex];

  async function onContinue(): Promise<boolean> {
    setFailed(false);
    const found = checkSources(wizard.draft);
    wizard.setErrors(found);
    if (Object.keys(found).length > 0) return false;
    try {
      const saved = await saveRepositories({
        client,
        organisationId: project.organisationId,
        projectId: project.id,
        repositories: repositoryList,
        sources: wizard.draft.sources,
      });
      wizard.edit((current) => ({ ...current, sources: saved.sources }));
      await invalidateRepositories(queryClient);
      await wizard.flush();
      setStale(false);
      // The core stored another credential than the chosen one. The fields now show it.
      return saved.mismatched.length === 0;
    } catch (err) {
      // Repositories saved before the failure keep their place in the draft on the next try.
      if (isStaleEtag(err)) setStale(true);
      else setFailed(true);
      return false;
    }
  }

  return (
    <WizardStep onContinue={onContinue} continueDisabled={creatingChart || creatingValues}>
      {stale ? (
        <StaleBanner
          onReload={() => {
            void invalidateRepositories(queryClient).then(() => setStale(false));
          }}
        />
      ) : null}
      {failed ? <Alert>{t`The repositories were not saved. Try again.`}</Alert> : null}
      {errors.sources === undefined ? null : <Alert>{errors.sources}</Alert>}
      <div className="flex max-w-3xl flex-col gap-6">
        {chart ? (
          <ChartSourceCard
            source={chart}
            onChange={(next) =>
              wizard.edit((current) => ({
                ...current,
                sources: current.sources.map((source, i) => (i === chartIndex ? next : source)),
              }))
            }
            credentials={credentialList}
            repositories={repositoryList}
            errors={sourceErrors(errors, chartIndex)}
            onCreatingChange={setCreatingChart}
          />
        ) : null}
        <ValuesSourcesCard
          sources={draft.sources}
          onChange={(sources) => wizard.edit((current) => ({ ...current, sources }))}
          credentials={credentialList}
          repositories={repositoryList}
          errors={errors}
          onCreatingChange={setCreatingValues}
        />
      </div>
    </WizardStep>
  );
}
