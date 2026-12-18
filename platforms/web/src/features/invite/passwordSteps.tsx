import { useMutation } from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import {
  BeginPasskeyRequestSchema,
  MemberErrorReason,
  MemberService,
} from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import { type ReactNode, useState } from "react";
import { Alert } from "../../ui/Alert";
import { invalidFields, reasonOf } from "../../ui/apiError";
import { Button } from "../../ui/Button";
import { CodeField } from "../../ui/CodeField";
import { EntryLayout } from "../../ui/EntryLayout";
import { createPasskey, passkeysSupported } from "../../ui/passkey";
import { PasswordField } from "../../ui/PasswordField";
import { QrCode } from "../../ui/QrCode";
import { RecoveryCodes } from "../../ui/RecoveryCodes";
import { TextField } from "../../ui/TextField";

export function reasonIs(err: unknown, reason: MemberErrorReason): boolean {
  return reasonOf(err) === MemberErrorReason[reason];
}

const minPassword = 15;
const maxPassword = 128;

// The key in groups of 4 characters with one space between them, as an app shows it (D-689).
function groupKey(key: string): string {
  return key.replace(/\s+/g, "").replace(/(.{4})(?=.)/g, "$1 ");
}

type Step =
  | { name: "choose" }
  | { name: "password"; expired: boolean }
  | { name: "authenticator"; key: string; otpauthUri: string }
  | { name: "codes"; codes: string[] };

