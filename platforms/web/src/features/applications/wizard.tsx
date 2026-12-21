import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useTransport } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useLocation, useRouter, type RouterHistory } from "@tanstack/react-router";
import { ApplicationService } from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Alert } from "../../ui/Alert";
import { reasonOf } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { ConfirmDialog } from "../../ui/ConfirmDialog";
import { Page } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { formatResourceSegment } from "../../ui/resourceSegment";
import type { Step } from "../../ui/Steps";
import { useApplicationsCrumbs } from "../session/project";
import { MissingRoute, useCurrentProject, useProjectPermissions } from "../session/session";
import { applicationOf, invalidateApplications } from "./api";
import { emptyDraft, readDraft, writeDraft, type DraftBody } from "./draftBody";
import type { Target } from "./graph";
import { checkStep, type Errors } from "./rules";

// The wizard of a new application (web spec §9l). The provider holds the draft of the person, the
// reached step, and every save. The steps read and change the draft through `useWizard`.

const stepSegments = ["application", "sources", "landscapes", "rollout-graph", "review"] as const;
const lastStep = stepSegments.length;
const saveDelayMs = 2000;

// A save that the page left behind must finish before the next visit reads the draft, or the read
// answers with the older one. The key is the project.
const lastSave = new Map<string, Promise<unknown>>();

type Wizard = {
  draft: DraftBody;
  // The step of the page, 1 to 5.
  step: number;
  // The step the person reached, 1 to 5.
  reached: number;
  // Changes the draft, and starts the timer of the save.
  edit: (change: DraftBody | ((draft: DraftBody) => DraftBody)) => void;
  // Opens a step. A step beyond the reached one becomes the reached step.
  goTo: (step: number) => void;
  // Saves at once, and waits for the save.
  flush: () => Promise<void>;
  // Deletes the draft and opens the Applications page. Returns false when the delete failed.
  discard: () => Promise<boolean>;
  // Creates the application, and opens its overview. A failure shows in `createError`, or leads
  // back to step 1 with `errors.name`.
  create: (nameOf: (target: Target) => string) => Promise<void>;
  creating: boolean;
  createError: string | undefined;
  // The errors by field of the step, as `rules.ts` names the fields.
  errors: Errors;
  setErrors: (errors: Errors | ((errors: Errors) => Errors)) => void;
  stepHref: (step: number) => string;
  applicationsHref: string;
  // The time of the last save, and whether the newest one failed.
  savedAt: Date | undefined;
  saveFailed: boolean;
  retrySave: () => void;
};

const WizardContext = createContext<Wizard | undefined>(undefined);

export function useWizard(): Wizard {
  const wizard = useContext(WizardContext);
  if (!wizard) throw new Error("useWizard needs a WizardProvider above it");
  return wizard;
}

// The wizard belongs to a person with `application.edit`. Everyone else sees the missing page.
export function WizardProvider(props: { children: ReactNode }) {
  const permissions = useProjectPermissions();
  if (!permissions.includes("application.edit")) return <MissingRoute />;
  return <LoadedWizard>{props.children}</LoadedWizard>;
}

type Load = { kind: "loading" } | { kind: "failed" } | { kind: "unreadable" } | { kind: "ready" };

type SaveState = { savedAt: Date | undefined; failed: boolean };

type WizardHistoryState = { wizardStart?: number; __TSR_index?: number };

// A browser moves through its history asynchronously, so a replace must wait for the move. Without
// the wait it changes the entry that the person just left.
function goBack(history: RouterHistory, steps: number): Promise<void> {
  return new Promise((resolve) => {
    const stop = history.subscribe(() => {
      stop();
      resolve();
    });
    history.go(-steps);
  });
}

