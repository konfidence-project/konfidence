import { useLingui } from "@lingui/react/macro";
import { useState } from "react";
import { Alert } from "./Alert";
import { Button } from "./Button";
import { CodeField } from "./CodeField";
import { EntryLayout } from "./EntryLayout";
import { QrCode } from "./QrCode";

// The key in groups of 4 characters with one space between them, as an app shows it.
export function groupKey(key: string): string {
  return key.replace(/\s+/g, "").replace(/(.{4})(?=.)/g, "$1 ");
}

// Shared by the join with a password and the login with a recovery code (web spec §7.1, §9c).
// The caller keeps the key, so a wrong code leaves the same QR code on the page.
export function AuthenticatorStep(props: {
  otpauthUri: string;
  authenticatorKey: string;
  // Rejects when the call failed. A string result is the error for the code field.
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
      subtitle={t`Scan the QR code with your authenticator app, or type the key. Then enter the code that the app shows.`}
    >
      {failed && <Alert>{t`Something went wrong. Try again.`}</Alert>}
      <QrCode value={props.otpauthUri} />
      <p className="font-mono text-mono-meta break-words text-text-primary" translate="no">
        {groupKey(props.authenticatorKey)}
      </p>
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
