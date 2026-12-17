import type { ReactNode } from "react";

const tones = {
  error: "bg-status-error-bg text-status-error-fg",
  warning: "bg-status-warning-bg text-status-warning-fg",
};

export function Alert(props: { children: ReactNode; tone?: "error" | "warning" }) {
  return (
    <div
      role="alert"
      className={`rounded-md p-3 text-body-regular ${tones[props.tone ?? "error"]}`}
    >
      {props.children}
    </div>
  );
}
