import { useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import {
  LinkKind,
  MemberErrorReason,
  MemberService,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { Progress } from "../../ui/Progress";
import { NewLoginData, reasonIs } from "./passwordSteps";

function DeadReset() {
  const { t } = useLingui();
  return (
    <EntryLayout
      title={t`This reset link does not work`}
      subtitle={t`The link is wrong, used, or expired. Ask a superadmin for a new one.`}
    />
  );
}

// The reset of a member runs the steps of the invite without a name (web spec §9c). /reset reads
// the token (web spec §9a) and hands it here once its link is of the kind member reset.
export function MemberReset(props: { token: string; isCurrent: (sent: string) => boolean }) {
  const { t } = useLingui();
  const { token, isCurrent } = props;
  const link = useQuery(MemberService.method.checkLink, token === "" ? undefined : { token });
  const [invalid, setInvalid] = useState(false);

  if (token === "" || invalid) return <DeadReset />;
  if (link.error !== null) {
    if (reasonIs(link.error, MemberErrorReason.MEMBER_LINK_INVALID)) return <DeadReset />;
    return (
      <EntryLayout>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void link.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  if (link.isPending) {
    return (
      <EntryLayout>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }
  if (link.data.kind !== LinkKind.RESET) return <DeadReset />;
  const { email } = link.data;
  return (
    <NewLoginData
      key={token}
      token={token}
      isCurrent={isCurrent}
      email={email}
      title={t`Create a new login`}
      subtitle={t`For ${email}. Your old password, passkeys, and codes stop working.`}
      askName={false}
      destination="start"
      onInvalid={() => setInvalid(true)}
      onAccountExists={() => setInvalid(true)}
    />
  );
}
