import { useMutation } from "@connectrpc/connect-query";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { useCallback, useEffect, useRef } from "react";
import { conditionalPasskeysSupported, getPasskey } from "../../ui/passkey";

// The issuer lets a challenge live 5 minutes (issuer spec §5.2). One minute of margin keeps a
// pick near the end from meeting a dead challenge.
const renewAfterMs = 4 * 60 * 1000;

export type PickedPasskey = {
  challengeId: string;
  credentialId: Uint8Array;
  responseJson: string;
};

// The passkey autofill of the e-mail field (web spec §7.1). While enabled, it holds one waiting
// request of the browser. It renews the challenge every 4 minutes of a visible tab, and at once
// when a tab turns visible again, because a timer of a hidden tab may have missed its time.
// An ended request shows no error. stop() ends the request at once, before the button starts its own.
export function usePasskeyAutofill(props: {
  enabled: boolean;
  onPicked: (picked: PickedPasskey) => void;
}): { stop: () => void } {
  const begin = useMutation(AuthService.method.beginPasskey);
  const beginRef = useRef(begin.mutateAsync);
  const onPickedRef = useRef(props.onPicked);
  // The effect below must not restart when these change, so it reads them through refs.
  useEffect(() => {
    beginRef.current = begin.mutateAsync;
    onPickedRef.current = props.onPicked;
  });
  const controller = useRef<AbortController | undefined>(undefined);

  useEffect(() => {
    if (!props.enabled) return;
    let timer: number | undefined;
    let disposed = false;

    function scheduleRenewal() {
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        if (document.visibilityState === "visible") void wait();
      }, renewAfterMs);
    }

    async function wait() {
      controller.current?.abort();
      window.clearTimeout(timer);
      const own = new AbortController();
      controller.current = own;
      try {
        if (!(await conditionalPasskeysSupported())) return;
        const begun = await beginRef.current({});
        if (disposed || own.signal.aborted) return;
        scheduleRenewal();
        const picked = await getPasskey(begun.requestOptionsJson, {
          conditional: true,
          signal: own.signal,
        });
        window.clearTimeout(timer);
        if (!disposed) onPickedRef.current({ challengeId: begun.challengeId, ...picked });
      } catch {
        // An ended request and a failed begin both leave the button as the way in. A failed begin
        // must not end the autofill for good, so it tries again at the next renewal. A request
        // that this call itself ended has a successor that holds the timer.
        if (!disposed && !own.signal.aborted) scheduleRenewal();
      }
    }

    function onVisibility() {
      if (document.visibilityState === "visible") void wait();
    }

    document.addEventListener("visibilitychange", onVisibility);
    void wait();
    return () => {
      disposed = true;
      document.removeEventListener("visibilitychange", onVisibility);
      window.clearTimeout(timer);
      controller.current?.abort();
    };
  }, [props.enabled]);

  const stop = useCallback(() => {
    controller.current?.abort();
  }, []);
  return { stop };
}
