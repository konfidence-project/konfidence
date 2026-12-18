import { useLingui } from "@lingui/react/macro";
import { useEffect, useRef, useState } from "react";
import { Button } from "./Button";
import { EntryLayout } from "./EntryLayout";

// The last step of a join and of a login with a recovery code. The codes show once (web spec §9c).
export function RecoveryCodes(props: { codes: string[]; onDone: () => void }) {
  const { t } = useLingui();
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  async function copy() {
    await navigator.clipboard.writeText(props.codes.join("\n"));
    setCopied(true);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 2000);
  }

  return (
    <EntryLayout
      title={t`Save your recovery codes`}
      subtitle={t`Each code logs you in once if you lose your authenticator app. You see them only now.`}
    >
      <ul className="grid grid-cols-2 gap-2 rounded-md bg-surface-sunken p-3 font-mono text-mono-meta text-text-primary">
        {props.codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ul>
      <div className="flex flex-col gap-3">
        <Button onPress={props.onDone}>{t`I saved the codes`}</Button>
        <Button variant="secondary" onPress={() => void copy()}>
          {copied ? t`Copied` : t`Copy codes`}
        </Button>
      </div>
    </EntryLayout>
  );
}
