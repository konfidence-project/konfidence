import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
  ScanError,
  type ScanState,
  ScanStatus,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";

// Times show in the time zone of the browser (web spec §9p).
const timeFormat = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit" });

type Tone = "queued" | "deploying" | "healthy" | "error" | "warning";

const pillTones: Record<Tone, string> = {
  queued: "bg-status-queued-bg text-status-queued-fg",
  deploying: "bg-status-deploying-bg text-status-deploying-fg",
  healthy: "bg-status-healthy-bg text-status-healthy-fg",
  error: "bg-status-error-bg text-status-error-fg",
  warning: "bg-status-warning-bg text-status-warning-fg",
};

const lineTones: Record<"error" | "warning", string> = {
  error: "text-status-error-fg",
  warning: "text-status-warning-fg",
};

const dotTones: Record<Tone, string> = {
  queued: "bg-status-queued-solid",
  deploying: "bg-status-deploying-solid",
  healthy: "bg-status-healthy-solid",
  error: "bg-status-error-solid",
  warning: "bg-status-warning-solid",
};

function clock(state: ScanState, field: "scannedAt" | "nextScanAt"): string {
  const stamp = state[field];
  return stamp ? timeFormat.format(timestampDate(stamp)) : "";
}

// True while the status is one that shows the cause line.
export function showsCause(state: ScanState | undefined): boolean {
  return state?.status === ScanStatus.FAILING || state?.status === ScanStatus.SLOWED;
}

// The pill of a repository, one per ScanStatus (web spec §9p).
export function ScanPill(props: { state: ScanState | undefined }) {
  const { t } = useLingui();
  const state = props.state;
  if (!state) return null;

  let tone: Tone;
  let label: string;
  switch (state.status) {
    case ScanStatus.SCANNING:
      tone = "deploying";
      label = t`scanning`;
      break;
    case ScanStatus.SCANNED: {
      tone = "healthy";
      const time = clock(state, "scannedAt");
      label = t`scanned ${time}`;
      break;
    }
    case ScanStatus.FAILING:
      tone = "error";
      label = t`scan failed`;
      break;
    case ScanStatus.SLOWED:
      tone = "warning";
      label = t`scans slowed`;
      break;
    default:
      tone = "queued";
      label = t`waiting for first scan`;
  }
  return (
    <span
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-compact-strong ${pillTones[tone]}`}
    >
      <span aria-hidden="true" className={`size-2 shrink-0 rounded-full ${dotTones[tone]}`} />
      {label}
    </span>
  );
}

// The text of scanner spec §10 for a ScanError, with its parameter.
export function useScanCause(state: ScanState): string {
  const { t } = useLingui();
  const param = state.errorParam;
  switch (state.error) {
    case ScanError.CREDENTIAL_REFUSED:
      return t`the credential cannot read the repository`;
    case ScanError.REPOSITORY_NOT_FOUND:
      return t`the repository does not exist, or the credential cannot see it`;
    case ScanError.NO_MATCHING_REF:
      return t`no branch or tag matches ${param}`;
    case ScanError.LIMIT_EXCEEDED:
      return t`the repository exceeds the limit ${param}`;
    case ScanError.UNSUPPORTED_PATH:
      return t`the path ${param} needs a feature that Konfidence does not support`;
    default:
      return t`the scan failed, and the log of the scanner names the cause`;
  }
}

// The line below a source in FAILING or SLOWED, in the tone of its pill.
export function ScanCauseLine(props: { state: ScanState | undefined; className?: string }) {
  const { t } = useLingui();
  const state = props.state;
  const cause = useScanCause(state ?? ({ error: ScanError.INTERNAL, errorParam: "" } as ScanState));
  if (!state || !showsCause(state)) return null;

  const failures = plural(state.failures, {
    one: "# failure in a row",
    other: "# failures in a row",
  });
  const next = clock(state, "nextScanAt");
  const tone = state.status === ScanStatus.FAILING ? "error" : "warning";
  // The causes of scanner spec §10 start in lower case; the line starts with a capital (D-1262).
  const line = t`${cause} · ${failures} · next scan ${next}`;
  return (
    <p className={`text-compact-regular ${lineTones[tone]} ${props.className ?? ""}`}>
      {line.charAt(0).toUpperCase() + line.slice(1)}
    </p>
  );
}
