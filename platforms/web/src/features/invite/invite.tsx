import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { AccountKind, AuthService } from "kden-api/konfidence/auth/v1alpha1/auth_service_pb";
import {
  LinkKind,
  MemberErrorReason,
  MemberService,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { useLinkToken } from "../../ui/linkToken";
import { Progress } from "../../ui/Progress";
import { NewLoginData, reasonIs } from "./passwordSteps";
import { setPendingInvite, takePendingInvite } from "./pendingInvite";

function DeadInvite() {
  const { t } = useLingui();
  return (
    <EntryLayout
      title={t`This invite link does not work`}
      subtitle={t`The link is wrong, used, or expired. Ask the person who invited you for a new one.`}
    />
  );
}

// /invite joins a person to an organisation (web spec §9c). The token comes from the fragment, or
// from the memory of this tab when the person returns from the login that "Log in to join" opened.
export function InvitePage() {
  const { token: fragmentToken } = useLinkToken("/invite");
  // The initialiser takes the token once. A reload finds nothing to take.
  const [carried] = useState(takePendingInvite);
  const token = fragmentToken || carried;
  const latest = useRef(token);
  useEffect(() => {
    latest.current = token;
  }, [token]);
  const isCurrent = useCallback((sent: string) => latest.current === sent, []);

  if (token === "") return <DeadInvite />;
  return <Invite key={token} token={token} isCurrent={isCurrent} />;
}

function Invite(props: { token: string; isCurrent: (sent: string) => boolean }) {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const { token, isCurrent } = props;
  const link = useQuery(MemberService.method.checkLink, { token });
  const session = useQuery(AuthService.method.getSession, undefined, {
    enabled: link.data !== undefined,
  });
  const join = useMutation(MemberService.method.joinOrganisation);
  const logout = useMutation(AuthService.method.logout);
  const [invalid, setInvalid] = useState(false);
  const [accountExists, setAccountExists] = useState(false);
  const [mismatch, setMismatch] = useState(false);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);

  if (
    invalid ||
    (link.error !== null && reasonIs(link.error, MemberErrorReason.MEMBER_LINK_INVALID))
  ) {
    return <DeadInvite />;
  }
  if (link.error !== null) {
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
  // A reset link belongs to /reset.
  if (link.data.kind !== LinkKind.INVITE) return <DeadInvite />;

  const sessionEnded = session.error?.code === Code.Unauthenticated;
  if (session.error !== null && !sessionEnded) {
    return (
      <EntryLayout>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void session.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  if (session.isPending) {
    return (
      <EntryLayout>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }

  const { email, organisationName } = link.data;
  const person = session.data?.session;
  const title = t`Join ${organisationName}`;
  const ofThatAddress = person !== undefined && person.email.toLowerCase() === email.toLowerCase();

  async function logInToJoin() {
    setBusy(true);
    try {
      if (person !== undefined && !ofThatAddress) {
        try {
          await logout.mutateAsync({});
        } catch {
          // The login shows whether the session is still alive.
        }
      }
      setPendingInvite(token);
      // A cached session must not send the login page back to the invite at once.
      queryClient.removeQueries();
      router.history.push(`/login?return=${encodeURIComponent("/invite")}`);
    } finally {
      setBusy(false);
    }
  }

  async function joinNow() {
    setFailed(false);
    setBusy(true);
    try {
      const joined = await join.mutateAsync({ token });
      if (!isCurrent(token)) return;
      router.history.replace(`/${joined.organisation?.slug ?? ""}`);
    } catch (err) {
      if (!isCurrent(token)) return;
      // The session ended during the invite: the person logs in and returns to it (web spec §7).
      if (ConnectError.from(err).code === Code.Unauthenticated) {
        await logInToJoin();
        return;
      }
      if (reasonIs(err, MemberErrorReason.MEMBER_LINK_INVALID)) setInvalid(true);
      else if (reasonIs(err, MemberErrorReason.MEMBER_ACCOUNT_MISMATCH)) setMismatch(true);
      else setFailed(true);
    } finally {
      setBusy(false);
    }
  }

  if (link.data.accountExists || accountExists) {
    if (ofThatAddress && !mismatch) {
      return (
        <EntryLayout title={title} subtitle={t`You join as ${email}.`}>
          {failed && <Alert>{t`Something went wrong. Try again.`}</Alert>}
          <Button isDisabled={busy} onPress={() => void joinNow()}>
            {t`Join`}
          </Button>
        </EntryLayout>
      );
    }
    const wrongAccount = person !== undefined || mismatch;
    return (
      <EntryLayout
        title={title}
        subtitle={
          wrongAccount
            ? t`This invite is for ${email}. Log in with that address to join.`
            : t`${email} already has an account.`
        }
      >
        <Button isDisabled={busy} onPress={() => void logInToJoin()}>
          {t`Log in to join`}
        </Button>
      </EntryLayout>
    );
  }

  const warning =
    person === undefined ? undefined : (
      <Alert tone="warning">
        {person.accountKind === AccountKind.SUPERADMIN
          ? t`You are logged in as a superadmin. Joining ends that session in this browser.`
          : t`You are logged in as ${person.email}. Joining ends that session in this browser.`}
      </Alert>
    );
  return (
    <NewLoginData
      token={token}
      isCurrent={isCurrent}
      email={email}
      title={title}
      subtitle={t`You become its administrator and log in with ${email}.`}
      askName
      warning={warning}
      destination="organisation"
      onInvalid={() => setInvalid(true)}
      onAccountExists={() => setAccountExists(true)}
    />
  );
}
