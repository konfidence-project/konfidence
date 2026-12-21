import { plural } from "@lingui/core/macro";
import { useLingui } from "@lingui/react/macro";
import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { layoutRings, ringHeight, ringWidth, type Placed } from "./ringLayout";

export type Ring = { name: string; landscapes: number; after: string[] };

type Props = {
  rings: Ring[];
  selected?: string;
  // Without it a ring is no button (the overview shows the graph read-only).
  onSelect?: (name: string) => void;
  // Draws the graph on the card itself, without the filled canvas (the overview, frame AT2).
  plain?: boolean;
};

const zooms = [50, 75, 100, 125, 150];
const narrow = "(max-width: 639px)";
const arrowStep = 48;

function useNarrow(): boolean {
  const [value, setValue] = useState(() => matchesNarrow());
  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const query = window.matchMedia(narrow);
    const update = () => setValue(query.matches);
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);
  return value;
}

function matchesNarrow(): boolean {
  return typeof window.matchMedia === "function" && window.matchMedia(narrow).matches;
}

function useWidth(target: RefObject<HTMLElement | null>): number | undefined {
  const [width, setWidth] = useState<number>();
  useEffect(() => {
    const el = target.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => setWidth(el.clientWidth));
    observer.observe(el);
    return () => observer.disconnect();
  }, [target]);
  return width;
}

function edgePath(a: Placed, b: Placed): string {
  const x1 = a.x + ringWidth;
  const y1 = a.y + ringHeight / 2;
  const x2 = b.x;
  const y2 = b.y + ringHeight / 2;
  const mid = (x1 + x2) / 2;
  return `M${x1} ${y1}C${mid} ${y1} ${mid} ${y2} ${x2 - 2} ${y2}`;
}

export function RingGraph(props: Props) {
  const { t } = useLingui();
  const isNarrow = useNarrow();
  const layout = layoutRings(props.rings);
  const byName = new Map(props.rings.map((r) => [r.name, r]));

  function label(name: string): string {
    const ring = byName.get(name);
    if (!ring) return name;
    const count = plural(ring.landscapes, { one: "# landscape", other: "# landscapes" });
    const after = ring.after.filter((a) => byName.has(a));
    const order =
      after.length === 0
        ? t`deploys first`
        : t`deploys after ${new Intl.ListFormat("en", { type: "conjunction" }).format(after)}`;
    return t`${ring.name}, ${count}, never used, ${order}`;
  }

  if (isNarrow) {
    return (
      <ol className="flex flex-col gap-2">
        {layout.rings.map((p) => (
          <li key={p.name}>
            <Entry {...props} name={p.name} label={label(p.name)}>
              <span className="text-body-strong text-text-primary">{p.name}</span>
              <span className="text-body-regular text-text-secondary">
                {countOf(byName.get(p.name))} · {t`never used`}
              </span>
              <span className="text-body-regular text-text-secondary">
                {detailOf(byName.get(p.name))}
              </span>
            </Entry>
          </li>
        ))}
      </ol>
    );
  }
  return <Drawing {...props} layout={layout} label={label} />;

  function countOf(ring: Ring | undefined): string {
    return plural(ring?.landscapes ?? 0, { one: "# landscape", other: "# landscapes" });
  }

  function detailOf(ring: Ring | undefined): string {
    const after = (ring?.after ?? []).filter((a) => byName.has(a));
    return after.length ? t`Deploys after ${after.join(", ")}` : t`Deploys first`;
  }
}

function Entry(props: Props & { name: string; label: string; children: ReactNode }) {
  const { t } = useLingui();
  const body = props.children;
  const cls = `flex h-full w-full flex-col gap-0.5 rounded-md border bg-surface-default p-3 text-left ${
    props.selected === props.name
      ? "border-2 border-solid border-accent-primary"
      : "border-dashed border-border-default"
  }`;
  if (!props.onSelect) {
    return (
      <div role="group" aria-label={props.label} className={cls}>
        {body}
      </div>
    );
  }
  const onSelect = props.onSelect;
  return (
    <button
      type="button"
      aria-label={props.label}
      aria-pressed={props.selected === props.name}
      title={t`Select ring`}
      className={`${cls} focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus`}
      onClick={() => onSelect(props.name)}
    >
      {body}
    </button>
  );
}

