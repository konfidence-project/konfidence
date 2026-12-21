import { useLingui } from "@lingui/react/macro";
import { useState, type CSSProperties, type ReactNode } from "react";
import { Button } from "./Button";

export const pageSize = 25;

// Keeps the token of every page the person has left, so "Previous" needs no token of the server.
// A new search or filter calls reset, because a token binds its filter (web spec §9j).
export function usePageTokens() {
  const [tokens, setTokens] = useState<string[]>([]);
  const [current, setCurrent] = useState("");
  return {
    // The token of the page to request. Empty for the first page.
    token: current,
    // 0 for the first page.
    index: tokens.length,
    next(nextPageToken: string) {
      setTokens([...tokens, current]);
      setCurrent(nextPageToken);
    },
    previous() {
      setCurrent(tokens.at(-1) ?? "");
      setTokens(tokens.slice(0, -1));
    },
    reset() {
      setTokens([]);
      setCurrent("");
    },
  };
}

// useShownIndex returns the index of the page whose rows are on screen. While
// the next page loads, the rows of the last page stay, and so must the range.
export function useShownIndex(index: number, settled: boolean): number {
  const [shown, setShown] = useState(index);
  if (settled && shown !== index) {
    setShown(index);
  }
  return settled ? index : shown;
}

export type Pager = {
  // 0 for the first page.
  index: number;
  total: number;
  hasNext: boolean;
  onPrevious: () => void;
  onNext: () => void;
};

function Pagination(props: { pager: Pager; count: number }) {
  const { t } = useLingui();
  const { pager, count } = props;
  const first = pager.index * pageSize + 1;
  const last = pager.index * pageSize + count;
  const range = count === 0 ? "0" : `${first}–${last}`;
  return (
    <nav
      aria-label={t`Pages`}
      className="flex items-center justify-between gap-4 border-t border-border-subtle px-5 py-3"
    >
      <span className="text-body-regular text-text-secondary">{t`${range} of ${pager.total}`}</span>
      <div className="flex gap-2">
        <Button variant="secondary" isDisabled={pager.index === 0} onPress={pager.onPrevious}>
          {t`Previous`}
        </Button>
        <Button variant="secondary" isDisabled={!pager.hasNext} onPress={pager.onNext}>
          {t`Next`}
        </Button>
      </div>
    </nav>
  );
}

export type Column<Row> = {
  id: string;
  header: string;
  cell: (row: Row) => ReactNode;
  // The share of the width from 1024 px on. A fixed width would push the action off a narrow table.
  share: number;
  tone?: "name" | "secondary" | "primary";
  // A stacked row loses the header row, so a value such as "—" needs its header beside it.
  labelWhenStacked?: boolean;
};

const tones = {
  name: "text-body-strong text-text-primary",
  secondary: "text-body-regular text-text-secondary",
  primary: "text-body-regular text-text-primary",
};

// Plain table elements with explicit roles, because a grid display drops their table semantics.
export function Table<Row>(props: {
  label: string;
  columns: Column<Row>[];
  rows: Row[];
  rowKey: (row: Row) => string;
  action?: (row: Row) => ReactNode;
  actionHeader?: string;
  pager?: Pager;
  // One row in the selection colour above the rows. It counts in no range.
  leadingRow?: ReactNode;
}) {
  const tracks = props.columns.map((column) => `minmax(0,${column.share}fr)`);
  if (props.action) tracks.push("150px");
  const grid = { "--columns": tracks.join(" ") } as CSSProperties;
  const rowClass = "lg:grid lg:grid-cols-(--columns) lg:items-center lg:gap-4 lg:px-5";

  const table = (
    <table
      role="table"
      aria-label={props.label}
      style={grid}
      className="block w-full overflow-hidden"
    >
      <thead role="rowgroup" className="block max-lg:sr-only">
        <tr role="row" className={`${rowClass} block min-h-[37px] bg-surface-subtle py-2.5`}>
          {props.columns.map((column) => (
            <th
              key={column.id}
              role="columnheader"
              className="block text-left text-label-eyebrow text-text-secondary uppercase"
            >
              {column.header}
            </th>
          ))}
          {props.action ? (
            <th
              role="columnheader"
              className="block text-left text-label-eyebrow text-text-secondary uppercase"
            >
              {props.actionHeader}
            </th>
          ) : null}
        </tr>
      </thead>
      <tbody role="rowgroup" className="block">
        {props.leadingRow === undefined ? null : (
          <tr
            role="row"
            className="block border-t border-border-subtle bg-surface-selection p-4 lg:flex lg:min-h-[69px] lg:items-center lg:px-5 lg:py-0"
          >
            <td
              role="cell"
              className="block min-w-0 break-words text-body-regular text-text-primary"
            >
              {props.leadingRow}
            </td>
          </tr>
        )}
        {props.rows.map((row) => (
          <tr
            key={props.rowKey(row)}
            role="row"
            className={`${rowClass} flex flex-col gap-1 border-t border-border-subtle p-4 lg:min-h-16 lg:py-0`}
          >
            {props.columns.map((column) => (
              <td
                key={column.id}
                role="cell"
                className={`block min-w-0 break-words ${tones[column.tone ?? "primary"]} ${column.labelWhenStacked ? "max-lg:flex max-lg:justify-between max-lg:gap-3" : ""}`}
              >
                {column.labelWhenStacked ? (
                  <span aria-hidden="true" className="text-text-secondary lg:hidden">
                    {column.header}
                  </span>
                ) : null}
                {column.cell(row)}
              </td>
            ))}
            {props.action ? (
              <td role="cell" className="block max-lg:*:px-0 lg:text-right">
                {props.action(row)}
              </td>
            ) : null}
          </tr>
        ))}
      </tbody>
    </table>
  );

  return (
    <div className="overflow-hidden rounded-lg border border-border-subtle bg-surface-default">
      {table}
      {props.pager && !(props.rows.length === 0 && props.pager.total === 0) && (
        <Pagination pager={props.pager} count={props.rows.length} />
      )}
    </div>
  );
}
