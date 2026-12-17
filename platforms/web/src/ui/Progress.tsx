import { ProgressBar } from "react-aria-components";

export function Progress(props: { label: string }) {
  return (
    <ProgressBar isIndeterminate aria-label={props.label} className="h-1 w-full">
      <div className="h-full overflow-hidden rounded-pill bg-surface-sunken">
        <div className="h-full w-1/3 animate-pulse rounded-pill bg-accent-primary" />
      </div>
    </ProgressBar>
  );
}
