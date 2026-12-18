import { ConnectError } from "@connectrpc/connect";
import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { RetryInfoSchema } from "kden-api/google/rpc/error_details_pb";
import { useCallback, useEffect, useState } from "react";
import { Alert } from "../../ui/Alert";
import { reasonOf } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { PasswordField } from "../../ui/PasswordField";

// What a failed call of the login means for the page (web spec §7.1).
export type Problem =
  | { kind: "failed" }
  | { kind: "delayed"; waitMs: number }
  | { kind: "busy" }
  | { kind: "expired" }
  | { kind: "newCode" };

export function problemOf(err: unknown): Problem {
  switch (reasonOf(err)) {
    case "LOGIN_DELAYED": {
      const delay = ConnectError.from(err).findDetails(RetryInfoSchema)[0]?.retryDelay;
      return {
        kind: "delayed",
        waitMs: delay ? Number(delay.seconds) * 1000 + delay.nanos / 1e6 : 1000,
      };
    }
    case "LOGIN_BUSY":
      return { kind: "busy" };
    case "LOGIN_EXPIRED":
      return { kind: "expired" };
    case "NEW_AUTHENTICATOR_CODE_INVALID":
      return { kind: "newCode" };
    default:
      // One message for every other failure, so it names no cause (D-627).
      return { kind: "failed" };
  }
}

export function ProblemAlert(props: { problem: Problem | undefined; secondsLeft?: number }) {
  const { t } = useLingui();
  const problem = props.problem;
  if (problem === undefined) return null;
  if (problem.kind === "busy") return <Alert>{t`Too many logins right now. Try again.`}</Alert>;
  if (problem.kind === "delayed" && props.secondsLeft !== undefined) {
    if (props.secondsLeft <= 0) return null;
    const seconds = props.secondsLeft;
    return (
      <Alert>
        {t`${plural(seconds, {
          one: "Too many attempts. Try again in # second.",
          other: "Too many attempts. Try again in # seconds.",
        })}`}
      </Alert>
    );
  }
  return <Alert>{t`Login failed. Try again.`}</Alert>;
}

// Counts the seconds down to the end of a wait. The count follows the clock, so a slow timer
// never makes it drift.
function useSecondsLeft(wait: { from: number; until: number } | undefined): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (wait === undefined) return;
    const id = window.setInterval(() => setNow(Date.now()), 250);
    return () => window.clearInterval(id);
  }, [wait]);
  if (wait === undefined) return 0;
  return Math.max(0, Math.ceil((wait.until - Math.max(now, wait.from)) / 1000));
}

// The wait that a LOGIN_DELAYED answer imposes on a step. Call start() with every problem; it
// only begins a wait for a delayed one.
export function useLoginWait(): { secondsLeft: number; start: (problem: Problem) => void } {
  const [wait, setWait] = useState<{ from: number; until: number }>();
  const secondsLeft = useSecondsLeft(wait);
  const start = useCallback((problem: Problem) => {
    if (problem.kind !== "delayed") return;
    const from = Date.now();
    setWait({ from, until: from + problem.waitMs });
  }, []);
  return { secondsLeft, start };
}

export function PasswordStep(props: {
  email: string;
  // Rejects with the error of the call.
  onSubmit: (password: string) => Promise<void>;
  onExpired: () => void;
  onOtherAddress: () => void;
}) {
  const { t } = useLingui();
  const [password, setPassword] = useState("");
  const [problem, setProblem] = useState<Problem>();
  const [busy, setBusy] = useState(false);
  const { secondsLeft, start: startWait } = useLoginWait();

  async function submit() {
    setBusy(true);
    setProblem(undefined);
    try {
      await props.onSubmit(password);
    } catch (err) {
      const found = problemOf(err);
      if (found.kind === "expired") {
        props.onExpired();
        return;
      }
      startWait(found);
      setProblem(found);
      setPassword("");
    } finally {
      setBusy(false);
    }
  }

  return (
    <EntryLayout title={t`Log in`}>
      <ProblemAlert problem={problem} secondsLeft={secondsLeft} />
      {/* The button wraps below a long address, so the address never breaks inside a word. */}
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <p className="min-w-0 break-words text-body-strong text-text-primary">{props.email}</p>
        <Button variant="plain" type="button" onPress={props.onOtherAddress}>
          {t`Use another address`}
        </Button>
      </div>
      <form
        className="flex flex-col gap-6"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy && secondsLeft === 0) void submit();
        }}
      >
        <PasswordField
          label={t`Password`}
          value={password}
          onChange={setPassword}
          autoComplete="current-password"
        />
        <Button type="submit" isDisabled={busy || secondsLeft > 0}>
          {t`Log in`}
        </Button>
      </form>
    </EntryLayout>
  );
}
