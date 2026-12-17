import type { CSSProperties, ReactNode } from "react";

export type Column<Row> = {
  id: string;
  header: string;
  cell: (row: Row) => ReactNode;
  // The share of the width from 1024 px on. A fixed width would push the action off a narrow table.
  share: number;
  tone?: "name" | "secondary" | "primary";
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
}) {
  const tracks = props.columns.map((column) => `minmax(0,${column.share}fr)`);
  if (props.action) tracks.push("150px");
  const grid = { "--columns": tracks.join(" ") } as CSSProperties;
  const rowClass = "lg:grid lg:grid-cols-(--columns) lg:items-center lg:gap-4 lg:px-5";

  return (
    <table
      role="table"
      aria-label={props.label}
      style={grid}
      className="block w-full overflow-hidden rounded-lg border border-border-subtle bg-surface-default"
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
                className={`block min-w-0 break-words ${tones[column.tone ?? "primary"]}`}
              >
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
}
