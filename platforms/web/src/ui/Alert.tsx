import type { ReactNode } from "react";

export function Alert(props: { children: ReactNode }) {
  return (
    <div role="alert" className="rounded border border-red-300 bg-red-50 p-3 text-red-900">
      {props.children}
    </div>
  );
}
