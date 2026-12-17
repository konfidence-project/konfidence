import { skipToken } from "@tanstack/react-query";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useNavigate } from "@tanstack/react-router";
import {
  BeginSetupRequestSchema,
  SetupErrorReason,
  SetupPhase,
  SetupService,
} from "kden-api/konfidence/setup/v1alpha1/setup_service_pb";
import {
  BeginSuperadminRequestSchema,
  LinkKind,
  SuperadminErrorReason,
  SuperadminService,
} from "kden-api/konfidence/superadmin/v1alpha1/superadmin_service_pb";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { EntryLayout } from "../../ui/EntryLayout";
import { Progress } from "../../ui/Progress";
import { isNotFound, reasonOf, useLinkToken } from "./superadmin";
import { AccountForm, DeadLink } from "./superadmin";

function SetUp() {
  const { t } = useLingui();
  const navigate = useNavigate();
  return (
    <EntryLayout title={t`Konfidence is set up`}>
      <p className="text-body-regular text-text-primary">{t`Log in to continue.`}</p>
      <Button onPress={() => void navigate({ to: "/login" })}>{t`Log in`}</Button>
    </EntryLayout>
  );
}

function InvalidSetupLink() {
  const { t } = useLingui();
  return (
    <EntryLayout title={t`This setup link does not work`}>
      <p className="text-body-regular text-text-primary">{t`The link is wrong, used, or expired.`}</p>
      <p className="text-body-regular text-text-primary">{t`Run konfidence superadmin invite on the server to print a new setup link.`}</p>
    </EntryLayout>
  );
}

function SetupForm(props: { token: string; isCurrent: (sent: string) => boolean }) {
  const { t } = useLingui();
  const begin = useMutation(SetupService.method.beginSetup);
  const finish = useMutation(SetupService.method.finishSetup);
  return (
    <AccountForm
      token={props.token}
      isCurrent={props.isCurrent}
      subtitle={t`Create the first superadmin with a passkey.`}
      schema={BeginSetupRequestSchema}
      reasons={{
        linkInvalid: SetupErrorReason[SetupErrorReason.SETUP_LINK_INVALID],
        passkeyInvalid: SetupErrorReason[SetupErrorReason.SETUP_PASSKEY_INVALID],
      }}
      invalidLink={<InvalidSetupLink />}
      closed={<SetUp />}
      begin={async (name, email) =>
        (await begin.mutateAsync({ token: props.token, name, email })).creationOptionsJson
      }
      finish={(responseJson) => finish.mutateAsync({ token: props.token, responseJson })}
    />
  );
}

function SuperadminForm(props: { token: string; isCurrent: (sent: string) => boolean }) {
  const { t } = useLingui();
  const begin = useMutation(SuperadminService.method.beginSuperadmin);
  const finish = useMutation(SuperadminService.method.finishSuperadmin);
  return (
    <AccountForm
      token={props.token}
      isCurrent={props.isCurrent}
      subtitle={t`Create your superadmin account with a passkey.`}
      schema={BeginSuperadminRequestSchema}
      reasons={{
        linkInvalid: SuperadminErrorReason[SuperadminErrorReason.SUPERADMIN_LINK_INVALID],
        passkeyInvalid: SuperadminErrorReason[SuperadminErrorReason.SUPERADMIN_PASSKEY_INVALID],
      }}
      invalidLink={<DeadLink />}
      closed={<SetUp />}
      begin={async (name, email) =>
        (await begin.mutateAsync({ token: props.token, name, email })).creationOptionsJson
      }
      finish={(responseJson) => finish.mutateAsync({ token: props.token, responseJson })}
    />
  );
}

// After the setup, the link of a further superadmin opens the same page (web spec §9a).
function AfterSetup(props: { token: string; isCurrent: (sent: string) => boolean }) {
  const { t } = useLingui();
  const link = useQuery(
    SuperadminService.method.checkLink,
    props.token === "" ? skipToken : { token: props.token },
    { retry: false },
  );
  if (props.token === "") return <SetUp />;
  if (link.isPending) {
    return (
      <EntryLayout title={t`Set up Konfidence`}>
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
      <EntryLayout title={t`Set up Konfidence`}>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void link.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  if (link.data.kind === LinkKind.SETUP) return <SetUp />;
  if (link.data.kind === LinkKind.SUPERADMIN) {
    return <SuperadminForm key={props.token} token={props.token} isCurrent={props.isCurrent} />;
  }
  return <DeadLink />;
}

export function SetupPage() {
  const { t } = useLingui();
  const { token, isCurrent } = useLinkToken("/setup");
  const state = useQuery(SetupService.method.getSetupState);

  if (state.isPending) {
    return (
      <EntryLayout title={t`Set up Konfidence`}>
        <Progress label={t`Loading`} />
      </EntryLayout>
    );
  }
  if (state.error !== null) {
    // not_found on any call means the installation is set up (setup spec §6).
    if (isNotFound(state.error)) return <AfterSetup token={token} isCurrent={isCurrent} />;
    return (
      <EntryLayout title={t`Set up Konfidence`}>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void state.refetch()}>{t`Try again`}</Button>
      </EntryLayout>
    );
  }
  if (state.data.setupState?.phase !== SetupPhase.REQUIRED) {
    return <AfterSetup token={token} isCurrent={isCurrent} />;
  }
  if (token === "") {
    return (
      <EntryLayout title={t`A setup link is needed`}>
        <p className="text-body-regular text-text-primary">{t`Run konfidence superadmin invite on the server to print a new setup link.`}</p>
      </EntryLayout>
    );
  }
  return <SetupForm key={token} token={token} isCurrent={isCurrent} />;
}
