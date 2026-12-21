import { useLingui } from "@lingui/react/macro";
import { Link } from "react-aria-components";
import { Icon } from "./Icon";

export type Step = {
  label: string;
  // Only a reached step has a link.
  href?: string;
  state: "done" | "current" | "upcoming";
};

// The sidebar of a wizard: a link back, the title, the state of the draft, and the steps.
export type StepsNavigation = {
  back: { label: string; href: string };
  title: string;
  status?: string;
  steps: Step[];
};

const focus =
  "focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-border-focus";

function Marker(props: { state: Step["state"]; number: number }) {
  if (props.state === "done") {
    return (
      <span
        aria-hidden="true"
        className="flex size-5 shrink-0 items-center justify-center rounded-full bg-status-healthy-bg text-status-healthy-fg"
      >
        <Icon name="check" className="size-3" />
      </span>
    );
  }
  return (
    <span
      className={`flex size-5 shrink-0 items-center justify-center rounded-full text-meta-strong ${
        props.state === "current"
          ? "bg-accent-primary text-text-on-accent"
          : "border border-border-default text-text-secondary"
      }`}
    >
      <span aria-hidden="true">{props.number}</span>
    </span>
  );
}

export function Steps(props: { navigation: StepsNavigation }) {
  const { t } = useLingui();
  const { back, title, status, steps } = props.navigation;
  return (
    <nav aria-label={t`Steps`} className="flex h-full flex-col gap-0.5 px-3 pt-2 pb-4">
      <Link
        href={back.href}
        className={`flex h-[34px] shrink-0 items-center gap-2 px-3 text-compact-regular text-text-link ${focus}`}
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 20 20"
          className="size-4 fill-none stroke-current stroke-[1.5]"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M16 10H4M9 5l-5 5 5 5" />
        </svg>
        {back.label}
      </Link>
      <div className="flex flex-col gap-0.5 px-3 pt-2 pb-3">
        <h2 className="text-heading-h3 text-text-primary">{title}</h2>
        {status === undefined ? null : (
          <p className="text-meta-regular text-text-secondary">{status}</p>
        )}
      </div>
      <ol className="flex flex-col gap-0.5">
        {steps.map((step, index) => {
          const row = `flex h-9 items-center gap-2.5 rounded-md px-3 ${
            step.state === "current"
              ? "bg-surface-selection text-compact-strong text-text-selection"
              : step.state === "done"
                ? "text-compact-regular font-normal! text-text-primary"
                : "text-compact-regular font-normal! text-text-secondary"
          }`;
          const content = (
            <>
              <Marker state={step.state} number={index + 1} />
              {step.label}
            </>
          );
          return (
            <li key={step.label}>
              {step.href === undefined ? (
                <span className={row}>{content}</span>
              ) : (
                <Link
                  href={step.href}
                  aria-label={step.label}
                  aria-current={step.state === "current" ? "step" : undefined}
                  className={`${row} ${focus}`}
                >
                  {content}
                </Link>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
