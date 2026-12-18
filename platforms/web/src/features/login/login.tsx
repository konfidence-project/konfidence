import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearch } from "@tanstack/react-router";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { useEffect, useState } from "react";
import { Alert } from "../../ui/Alert";
import { AuthenticatorStep } from "../../ui/AuthenticatorStep";
import { Button } from "../../ui/Button";
import { CodeField } from "../../ui/CodeField";
import { EntryLayout } from "../../ui/EntryLayout";
import { getPasskey, passkeysSupported } from "../../ui/passkey";
import { RecoveryCodes } from "../../ui/RecoveryCodes";
import { TextField } from "../../ui/TextField";
import { type PickedPasskey, usePasskeyAutofill } from "./autofill";
import { PasswordStep, type Problem, ProblemAlert, problemOf, useLoginWait } from "./password";

// "/" sends a superadmin to the organisations and a member to theirs (web spec §7, D-681).
const defaultTarget = "/";

// Only a path on this origin may serve as return path. The URL parser folds a backslash, a tab, and
// a second slash into a host, so the origin check catches what a prefix check misses.
function safeTarget(raw: unknown): string {
  if (typeof raw !== "string" || !raw.startsWith("/")) return defaultTarget;
  try {
    return new URL(raw, window.location.origin).origin === window.location.origin
      ? raw
      : defaultTarget;
  } catch {
    return defaultTarget;
  }
}

type Step =
  | { name: "email" }
  | { name: "password" }
  | { name: "code"; challengeId: string }
  | { name: "recovery"; challengeId: string }
  | { name: "authenticator"; challengeId: string; key: string; otpauthUri: string }
  | { name: "codes"; recoveryCodes: string[] };

// One field and one button for the code and for the recovery code.
function SecondFactorStep(props: {
  title: string;
  label: string;
  numeric?: boolean;
  switchLabel: string;
  onSwitch: () => void;
  onSubmit: (value: string) => Promise<void>;
  onExpired: () => void;
}) {
  const { t } = useLingui();
  const [value, setValue] = useState("");
  const [problem, setProblem] = useState<Problem>();
  const [busy, setBusy] = useState(false);
  const { secondsLeft, start: startWait } = useLoginWait();

  async function submit() {
    setBusy(true);
    setProblem(undefined);
    try {
      await props.onSubmit(value);
    } catch (err) {
      const found = problemOf(err);
      if (found.kind === "expired") {
        props.onExpired();
        return;
      }
      startWait(found);
      setProblem(found);
      setValue("");
    } finally {
      setBusy(false);
    }
  }

  return (
    <EntryLayout title={props.title}>
      <ProblemAlert problem={problem} secondsLeft={secondsLeft} />
      <form
        className="flex flex-col gap-6"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy && secondsLeft === 0) void submit();
        }}
      >
        {props.numeric ? (
          <CodeField label={props.label} value={value} onChange={setValue} />
        ) : (
          <TextField
            label={props.label}
            value={value}
            onChange={setValue}
            autoComplete="off"
            autoFocus
          />
        )}
        <Button type="submit" isDisabled={busy || secondsLeft > 0}>
          {t`Log in`}
        </Button>
      </form>
      <Button variant="plain" type="button" onPress={props.onSwitch}>
        {props.switchLabel}
      </Button>
    </EntryLayout>
  );
}