function LoadedWizard(props: { children: ReactNode }) {
  const { t } = useLingui();
  const router = useRouter();
  const history = router.history;
  const queryClient = useQueryClient();
  const transport = useTransport();
  const client = useMemo(() => createClient(ApplicationService, transport), [transport]);
  const { project } = useCurrentProject();
  const { organisationId, id: projectId } = project;
  const pathname = useLocation({ select: (location) => location.pathname });
  const crumbs = useApplicationsCrumbs({ label: t`New application` });

  const place = /^(.*)\/new(?:\/([^/]+))?\/?$/.exec(pathname);
  const base = place?.[1] ?? pathname;
  const step = stepSegments.findIndex((segment) => segment === place?.[2]) + 1;
  const stepHref = useCallback(
    (target: number) => `${base}/new/${stepSegments[target - 1]}`,
    [base],
  );

  const [load, setLoad] = useState<Load>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [draft, setDraft] = useState<DraftBody>(emptyDraft);
  const [reached, setReached] = useState(1);
  const [saveState, setSaveState] = useState<SaveState>({ savedAt: undefined, failed: false });
  const [errors, setErrors] = useState<Errors>({});
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string>();

  const draftRef = useRef(draft);
  const reachedRef = useRef(1);
  const readyRef = useRef(false);
  // Input that the core has not stored yet.
  const dirtyRef = useRef(false);
  // The create runs, or its answer may be lost: no save starts until the next edit.
  const stoppedRef = useRef(false);
  // The application exists, or the draft is gone: no save starts again.
  const finishedRef = useRef(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const chainRef = useRef<Promise<unknown>>(Promise.resolve());
  // A retry of the same input keeps its ID, so the core makes one application (spec §9l.5).
  const requestRef = useRef<{ input: string; id: string } | undefined>(undefined);
  const creatingRef = useRef(false);
  // The history index where the wizard began. A link of the sidebar adds an entry without it.
  const startRef = useRef<number | undefined>(undefined);

  useEffect(() => {
    let cancelled = false;
    readyRef.current = false;
    void (async () => {
      await lastSave.get(projectId)?.catch(() => undefined);
      try {
        const response = await client.getDraft({ organisationId, projectId });
        if (cancelled) return;
        const stored = response.draft;
        if (stored === undefined) {
          draftRef.current = emptyDraft();
          reachedRef.current = 1;
        } else {
          const body = readDraft(stored.body);
          if (body === undefined) {
            setLoad({ kind: "unreadable" });
            return;
          }
          draftRef.current = body;
          reachedRef.current = Math.min(Math.max(stored.step, 1), lastStep);
          if (stored.updateTime !== undefined) {
            setSaveState({ savedAt: timestampDate(stored.updateTime), failed: false });
          }
        }
        setDraft(draftRef.current);
        setReached(reachedRef.current);
        readyRef.current = true;
        setLoad({ kind: "ready" });
      } catch {
        if (!cancelled) setLoad({ kind: "failed" });
      }
    })();
    return () => {
      // readyRef stays set: the flush on unmount runs after this cleanup and must still save.
      cancelled = true;
    };
  }, [client, organisationId, projectId, attempt]);

  const save = useCallback(async () => {
    // An edit during the create must not bring the draft back after the create deleted it.
    if (
      !readyRef.current ||
      stoppedRef.current ||
      finishedRef.current ||
      creatingRef.current ||
      !dirtyRef.current
    ) {
      return;
    }
    // The input is read now, so a save that waited carries the newest one.
    dirtyRef.current = false;
    try {
      const response = await client.saveDraft({
        organisationId,
        projectId,
        draft: { step: reachedRef.current, body: writeDraft(draftRef.current) },
      });
      const time = response.draft?.updateTime;
      setSaveState({
        savedAt: time === undefined ? new Date() : timestampDate(time),
        failed: false,
      });
      void invalidateApplications(queryClient);
    } catch {
      dirtyRef.current = true;
      setSaveState((state) => ({ ...state, failed: true }));
    }
  }, [client, organisationId, projectId, queryClient]);

  // Saves run one at a time. Each one starts when the one before has ended.
  const flush = useCallback(() => {
    clearTimeout(timerRef.current);
    timerRef.current = undefined;
    const run = chainRef.current.then(save);
    chainRef.current = run;
    lastSave.set(projectId, run);
    return run;
  }, [save, projectId]);

  const flushRef = useRef(flush);
  useEffect(() => {
    flushRef.current = flush;
  }, [flush]);
  // A pending save runs at once when the person opens another page of the UI.
  useEffect(
    () => () => {
      void flushRef.current();
    },
    [],
  );

  const edit = useCallback((change: DraftBody | ((draft: DraftBody) => DraftBody)) => {
    const next = typeof change === "function" ? change(draftRef.current) : change;
    draftRef.current = next;
    dirtyRef.current = true;
    stoppedRef.current = false;
    setDraft(next);
    setCreateError(undefined);
    clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => void flushRef.current(), saveDelayMs);
  }, []);

  const open = useCallback(
    (path: string, replace: boolean) => {
      const state = history.location.state as WizardHistoryState;
      const next = { wizardStart: state.wizardStart ?? startRef.current ?? state.__TSR_index };
      startRef.current = next.wizardStart;
      if (replace) history.replace(path, next);
      else history.push(path, next);
    },
    [history],
  );

  const goTo = useCallback(
    (target: number) => {
      const clamped = Math.min(Math.max(target, 1), lastStep);
      if (clamped > reachedRef.current) {
        reachedRef.current = clamped;
        setReached(clamped);
        dirtyRef.current = true;
      }
      setErrors({});
      open(stepHref(clamped), false);
    },
    [open, stepHref],
  );

  // A step opens at its reached step at most (D-925), and each entry knows where the wizard began.
  useEffect(() => {
    if (load.kind !== "ready") return;
    const wanted = step === 0 || step > reachedRef.current ? reachedRef.current : step;
    const state = history.location.state as WizardHistoryState;
    startRef.current = state.wizardStart ?? startRef.current;
    if (wanted !== step || state.wizardStart === undefined) open(stepHref(wanted), true);
  }, [load.kind, step, history, open, stepHref]);

  // Each change of the step saves the draft.
  useEffect(() => {
    if (load.kind === "ready" && dirtyRef.current) void flushRef.current();
  }, [load.kind, step]);

  const discard = useCallback(async () => {
    finishedRef.current = true;
    clearTimeout(timerRef.current);
    await chainRef.current;
    try {
      await client.discardDraft({ organisationId, projectId });
    } catch {
      finishedRef.current = false;
      return false;
    }
    dirtyRef.current = false;
    await invalidateApplications(queryClient);
    history.replace(base, {});
    return true;
  }, [client, organisationId, projectId, queryClient, history, base]);

  const create = useCallback(
    async (nameOf: (target: Target) => string) => {
      if (creatingRef.current) return;
      // The step links skip the checks of Continue, so the create runs them again (D-839).
      for (let checked = 1; checked < lastStep; checked++) {
        const found = checkStep(checked, draftRef.current, nameOf);
        if (Object.keys(found).length > 0) {
          goTo(checked);
          setErrors(found);
          return;
        }
      }
      let resave = false;
      creatingRef.current = true;
      setCreating(true);
      setCreateError(undefined);
      // The create waits for the save that runs, and no later save may write the draft again.
      stoppedRef.current = true;
      clearTimeout(timerRef.current);
      await chainRef.current;
      try {
        const application = applicationOf(draftRef.current);
        const input = JSON.stringify(application);
        if (requestRef.current?.input !== input) {
          requestRef.current = { input, id: crypto.randomUUID() };
        }
        const response = await client.createApplication({
          organisationId,
          projectId,
          requestId: requestRef.current.id,
          application,
        });
        finishedRef.current = true;
        await invalidateApplications(queryClient);
        const created = response.application;
        // Going back from the overview must open the page before the wizard (spec §9l.5).
        const state = history.location.state as WizardHistoryState;
        if (state.wizardStart !== undefined && state.__TSR_index !== undefined) {
          const steps = state.__TSR_index - state.wizardStart;
          if (steps > 0) await goBack(history, steps);
        }
        history.replace(
          created === undefined
            ? base
            : `${base}/${formatResourceSegment(created.name, created.id)}`,
          {},
        );
      } catch (err) {
        const reason = reasonOf(err);
        const code = ConnectError.from(err).code;
        // The core refused the create, so the draft is still there and the answer is not lost.
        let refused = true;
        if (reason === "APPLICATION_NAME_TAKEN") {
          goTo(1);
          setErrors({ name: t`This name is taken in the project` });
        } else if (reason === "NOT_FOUND" || code === Code.NotFound) {
          setCreateError(
            t`A repository or a landscape no longer exists. Check the sources and the landscapes.`,
          );
        } else if (reason === "INVALID_REQUEST" || code === Code.InvalidArgument) {
          setCreateError(t`The application was not created. Check your input.`);
        } else {
          refused = false;
          setCreateError(t`The application was not created. Try again.`);
        }
        if (refused) {
          stoppedRef.current = false;
          dirtyRef.current = true;
          resave = true;
        }
      } finally {
        creatingRef.current = false;
        setCreating(false);
        if (resave) void flushRef.current();
      }
    },
    [client, organisationId, projectId, queryClient, history, base, goTo, t],
  );

  const wizard: Wizard = {
    draft,
    step,
    reached,
    edit,
    goTo,
    flush,
    discard,
    create,
    creating,
    createError,
    errors,
    setErrors,
    stepHref,
    applicationsHref: base,
    savedAt: saveState.savedAt,
    saveFailed: saveState.failed,
    retrySave: () => void flush(),
  };

  if (load.kind === "loading") {
    return (
      <Page title={t`New application`} breadcrumbs={crumbs} section="project">
        <Progress label={t`Loading`} />
      </Page>
    );
  }
  if (load.kind === "failed") {
    return (
      <Page title={t`New application`} breadcrumbs={crumbs} section="project">
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <div>
          <Button
            onPress={() => {
              setLoad({ kind: "loading" });
              setAttempt((count) => count + 1);
            }}
          >{t`Try again`}</Button>
        </div>
      </Page>
    );
  }
  if (load.kind === "unreadable") {
    return (
      <WizardContext.Provider value={wizard}>
        <Page title={t`This draft cannot be opened`} breadcrumbs={crumbs} section="project">
          <p className="text-compact-regular text-text-secondary">
            {t`The draft was written by another version of Konfidence. Discard it to start again.`}
          </p>
          <DiscardDraft />
        </Page>
      </WizardContext.Provider>
    );
  }
  // The redirect to the reached step runs in an effect, so the step of a wrong path never shows.
  if (step === 0 || step > reached) {
    return (
      <Page title={t`New application`} breadcrumbs={crumbs} section="project">
        <Progress label={t`Loading`} />
      </Page>
    );
  }
  return <WizardContext.Provider value={wizard}>{props.children}</WizardContext.Provider>;
}

