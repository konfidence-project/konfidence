import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from "react";
import { isSudoRequired } from "./apiError";
import { getPasskey } from "./passkey";
import { SudoDialog } from "./SudoDialog";

export type SudoBegun = { requestOptionsJson: string; codeAllowed: boolean; challengeId: string };
export type SudoProof = { case: "passkey"; value: string } | { case: "code"; value: string };

// The person closed the dialog. The call that needed sudo mode did not run again.
export class SudoCancelledError extends Error {}

type Run = <T>(call: () => Promise<T>) => Promise<T>;

const SudoContext = createContext<Run | undefined>(undefined);

type Open = {
  begun: SudoBegun;
  done: () => void;
  cancel: () => void;
};

// The provider owns the one dialog. The session feature passes BeginSudo and FinishSudo as functions,
// because components of ui/ never call the API.
export function SudoProvider(props: {
  begin: () => Promise<SudoBegun>;
  finish: (challengeId: string, proof: SudoProof) => Promise<void>;
  children: ReactNode;
}) {
  const { begin, finish } = props;
  const [open, setOpen] = useState<Open>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  // Calls that meet SUDO_REQUIRED together share one dialog.
  const pending = useRef<Promise<void> | undefined>(undefined);

  const confirm = useCallback((): Promise<void> => {
    if (pending.current) return pending.current;
    const promise = (async () => {
      const begun = await begin();
      await new Promise<void>((resolve, reject) => {
        setFailed(false);
        setOpen({
          begun,
          done: () => resolve(),
          cancel: () => reject(new SudoCancelledError("sudo mode was not confirmed")),
        });
      });
    })().finally(() => {
      pending.current = undefined;
      setOpen(undefined);
      setBusy(false);
    });
    pending.current = promise;
    return promise;
  }, [begin]);

  const run = useCallback<Run>(
    async (call) => {
      try {
        return await call();
      } catch (err) {
        if (!isSudoRequired(err)) throw err;
      }
      await confirm();
      // The second SUDO_REQUIRED is the caller's error. The dialog asks once per call.
      return call();
    },
    [confirm],
  );

  async function submit(proof: () => Promise<SudoProof>) {
    if (!open) return;
    setBusy(true);
    setFailed(false);
    try {
      await finish(open.begun.challengeId, await proof());
      open.done();
    } catch {
      setFailed(true);
      setBusy(false);
    }
  }

  return (
    <SudoContext.Provider value={run}>
      {props.children}
      {open && (
        <SudoDialog
          passkey={open.begun.requestOptionsJson !== ""}
          code={open.begun.codeAllowed}
          busy={busy}
          failed={failed}
          onCancel={open.cancel}
          onCode={(code) => void submit(async () => ({ case: "code", value: code }))}
          onPasskey={() =>
            void submit(async () => ({
              case: "passkey",
              value: (await getPasskey(open.begun.requestOptionsJson)).responseJson,
            }))
          }
        />
      )}
    </SudoContext.Provider>
  );
}

// Returns a function that runs a call, and after SUDO_REQUIRED confirms the person and runs it once more.
export function useSudo(): Run {
  const run = useContext(SudoContext);
  if (!run) throw new Error("useSudo needs a SudoProvider above it");
  return run;
}