// The steps that give a person new login data, shared by the invite and the member reset (web
// spec §9c). A reset asks for no name. The parent keys it by token, so a new link starts new
// steps. The password and the key live in the memory of this component only.
export function NewLoginData(props: {
  token: string;
  isCurrent: (sent: string) => boolean;
  email: string;
  title: string;
  subtitle: string;
  askName: boolean;
  warning?: ReactNode;
  // An invite opens the organisation of the new account, a reset opens "/" (web spec §9c).
  destination: "organisation" | "start";
  onInvalid: () => void;
  onAccountExists: () => void;
}) {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const beginPasskey = useMutation(MemberService.method.beginPasskey);
  const finishPasskey = useMutation(MemberService.method.finishPasskey);
  const beginPassword = useMutation(MemberService.method.beginPassword);
  const finishPassword = useMutation(MemberService.method.finishPassword);
  const listOrganisations = useMutation(MemberService.method.listMyOrganisations);
  const { token, isCurrent, onInvalid, onAccountExists } = props;
  const [step, setStep] = useState<Step>({ name: "choose" });
  const [name, setName] = useState("");
  const [nameError, setNameError] = useState<string>();
  const [password, setPassword] = useState("");
  const [passwordError, setPasswordError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [passkeyFailed, setPasskeyFailed] = useState(false);
  const [failed, setFailed] = useState(false);

  // Returns true when the error was a link or account state that the parent shows.
  function handedOver(err: unknown): boolean {
    if (!isCurrent(token)) return true;
    if (reasonIs(err, MemberErrorReason.MEMBER_LINK_INVALID)) {
      onInvalid();
      return true;
    }
    if (reasonIs(err, MemberErrorReason.MEMBER_ACCOUNT_EXISTS)) {
      onAccountExists();
      return true;
    }
    return false;
  }

  function nameIsValid(): boolean {
    const invalid =
      props.askName &&
      (name.trim() === "" || invalidFields(BeginPasskeyRequestSchema, { token, name }).has("name"));
    setNameError(invalid ? t`Enter a name of up to 100 characters.` : undefined);
    return !invalid;
  }

  // The core has logged the person in. The cached "no session" must not meet the guard of the
  // next page.
  async function open() {
    let target = "/";
    if (props.destination === "organisation") {
      try {
        // A new account holds exactly the organisation of its invite.
        const mine = await listOrganisations.mutateAsync({});
        if (mine.organisations[0] !== undefined) target = `/${mine.organisations[0].slug}`;
      } catch {
        // The start page finds the organisation as well.
      }
    }
    queryClient.removeQueries();
    router.history.replace(target);
  }

  async function createWithPasskey() {
    if (!nameIsValid()) return;
    setFailed(false);
    setPasskeyFailed(false);
    setBusy(true);
    try {
      const begun = await beginPasskey.mutateAsync({ token, name: props.askName ? name : "" });
      if (!isCurrent(token)) return;
      let responseJson: string;
      try {
        responseJson = await createPasskey(begun.creationOptionsJson);
      } catch {
        if (isCurrent(token)) setPasskeyFailed(true);
        return;
      }
      await finishPasskey.mutateAsync({ token, responseJson });
      if (!isCurrent(token)) return;
      await open();
    } catch (err) {
      if (handedOver(err)) return;
      if (reasonIs(err, MemberErrorReason.MEMBER_PASSKEY_INVALID)) setPasskeyFailed(true);
      else setFailed(true);
    } finally {
      setBusy(false);
    }
  }

  async function submitPassword() {
    const length = [...password.normalize("NFC")].length;
    if (length < minPassword) {
      setPasswordError(t`Use at least ${minPassword} characters.`);
      return;
    }
    if (length > maxPassword) {
      setPasswordError(t`Use at most ${maxPassword} characters.`);
      return;
    }
    setPasswordError(undefined);
    setFailed(false);
    setBusy(true);
    try {
      const begun = await beginPassword.mutateAsync({
        token,
        name: props.askName ? name : "",
        password,
      });
      if (!isCurrent(token)) return;
      setPassword("");
      setStep({ name: "authenticator", key: begun.key, otpauthUri: begun.otpauthUri });
    } catch (err) {
      if (handedOver(err)) return;
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }

  // Resolves to the error for the code field. A wrong code keeps the key on the page.
  async function submitCode(code: string): Promise<string | undefined> {
    if (!/^\d{6}$/.test(code))
      return t`This code is not valid. Enter the code that the app shows now.`;
    try {
      const finished = await finishPassword.mutateAsync({ token, code });
      if (isCurrent(token)) setStep({ name: "codes", codes: finished.recoveryCodes });
      return undefined;
    } catch (err) {
      if (reasonIs(err, MemberErrorReason.AUTHENTICATOR_CODE_INVALID)) {
        return t`This code is not valid. Enter the code that the app shows now.`;
      }
      if (reasonIs(err, MemberErrorReason.MEMBER_SETUP_EXPIRED)) {
        if (isCurrent(token)) setStep({ name: "password", expired: true });
        return undefined;
      }
      if (handedOver(err)) return undefined;
      throw err;
    }
  }

  if (step.name === "codes") {
    return <RecoveryCodes codes={step.codes} onDone={() => void open()} />;
  }
  if (step.name === "authenticator") {
    return (
      <AuthenticatorApp
        key={step.key}
        authenticatorKey={step.key}
        otpauthUri={step.otpauthUri}
        onSubmit={submitCode}
      />
    );
  }
  if (step.name === "password") {
    return (
      <EntryLayout
        title={t`Choose a password`}
        subtitle={t`At least 15 characters. Any characters count.`}
      >
        {step.expired && (
          <Alert>{t`The setup took too long and ended. Choose a password again.`}</Alert>
        )}
        {failed && <Alert>{t`Something went wrong. Try again.`}</Alert>}
        <form
          className="flex flex-col gap-6"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            void submitPassword();
          }}
        >
          <PasswordField
            label={t`Password`}
            autoComplete="new-password"
            value={password}
            onChange={(value) => {
              setPassword(value);
              setPasswordError(undefined);
            }}
            error={passwordError}
            isDisabled={busy}
          />
          <Button type="submit" isDisabled={busy}>
            {t`Continue`}
          </Button>
          <Button variant="plain" isDisabled={busy} onPress={() => setStep({ name: "choose" })}>
            {t`Back`}
          </Button>
        </form>
      </EntryLayout>
    );
  }

  const withPasskey = passkeysSupported();
  return (
    <EntryLayout title={props.title} subtitle={props.subtitle}>
      {props.warning}
      {passkeyFailed && <Alert>{t`The passkey was not created. Try again.`}</Alert>}
      {failed && <Alert>{t`Something went wrong. Try again.`}</Alert>}
      {props.askName && (
        <TextField
          label={t`Name`}
          autoComplete="name"
          value={name}
          onChange={(value) => {
            setName(value);
            setNameError(undefined);
          }}
          error={nameError}
          isDisabled={busy}
        />
      )}
      <div className="flex flex-col gap-3">
        {withPasskey && (
          <Button isDisabled={busy} onPress={() => void createWithPasskey()}>
            {t`Create passkey`}
          </Button>
        )}
        <Button
          variant={withPasskey ? "secondary" : "primary"}
          isDisabled={busy}
          onPress={() => {
            if (nameIsValid()) setStep({ name: "password", expired: false });
          }}
        >
          {t`Use a password instead`}
        </Button>
      </div>
    </EntryLayout>
  );
}

// The authenticator step names the key under the QR code, for a person who cannot scan it.
function AuthenticatorApp(props: {
  authenticatorKey: string;
  otpauthUri: string;
  onSubmit: (code: string) => Promise<string | undefined>;
}) {
  const { t } = useLingui();
  const [code, setCode] = useState("");
  const [fieldError, setFieldError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);

  async function submit() {
    setBusy(true);
    setFailed(false);
    try {
      setFieldError(await props.onSubmit(code));
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }

  return (
    <EntryLayout
      title={t`Add an authenticator app`}
      subtitle={t`Scan the code with the app, then enter the 6 digits it shows.`}
    >
      {failed && <Alert>{t`Something went wrong. Try again.`}</Alert>}
      <QrCode value={props.otpauthUri} />
      <div className="flex flex-col gap-1">
        <p className="text-compact-regular text-text-secondary">{t`Cannot scan it? Enter this key:`}</p>
        <p className="font-mono text-mono-meta break-words text-text-primary" translate="no">
          {groupKey(props.authenticatorKey)}
        </p>
      </div>
      <form
        className="flex flex-col gap-6"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <CodeField
          label={t`Code`}
          value={code}
          onChange={setCode}
          error={fieldError}
          isDisabled={busy}
        />
        <Button type="submit" isDisabled={busy}>
          {t`Continue`}
        </Button>
      </form>
    </EntryLayout>
  );
}