// The button and the dialog that discard the draft (web spec §9l).
function DiscardDraft(props: { variant?: "secondary" | "plain" }) {
  const { t } = useLingui();
  const { discard } = useWizard();
  const [asking, setAsking] = useState(false);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);

  async function confirm() {
    setPending(true);
    const ok = await discard();
    setPending(false);
    setAsking(false);
    setFailed(!ok);
  }

  return (
    <>
      {failed ? <Alert>{t`The draft was not discarded. Try again.`}</Alert> : null}
      <Button variant={props.variant ?? "secondary"} onPress={() => setAsking(true)}>
        {t`Discard draft`}
      </Button>
      {asking ? (
        <ConfirmDialog
          title={t`Discard draft?`}
          actionLabel={t`Discard draft`}
          isPending={pending}
          onConfirm={() => void confirm()}
          onCancel={() => setAsking(false)}
        >
          <p className="text-compact-regular text-text-secondary">
            {t`The input of this draft is lost.`}
          </p>
        </ConfirmDialog>
      ) : null}
    </>
  );
}

// The frame of a step: the sidebar with the steps, the title, and the buttons (web spec §9l).
// Without `onContinue`, Continue checks the step through `rules.ts` and shows the errors at the
// fields. A step with its own work, such as the repositories of step 2, passes `onContinue`, runs
// the check itself, sets `errors`, and returns whether the next step opens.
export function WizardStep(props: {
  children: ReactNode;
  onContinue?: () => boolean | Promise<boolean>;
  // The names of the targets for the check of step 4.
  nameOf?: (target: Target) => string;
  // A step holds Continue back while a form is open.
  continueDisabled?: boolean;
  // The rollout graph uses the full width. Every other step keeps 760 px (frames A1 to A6).
  wide?: boolean;
  // Takes the place of Continue on the last step, such as "Create application".
  finish?: ReactNode;
}) {
  const { t } = useLingui();
  const wizard = useWizard();
  const crumbs = useApplicationsCrumbs({ label: t`New application` });
  const [busy, setBusy] = useState(false);
  const { step, reached, draft } = wizard;

  const name = draft.application.name.trim() === "" ? t`the application` : draft.application.name;
  const titles = [
    t`Name the application`,
    t`Where Konfidence reads ${name}`,
    t`Where ${name} runs`,
    t`How a release of ${name} rolls out`,
    t`Create ${name}`,
  ];
  const labels = [t`Application`, t`Sources`, t`Landscapes`, t`Rollout graph`, t`Review`];
  const steps: Step[] = labels.map((label, index) => ({
    label,
    href: index + 1 <= reached ? wizard.stepHref(index + 1) : undefined,
    state: index + 1 < step ? "done" : index + 1 === step ? "current" : "upcoming",
  }));

  let status: string | undefined;
  if (!wizard.saveFailed && wizard.savedAt) {
    const time = wizard.savedAt.toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    });
    status = t`Draft saved ${time}`;
  }

  async function onContinue() {
    if (busy) return;
    setBusy(true);
    try {
      let ok: boolean;
      if (props.onContinue) {
        ok = await props.onContinue();
      } else {
        const found = checkStep(step, wizard.draft, props.nameOf ?? ((target) => target.id));
        wizard.setErrors(found);
        ok = Object.keys(found).length === 0;
      }
      if (ok) wizard.goTo(step + 1);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Page
      title={titles[step - 1] ?? ""}
      eyebrow={t`Step ${step} of ${lastStep}`}
      breadcrumbs={crumbs}
      section="project"
      navigation={{
        back: {
          label: t`Applications`,
          href: wizard.applicationsHref,
        },
        title: t`New application`,
        status,
        steps,
      }}
    >
      <div
        className={`flex min-w-0 flex-col gap-5 pt-2 ${props.wide === true ? "" : "max-w-[760px]"}`}
      >
        {wizard.saveFailed ? (
          <div className="flex items-center gap-3">
            <Alert tone="warning">{t`Draft not saved`}</Alert>
            <Button variant="secondary" onPress={wizard.retrySave}>
              {t`Try again`}
            </Button>
          </div>
        ) : null}
        {props.children}
        <div className="mt-8 flex flex-wrap items-center justify-between gap-2">
          <div className="flex gap-3">
            {step > 1 ? (
              <Button variant="secondary" onPress={() => wizard.goTo(step - 1)}>
                {t`Back`}
              </Button>
            ) : null}
            {step < lastStep ? (
              <Button
                isDisabled={busy || props.continueDisabled === true}
                onPress={() => void onContinue()}
              >
                {t`Continue`}
              </Button>
            ) : (
              props.finish
            )}
          </div>
          <DiscardDraft variant="plain" />
        </div>
      </div>
    </Page>
  );
}
