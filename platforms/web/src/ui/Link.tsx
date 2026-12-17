import { Link as AriaLink, type LinkProps } from "react-aria-components";

const variants = {
  link: "text-text-link",
  // Stands beside a Button, with the look of its variant plain.
  plain: "inline-flex items-center px-4 py-[9px] text-text-secondary",
  // Names the row of a table.
  name: "text-text-primary hover:underline",
};

export function Link({
  variant = "link",
  ...props
}: LinkProps & { variant?: keyof typeof variants }) {
  return (
    <AriaLink
      {...props}
      className={`${variant === "name" ? "text-body-strong" : "text-compact-strong"} ${variants[variant]} focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus`}
    />
  );
}