// The login of version 0.6.0 (web spec §7.1). The password, the codes, and the challenge live in
// the state of this page only.
export function LoginPage() {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const search: { return?: unknown } = useSearch({ strict: false });
  const target = safeTarget(search.return);
  const session = useQuery(AuthService.method.getSession);
  const beginPasskey = useMutation(AuthService.method.beginPasskey);
  const finishPasskey = useMutation(AuthService.method.finishPasskey);
  const loginPassword = useMutation(AuthService.method.loginPassword);
  const verifyCode = useMutation(AuthService.method.verifyCode);
  const recover = useMutation(AuthService.method.useRecoveryCode);
  const confirmAuthenticator = useMutation(AuthService.method.confirmAuthenticator);
  const [step, setStep] = useState<Step>({ name: "email" });
  const [email, setEmail] = useState("");
  const [problem, setProblem] = useState<Problem>();
  const [expired, setExpired] = useState(false);
  const [busy, setBusy] = useState(false);

  // The recovery codes show with a live session, so the page must not leave before the person
  // saved them.
  const hasSession = session.data?.session !== undefined;
  useEffect(() => {
    if (hasSession && step.name !== "codes") router.history.replace(target);
  }, [hasSession, step.name, router, target]);

  function arrive() {
    // The cached "no session" must not meet the guard of the next page.
    queryClient.removeQueries();
    router.history.replace(target);
  }

  function startAgain() {
    setStep({ name: "email" });
    setProblem(undefined);
    setExpired(true);
  }

  async function finishWith(picked: PickedPasskey) {
    try {
      await finishPasskey.mutateAsync(picked);
    } catch {
      setProblem({ kind: "failed" });
      setBusy(false);
      return;
    }
    arrive();
  }

  const autofill = usePasskeyAutofill({
    enabled: step.name === "email" && !busy,
    onPicked: (picked) => {
      setBusy(true);
      setProblem(undefined);
      void finishWith(picked);
    },
  });

  async function logInWithPasskey() {
    autofill.stop();
    setProblem(undefined);
    setBusy(true);
    try {
      const begun = await beginPasskey.mutateAsync({});
      const { credentialId, responseJson } = await getPasskey(begun.requestOptionsJson);
      await finishWith({ challengeId: begun.challengeId, credentialId, responseJson });
    } catch {
      // One message for every failure, so it names no cause (D-627).
      setProblem({ kind: "failed" });
      setBusy(false);
    }
  }

  if (step.name === "password") {
    return (
      <PasswordStep
        email={email}
        onExpired={startAgain}
        onOtherAddress={() => setStep({ name: "email" })}
        onSubmit={async (password) => {
          const { challengeId } = await loginPassword.mutateAsync({
            email: email.trim(),
            password,
          });
          setStep({ name: "code", challengeId });
        }}
      />
    );
  }
  if (step.name === "code") {
    return (
      <SecondFactorStep
        key="code"
        title={t`Enter your code`}
        label={t`Code`}
        numeric
        switchLabel={t`Use a recovery code`}
        onSwitch={() => setStep({ name: "recovery", challengeId: step.challengeId })}
        onExpired={startAgain}
        onSubmit={async (code) => {
          await verifyCode.mutateAsync({ challengeId: step.challengeId, code });
          arrive();
        }}
      />
    );
  }
  if (step.name === "recovery") {
    return (
      <SecondFactorStep
        key="recovery"
        title={t`Enter a recovery code`}
        label={t`Recovery code`}
        switchLabel={t`Use your authenticator app`}
        onSwitch={() => setStep({ name: "code", challengeId: step.challengeId })}
        onExpired={startAgain}
        onSubmit={async (recoveryCode) => {
          const added = await recover.mutateAsync({
            challengeId: step.challengeId,
            recoveryCode,
          });
          setStep({
            name: "authenticator",
            challengeId: step.challengeId,
            key: added.key,
            otpauthUri: added.otpauthUri,
          });
        }}
      />
    );
  }
  if (step.name === "authenticator") {
    return (
      <AuthenticatorStep
        otpauthUri={step.otpauthUri}
        authenticatorKey={step.key}
        onSubmit={async (code) => {
          try {
            const done = await confirmAuthenticator.mutateAsync({
              challengeId: step.challengeId,
              code,
            });
            setStep({ name: "codes", recoveryCodes: done.recoveryCodes });
          } catch (err) {
            const found = problemOf(err);
            if (found.kind === "newCode") {
              return t`This code is not valid. Enter the code that the app shows now.`;
            }
            if (found.kind === "expired") startAgain();
            else throw err;
          }
          return undefined;
        }}
      />
    );
  }
  if (step.name === "codes") {
    return <RecoveryCodes codes={step.recoveryCodes} onDone={arrive} />;
  }

  return (
    <EntryLayout title={t`Log in`}>
      {expired && <Alert tone="warning">{t`The login took too long. Start again.`}</Alert>}
      <ProblemAlert problem={problem} />
      {!passkeysSupported() && (
        <Alert>{t`This browser cannot use a passkey. Open this page in a current browser.`}</Alert>
      )}
      <form
        className="flex flex-col gap-6"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          // Continue makes no call, so a known and an unknown address look the same (D-685).
          if (email.trim() !== "") setStep({ name: "password" });
        }}
      >
        <TextField
          label={t`E-mail address`}
          type="email"
          autoComplete="email webauthn"
          autoFocus
          value={email}
          onChange={setEmail}
        />
        <div className="flex flex-col gap-3">
          <Button type="submit">{t`Continue`}</Button>
          {passkeysSupported() && (
            <Button
              variant="secondary"
              type="button"
              isDisabled={busy}
              onPress={() => void logInWithPasskey()}
            >
              {t`Use a passkey`}
            </Button>
          )}
        </div>
      </form>
    </EntryLayout>
  );
}
