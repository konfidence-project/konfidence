import { useLingui } from "@lingui/react/macro";
import { Breadcrumb, Breadcrumbs as AriaBreadcrumbs, Link } from "react-aria-components";

export type Crumb = { label: string; href?: string };

export function Breadcrumbs(props: { items: Crumb[] }) {
  const { t } = useLingui();
  // A page without a place in the navigation, such as the missing page, shows no trail.
  if (props.items.length === 0) {
    return null;
  }
  return (
    <AriaBreadcrumbs
      aria-label={t`Breadcrumbs`}
      className="flex min-w-0 flex-wrap items-center gap-2 text-compact-regular"
    >
      {props.items.map((item, index) => (
        <Breadcrumb
          key={`${index}-${item.label}`}
          className="flex min-w-0 items-center gap-2 text-text-secondary not-last:after:content-['/']"
        >
          <Link
            href={item.href}
            className="truncate text-text-link focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus data-[current]:text-text-primary"
          >
            {item.label}
          </Link>
        </Breadcrumb>
      ))}
    </AriaBreadcrumbs>
  );
}
