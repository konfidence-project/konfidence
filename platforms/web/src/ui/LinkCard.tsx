import { useLingui } from "@lingui/react/macro";
import { useEffect, useRef, useState } from "react";
import { Alert } from "./Alert";
import { Button } from "./Button";

const dateFormat = new Intl.DateTimeFormat("en-GB", { dateStyle: "long" });

// The card shows a link that only exists now, so it never stores it (plan 04, newLink.ts).
export function LinkCard(props: { title: string; expires: Date; url: string }) {
  const { t } = useLingui();
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);

  async function copy() {
    await navigator.clipboard.writeText(props.url);
    setCopied(true);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 2000);
  }

  return (
    <section className="flex max-w-[720px] flex-col gap-5 rounded-lg border border-border-subtle bg-surface-default p-6">
      <div className="flex flex-col gap-1">
        <h2 className="text-heading-h3 text-text-primary">{props.title}</h2>
        <p className="text-body-regular text-text-secondary">
          {t`It works once and expires on ${dateFormat.format(props.expires)}.`}
        </p>
      </div>
      <div className="flex flex-col gap-3 lg:flex-row lg:items-center">
        <code className="min-h-[39px] min-w-0 flex-1 rounded-sm bg-surface-sunken p-[11px] text-mono-meta break-all text-text-primary">
          {props.url}
        </code>
        <Button variant="secondary" onPress={() => void copy()}>
          {copied ? t`Copied` : t`Copy link`}
        </Button>
      </div>
      <Alert tone="warning">{t`You see this link only now. You can always create a new one.`}</Alert>
    </section>
  );
}
