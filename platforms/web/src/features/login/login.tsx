import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearch } from "@tanstack/react-router";
import { AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import { useEffect, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { getPasskey, passkeysSupported } from "../../ui/passkey";
import { TextField } from "../../ui/TextField";

const defaultTarget = "/admin/organisations";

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

// The login of version 0.5.0 knows the passkey only (web spec §7.1). The e-mail field and
// Continue wait for P4.
export function LoginPage() {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const search: { return?: unknown } = useSearch({ strict: false });
  const target = safeTarget(search.return);
  const session = useQuery(AuthService.method.getSession);
  const beginPasskey = useMutation(AuthService.method.beginPasskey);
  const finishPasskey = useMutation(AuthService.method.finishPasskey);
  const [email, setEmail] = useState("");
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);

  const hasSession = session.data?.session !== undefined;
  useEffect(() => {
    if (hasSession) router.history.replace(target);
  }, [hasSession, router, target]);

  async function logIn() {
    setFailed(false);
    setBusy(true);
    try {
      const begun = await beginPasskey.mutateAsync({});
      const { credentialId, responseJson } = await getPasskey(begun.requestOptionsJson);
      await finishPasskey.mutateAsync({
        challengeId: begun.challengeId,
        credentialId,
        responseJson,
      });
    } catch {
      // One message for every failure, so it names no cause (D-627).
      setFailed(true);
      setBusy(false);
      return;
    }
    // The cached "no session" must not meet the guard of the next page.
    queryClient.removeQueries();
    router.history.replace(target);
  }

  return (
    <EntryLayout title={t`Log in`}>
      {failed && <Alert>{t`Login failed. Try again.`}</Alert>}
      {!passkeysSupported() && (
        <Alert>{t`This browser cannot use a passkey. Open this page in a current browser.`}</Alert>
      )}
      <div className="flex flex-col gap-4">
        <TextField
          label={t`E-mail address`}
          type="email"
          autoComplete="email"
          autoFocus
          value={email}
          onChange={setEmail}
        />
        <Button type="button">{t`Continue`}</Button>
        {passkeysSupported() && (
          <Button variant="secondary" type="button" isDisabled={busy} onPress={() => void logIn()}>
            {t`Use a passkey`}
          </Button>
        )}
      </div>
    </EntryLayout>
  );
}
