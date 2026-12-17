import { Link as AriaLink, type LinkProps } from "react-aria-components";

export function Link(props: LinkProps) {
  return (
    <AriaLink
      {...props}
      className="text-compact-strong text-text-link focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus"
    />
  );
}
