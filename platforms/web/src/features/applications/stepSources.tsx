import { createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { RepositoryService } from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { useEffect, useMemo, useRef, useState } from "react";
import { Alert } from "../../ui/Alert";
import { isStaleEtag } from "../../ui/apiError";
import { Progress } from "../../ui/Progress";
import { StaleBanner } from "../../ui/StaleBanner";
import { useCurrentProject } from "../session/session";
import { invalidateRepositories, useAllCredentials, useAllRepositories } from "./api";
import type { DraftBody, DraftSource } from "./draftBody";
import { checkSources } from "./rules";
import { knownRepository, saveRepositories, shareCredential } from "./saveRepositories";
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
  const { edit } = wizard;

  // A known repository shows its stored credential, also in a draft that an older read wrote. The
  // person changes it in this session, or not at all.
  const normalised = useRef(false);
  const readyData = credentials.data !== undefined && repositories.data !== undefined;
  const knownList = repositories.data;
  useEffect(() => {
    if (!readyData || normalised.current || knownList === undefined) return;
    normalised.current = true;
    edit((current) => {
      let changed = false;
      const sources = current.sources.map((source) => {
        const repository = knownRepository(knownList, source);
        if (repository === undefined || repository.credentialId === source.credentialId) {
          return source;
        }
        changed = true;
        return { ...source, repositoryId: repository.id, credentialId: repository.credentialId };
      });
      return changed ? { ...current, sources } : current;
    });
  }, [readyData, knownList, edit]);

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

  // The errors that Continue showed go as the person fixes their fields. A field that showed none
  // stays quiet until the next Continue.
  function changeSources(compute: (sources: DraftSource[]) => DraftSource[]) {
    let next: DraftBody = wizard.draft;
    wizard.edit((current) => {
      next = { ...current, sources: shareCredential(current.sources, compute(current.sources)) };
      return next;
    });
    wizard.setErrors((shown) => {
      if (Object.keys(shown).length === 0) return shown;
      const found = checkSources(next);
      return Object.fromEntries(Object.entries(found).filter(([field]) => field in shown));
    });
  }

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
        // Each repository is named in the draft as soon as it exists, also when a later one fails.
        onSaved: (index, source) =>
          wizard.edit((current) => ({
            ...current,
            sources: current.sources.map((own, i) =>
              i === index
                ? { ...own, repositoryId: source.repositoryId, credentialId: source.credentialId }
                : own,
            ),
          })),
      });
      setStale(false);
      // The core stored another credential than the chosen one. The fields now show it.
      return saved.mismatched.length === 0;
    } catch (err) {
      // Repositories saved before the failure keep their place in the draft on the next try.
      if (isStaleEtag(err)) setStale(true);
      else setFailed(true);
      return false;
    } finally {
      // The next try reads the etags of what this try changed, so it shows no change by someone else.
      await invalidateRepositories(queryClient);
      await wizard.flush();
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
              changeSources((sources) =>
                sources.map((source, i) => (i === chartIndex ? next : source)),
              )
            }
            onCredentialCreated={() => void wizard.flush()}
            credentials={credentialList}
            repositories={repositoryList}
            errors={sourceErrors(errors, chartIndex)}
            onCreatingChange={setCreatingChart}
          />
        ) : null}
        <ValuesSourcesCard
          sources={draft.sources}
          onChange={(sources) => changeSources(() => sources)}
          onCredentialCreated={() => void wizard.flush()}
          credentials={credentialList}
          repositories={repositoryList}
          errors={errors}
          onCreatingChange={setCreatingValues}
        />
      </div>
    </WizardStep>
  );
}