function Drawing(
  props: Props & { layout: ReturnType<typeof layoutRings>; label: (n: string) => string },
) {
  const { t } = useLingui();
  const { layout } = props;
  const scroller = useRef<HTMLDivElement>(null);
  const drag = useRef<{ x: number; left: number } | null>(null);
  const [zoom, setZoom] = useState(100);
  const available = useWidth(scroller);
  const overflows = available !== undefined && layout.width > available;
  const scale = (overflows ? zoom : 100) / 100;
  const placed = new Map(layout.rings.map((p) => [p.name, p]));
  const counts = new Map(props.rings.map((r) => [r.name, r.landscapes]));

  function fit() {
    if (available === undefined || layout.width === 0) return;
    const wanted = (available / layout.width) * 100;
    setZoom(zooms.filter((z) => z <= wanted).at(-1) ?? zooms[0]!);
    if (scroller.current) scroller.current.scrollLeft = 0;
  }

  function onKey(e: KeyboardEvent<HTMLDivElement>) {
    const el = e.currentTarget;
    if (e.target !== el) return;
    const move = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[
      e.key
    ];
    if (!move) return;
    e.preventDefault();
    el.scrollLeft += move[0]! * arrowStep;
    el.scrollTop += move[1]! * arrowStep;
  }

  function onDown(e: PointerEvent<HTMLDivElement>) {
    if (e.button !== 0) return;
    drag.current = { x: e.clientX, left: e.currentTarget.scrollLeft };
  }
  function onMove(e: PointerEvent<HTMLDivElement>) {
    if (drag.current) e.currentTarget.scrollLeft = drag.current.left - (e.clientX - drag.current.x);
  }
  function onUp() {
    drag.current = null;
  }

  const step = (delta: number) => {
    const i = zooms.indexOf(zoom) + delta;
    setZoom(zooms[Math.min(zooms.length - 1, Math.max(0, i))]!);
  };

  return (
    <div className="flex flex-col gap-2">
      {overflows && (
        <div
          role="group"
          aria-label={t`Zoom`}
          className="flex items-center gap-2 self-end rounded-md bg-surface-sunken px-2 py-1 text-compact-strong"
        >
          <button
            type="button"
            aria-label={t`Zoom out`}
            disabled={zoom <= zooms[0]!}
            onClick={() => step(-1)}
          >
            -
          </button>
          <span aria-live="polite">{zoom} %</span>
          <button
            type="button"
            aria-label={t`Zoom in`}
            disabled={zoom >= zooms.at(-1)!}
            onClick={() => step(1)}
          >
            +
          </button>
          <button type="button" onClick={fit}>
            {t`Fit`}
          </button>
        </div>
      )}
      <div className={props.plain ? "" : "rounded-md bg-surface-subtle p-4"}>
        <div
          ref={scroller}
          tabIndex={overflows ? 0 : undefined}
          role={overflows ? "region" : undefined}
          aria-label={overflows ? t`Rollout graph` : undefined}
          className="overflow-x-auto overflow-y-hidden focus-visible:outline-2 focus-visible:outline-border-focus"
          onKeyDown={onKey}
          onPointerDown={onDown}
          onPointerMove={onMove}
          onPointerUp={onUp}
          onPointerCancel={onUp}
        >
          <div
            className="relative"
            style={{ width: layout.width * scale, height: layout.height * scale }}
          >
            <div
              className="relative origin-top-left"
              style={{ width: layout.width, height: layout.height, transform: `scale(${scale})` }}
            >
              <svg
                aria-hidden="true"
                width={layout.width}
                height={layout.height}
                className="absolute inset-0 text-border-default"
              >
                <defs>
                  <marker
                    id="ring-arrow"
                    viewBox="0 0 8 8"
                    refX="7"
                    refY="4"
                    markerWidth="8"
                    markerHeight="8"
                    orient="auto"
                  >
                    <path
                      d="M1 1l6 3-6 3"
                      fill="none"
                      stroke="currentColor"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </marker>
                </defs>
                {layout.edges.map((e) => {
                  const from = placed.get(e.from);
                  const to = placed.get(e.to);
                  if (!from || !to) return null;
                  return (
                    <path
                      key={`${e.from}>${e.to}`}
                      d={edgePath(from, to)}
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={1.25}
                      markerEnd="url(#ring-arrow)"
                    />
                  );
                })}
              </svg>
              {layout.rings.map((p) => (
                <div
                  key={p.name}
                  className="absolute"
                  style={{ left: p.x, top: p.y, width: ringWidth, height: ringHeight }}
                >
                  <Entry {...props} name={p.name} label={props.label(p.name)}>
                    <span className="flex items-center gap-2">
                      <span
                        aria-hidden="true"
                        className="size-2 shrink-0 rounded-full bg-status-queued-solid"
                      />
                      <span className="min-w-0 flex-1 truncate text-body-strong text-text-primary">
                        {p.name}
                      </span>
                      <span aria-hidden="true" className="text-meta-regular text-text-secondary">
                        –
                      </span>
                    </span>
                    <span className="text-body-regular text-text-secondary">
                      {plural(counts.get(p.name) ?? 0, {
                        one: "# landscape",
                        other: "# landscapes",
                      })}
                    </span>
                    <span className="h-1 rounded-pill bg-border-subtle" />
                    <span className="text-meta-regular text-text-secondary">{t`never used`}</span>
                  </Entry>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
