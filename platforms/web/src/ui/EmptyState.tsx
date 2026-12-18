import type { ReactNode } from "react";

// An empty state sits on the canvas without a card (web spec §9j).
export function EmptyState(props: { title: string; text?: string; action?: ReactNode }) {
  return (
    <section className="flex min-h-[275px] flex-col items-center justify-center p-6 text-center">
      <div className="flex max-w-[440px] flex-col items-center gap-2">
        <h2 className="text-heading-h3 text-text-primary">{props.title}</h2>
        {props.text && <p className="text-body-regular text-text-secondary">{props.text}</p>}
      </div>
      {props.action && <div className="mt-5">{props.action}</div>}
    </section>
  );
}
