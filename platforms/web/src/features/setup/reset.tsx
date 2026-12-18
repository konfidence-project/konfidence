import { skipToken } from "@tanstack/react-query";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useNavigate } from "@tanstack/react-router";
import {
  LinkKind,
  SuperadminErrorReason,
  SuperadminService,
} from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { type ReactNode, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { createPasskey, passkeysSupported } from "../../ui/passkey";
import { Progress } from "../../ui/Progress";
import { reasonOf } from "../../ui/apiError";
import { useLinkToken } from "../../ui/linkToken";
import { DeadLink } from "./superadmin";

type Outcome = "idle" | "creating" | "passkey-failed" | "invalid-link" | "error";

function ResetForm(props: { token: string; email: string; isCurrent: (sent: string) => boolean }) {
  const { t } = useLingui();
  const navigate = useNavigate();
  const begin = useMutation(SuperadminService.method.beginReset);
  const finish = useMutation(SuperadminService.method.finishReset);
  const [outcome, setOutcome] = useState<Outcome>("idle");
  const { token, isCurrent } = props;

  async function reset() {
    setOutcome("creating");
    try {
      const begun = await begin.mutateAsync({ token });
      if (!isCurrent(token)) return;
      let responseJson: string;
      try {
        responseJson = await createPasskey(begun.creationOptionsJson);
      } catch {
        if (isCurrent(token)) setOutcome("passkey-failed");
        return;
      }
      await finish.mutateAsync({ token, responseJson });
      if (!isCurrent(token)) return;
      // The core has logged the person in (D-632).
      await navigate({ to: "/admin/organisations" });
    } catch (err) {
      if (!isCurrent(token)) return;
      const reason = reasonOf(err);
      if (reason === SuperadminErrorReason[SuperadminErrorReason.SUPERADMIN_LINK_INVALID]) {
        setOutcome("invalid-link");
      } else if (
        reason === SuperadminErrorReason[SuperadminErrorReason.SUPERADMIN_PASSKEY_INVALID]
      ) {
        setOutcome("passkey-failed");
      } else setOutcome("error");
    }
  }

  if (outcome === "invalid-link") return <DeadLink />;
  return (
    <EntryLayout title={t`Create a new passkey`} subtitle={t`For the superadmin ${props.email}.`}>
      {outcome === "passkey-failed" && <Alert>{t`The passkey was not created. Try again.`}</Alert>}
      {outcome === "error" && <Alert>{t`Something went wrong. Try again.`}</Alert>}
      {!passkeysSupported() && (
        <Alert>{t`This browser cannot create a passkey. Open the setup link in a current browser.`}</Alert>
      )}
      <Button
        isDisabled={outcome === "creating" || !passkeysSupported()}
        onPress={() => void reset()}
      >
        {t`Create passkey`}
      </Button>
    </EntryLayout>
  );
}

// A feature never imports another one, so the route hands in the reset of a member (web spec §9a).
export function ResetPage(props: {
  memberReset?: (token: string, isCurrent: (sent: string) => boolean) => ReactNode;
}) {
  const { t } = useLingui();
  const { token, isCurrent } = useLinkToken("/reset");
  const link = useQuery(SuperadminService.method.checkLink, token === "" ? skipToken : { token }, {
    retry: false,
  });

  if (token === "") return <DeadLink />;
  if (link.isPending) {
    return (
      <EntryLayout title={t`Create a new passkey`}>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }
  if (link.error !== null) {
    if (
      reasonOf(link.error) === SuperadminErrorReason[SuperadminErrorReason.SUPERADMIN_LINK_INVALID]
    ) {
      return <DeadLink />;
    }
    return (
      <EntryLayout title={t`Create a new passkey`}>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void link.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  if (link.data.kind === LinkKind.MEMBER_RESET && props.memberReset) {
    return <>{props.memberReset(token, isCurrent)}</>;
  }
  // A setup or invite link belongs to /setup (web spec §9a).
  if (link.data.kind !== LinkKind.RESET) return <DeadLink />;
  return <ResetForm key={token} token={token} email={link.data.email} isCurrent={isCurrent} />;
}
