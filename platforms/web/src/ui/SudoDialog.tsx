import { useLingui } from "@lingui/react/macro";
import { useState } from "react";
import { Alert } from "./Alert";
import { Button } from "./Button";
import { CodeField } from "./CodeField";
import { Dialog } from "./Dialog";

// Passkey or authenticator code only. No password and no recovery code (web spec §9h).
export function SudoDialog(props: {
  passkey: boolean;
  code: boolean;
  busy: boolean;
  failed: boolean;
  onPasskey: () => void;
  onCode: (code: string) => void;
  onCancel: () => void;
}) {
  const { t } = useLingui();
  const [code, setCode] = useState("");

  return (
    <Dialog title={t`Confirm it's you`} onClose={props.onCancel} dismissable={false}>
      {props.failed && <Alert>{t`That did not confirm you. Try again.`}</Alert>}
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (props.code) props.onCode(code);
        }}
      >
        {props.code && (
          <CodeField
            label={t`Authenticator code`}
            value={code}
            onChange={setCode}
            isDisabled={props.busy}
          />
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="plain" onPress={props.onCancel}>
            {t`Cancel`}
          </Button>
          {props.passkey && (
            <Button variant="secondary" isDisabled={props.busy} onPress={props.onPasskey}>
              {t`Use passkey`}
            </Button>
          )}
          {props.code && (
            <Button type="submit" isDisabled={props.busy}>
              {t`Confirm`}
            </Button>
          )}
        </div>
      </form>
    </Dialog>
  );
}
