import type { ReactNode } from "react";

// The 16 px icons of the Figma components "Icon/…" (web spec §5f). Add an icon here only after
// it exists in Figma. Each path keeps the stroke attributes of its Figma export.
const round = { strokeLinecap: "round", strokeLinejoin: "round" } as const;

const icons = {
  applications: (
    <>
      <path {...round} d="M8 1.8l5.5 3.1v6.2L8 14.2l-5.5-3.1V4.9L8 1.8z" />
      <path {...round} d="M2.5 4.9L8 8m0 0l5.5-3.1M8 8v6.2" />
    </>
  ),
  fleet: (
    <path
      {...round}
      d="M3 2h3a1 1 0 0 1 1 1v3a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM10 2h3a1 1 0 0 1 1 1v3a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM3 9h3a1 1 0 0 1 1 1v3a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1v-3a1 1 0 0 1 1-1zM10 9h3a1 1 0 0 1 1 1v3a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1v-3a1 1 0 0 1 1-1z"
    />
  ),
  server: <path d="M4.8 5h.4M4.8 11h.4M2.5 3h11v4h-11V3zm0 6h11v4h-11V9z" />,
  clusterGroup: (
    <>
      <path
        strokeWidth={1.25}
        d="M6.5 1.5h3a1 1 0 0 1 1 1v2a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1v-2a1 1 0 0 1 1-1zM2.5 10.5h3a1 1 0 0 1 1 1v2a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1v-2a1 1 0 0 1 1-1zM10.5 10.5h3a1 1 0 0 1 1 1v2a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1v-2a1 1 0 0 1 1-1z"
      />
      <path strokeWidth={1.25} strokeLinejoin="round" d="M8 5.5V8m-4 2.5V8h8v2.5" />
    </>
  ),
  chart: <path strokeLinejoin="round" d="M2.5 13.5h11M4.5 11V8M8 11V4m3.5 7V6.5" />,
  audit: <path {...round} d="M3 3h10M3 6.5h10M3 10h7m-7 3.5h5" />,
  settings: (
    <path
      {...round}
      d="M6.88 2h2.24l.32 1.6 1.28.72 1.52-.56 1.12 2-1.2 1.04v1.52l1.2 1.04-1.12 2-1.52-.56-1.28.72-.32 1.6H6.88l-.32-1.6-1.28-.72-1.52.56-1.12-2 1.2-1.04V7.6l-1.2-1.04 1.12-2 1.52.56 1.28-.72L6.88 2zM10 8a2 2 0 1 1-4 0 2 2 0 0 1 4 0z"
    />
  ),
  sliders: <path {...round} d="M2.4 4.8h11.2M2.4 11.2h11.2M5.6 3.2v3.2m4.8 3.2v3.2" />,
  people: (
    <path d="M1.8 13c.4-2.4 2.1-3.6 4.2-3.6s3.8 1.2 4.2 3.6m1.4-3.6c1.5.2 2.4 1.4 2.7 3.2M6 3a2.2 2.2 0 1 1 0 4.4A2.2 2.2 0 0 1 6 3zm5.2.8a1.8 1.8 0 1 1 0 3.6 1.8 1.8 0 0 1 0-3.6z" />
  ),
  idCard: (
    <path d="M9 6.6h3m-3 2.6h2.5m-7.6 1.4c.3-.8 1-1.3 1.9-1.3s1.6.5 1.9 1.3M2 3.5h12v9H2v-9zm3.8 2.2a1.3 1.3 0 1 1 0 2.6 1.3 1.3 0 0 1 0-2.6z" />
  ),
  branch: (
    <path
      strokeLinecap="round"
      d="M4.5 5a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3zm0 0v6m0 0a1.5 1.5 0 1 1 0 3 1.5 1.5 0 0 1 0-3zm0 0c4-2 7-2 7-5m0 0a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3z"
    />
  ),
  braces: (
    <path d="M6 2.5c-1.5 0-1.5 1-1.5 2.5v1.5c0 .9-.5 1.5-1.5 1.5 1 0 1.5.6 1.5 1.5V11c0 1.5 0 2.5 1.5 2.5m4-11c1.5 0 1.5 1 1.5 2.5v1.5c0 .9.5 1.5 1.5 1.5-1 0-1.5.6-1.5 1.5V11c0 1.5 0 2.5-1.5 2.5" />
  ),
  box: <path strokeLinecap="round" d="M2.5 5v6L8 14l5.5-3V5L8 2 2.5 5zm11 0L8 8m0 6V8M2.5 5L8 8" />,
  archive: <path d="M3.5 6v7h9V6m-6 2.5h3M2.5 3h11v3h-11V3z" />,
  key: (
    <path
      {...round}
      d="M8 7.84l-5.6 5.6v.96h2v-1.2h1.2V12h1.2l2.4-2.4M12.8 5.6a2.8 2.8 0 1 1-5.6 0 2.8 2.8 0 0 1 5.6 0z"
    />
  ),
  logIn: <path {...round} d="M9.6 2.4h3.2v11.2H9.6M6 10.8L8.8 8 6 5.2M8.8 8H2.4" />,
  logOut: <path {...round} d="M6.4 2.4H3.2v11.2h3.2M10 10.8L12.8 8 10 5.2M12.8 8H6" />,
  shield: (
    <path
      {...round}
      d="M6 8l1.44 1.44 2.72-2.88M8 2l4.8 1.76v3.68c0 3.04-2.08 5.28-4.8 6.56-2.72-1.28-4.8-3.52-4.8-6.56V3.76L8 2z"
    />
  ),
  webhook: (
    <path
      {...round}
      d="M6.8 9.2l2.4-2.4M5.76 7.04L4.24 8.56a2.26 2.26 0 0 0 3.2 3.2l1.52-1.52m1.28-1.28l1.52-1.52a2.26 2.26 0 0 0-3.2-3.2L7.04 5.76"
    />
  ),
  person: (
    <path
      {...round}
      d="M3.2 13.6C3.68 11.2 5.6 10 8 10s4.32 1.2 4.8 3.6M10.4 5.2a2.4 2.4 0 1 1-4.8 0 2.4 2.4 0 0 1 4.8 0z"
    />
  ),
  overview: (
    <path
      {...round}
      d="M2.4 2.4h4.8v4.8H2.4V2.4zm6.4 0h4.8v4.8H8.8V2.4zM2.4 8.8h4.8v4.8H2.4V8.8zm6.4 0h4.8v4.8H8.8V8.8z"
    />
  ),
  monitor: <path {...round} d="M5.6 13.6h4.8M8 10.8v2.8M2 3.2h12v7.6H2V3.2z" />,
  bell: <path {...round} d="M6.64 14h2.72M4 10.8V7.2a4 4 0 1 1 8 0v3.6l1.2 1.2H2.8L4 10.8z" />,
  organisations: (
    <path
      {...round}
      d="M8 5.6V8m-4 2.4V8h8v2.4M6 2.4h4v3.2H6V2.4zm-4 8h4v3.2H2v-3.2zm8 0h4v3.2h-4v-3.2z"
    />
  ),
  folder: <path strokeLinecap="round" d="M2 4h4.2l1.4 1.5H14v7H2V4z" />,
  approve: <path d="M5.4 8.2L7.2 10l3.6-3.8M8 2.2a5.8 5.8 0 1 1 0 11.6A5.8 5.8 0 0 1 8 2.2z" />,
  plus: <path strokeLinecap="round" d="M8 3.5v9M3.5 8h9" />,
  check: <path {...round} d="M3.5 8.5l3 3 6-7" />,
  share: (
    <path d="M5.3 8a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0zM14.3 3.5a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0zM14.3 12.5a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0zM5.2 7.2l5.6-3M5.2 8.8l5.6 3" />
  ),
  chevronDown: <path {...round} d="M4.5 6.5L8 10l3.5-3.5" />,
} satisfies Record<string, ReactNode>;

export type IconName = keyof typeof icons;

export function Icon(props: { name: IconName; className?: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      className={`shrink-0 fill-none stroke-current stroke-[1.4] ${props.className ?? "size-4"}`}
    >
      {icons[props.name]}
    </svg>
  );
}
