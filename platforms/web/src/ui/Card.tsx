import type { ReactNode } from "react";

// The white card of the wizard frames: an optional title with a subtitle and an action, and the
// content. The subtitle sits under the title, or beside it with `inlineSubtitle`.
export function Card(props: {
  title?: string;
  subtitle?: string;
  inlineSubtitle?: boolean;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex min-w-0 flex-col gap-4 rounded-lg border border-border-subtle bg-surface-default p-5">
      {props.title === undefined && props.action === undefined ? null : (
        <div className="flex items-center justify-between gap-3">
          <div
            className={`flex min-w-0 gap-x-3 ${props.inlineSubtitle ? "flex-wrap items-baseline" : "flex-col gap-y-0.5"}`}
          >
            <h2 className="text-body-strong text-text-primary">{props.title}</h2>
            {props.subtitle === undefined ? null : (
              <p className="text-compact-regular text-text-secondary">{props.subtitle}</p>
            )}
          </div>
          {props.action}
        </div>
      )}
      {props.children}
    </section>
  );
}
