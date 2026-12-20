import type { ReactNode } from "react";

// The white card of the wizard frames: an optional title with an action, and the content.
export function Card(props: { title?: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-4 rounded-lg border border-border-subtle bg-surface-default p-5">
      {props.title === undefined && props.action === undefined ? null : (
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-heading-h3 text-text-primary">{props.title}</h2>
          {props.action}
        </div>
      )}
      {props.children}
    </section>
  );
}
