import { useLingui } from "@lingui/react/macro";
import { Button } from "./Button";

export type MissingKind =
  | { kind: "member-outside" }
  | { kind: "member-inside"; organisation: string }
  | { kind: "superadmin" };

// The page of a path that does not exist or that the person may not see. Its text names no detail
// of an organisation the person does not belong to (web spec §6, D-047). The caller opens the
// target and shows breadcrumbs only for "member-inside".
export function MissingPage(props: MissingKind & { onGo: () => void }) {
  const { t } = useLingui();
  const button = {
    "member-outside": t`Go to your organisation`,
    "member-inside": t`Go to projects`,
    superadmin: t`Go to organisations`,
  }[props.kind];
  return (
    <section className="flex min-h-[275px] flex-col items-center justify-center rounded-lg border border-border-subtle bg-surface-default p-6 text-center">
      <div className="flex max-w-[440px] flex-col items-center gap-2">
        <h1 className="text-heading-h1 text-text-primary">{t`This page does not exist`}</h1>
        <p className="text-body-regular text-text-secondary">{t`Or you have no access to it.`}</p>
        {props.kind === "member-inside" && (
          <p className="text-body-regular text-text-secondary">
            {t`Ask an administrator of ${props.organisation}.`}
          </p>
        )}
      </div>
      <div className="mt-5">
        <Button onPress={props.onGo}>{button}</Button>
      </div>
    </section>
  );
}
