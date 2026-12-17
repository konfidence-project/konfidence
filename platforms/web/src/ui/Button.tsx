import { Button as AriaButton, type ButtonProps } from "react-aria-components";

type Props = ButtonProps & { variant?: "primary" | "secondary" };

const base =
  "inline-flex items-center justify-center gap-[7px] rounded-md px-4 py-[9px] text-compact-strong shadow-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus disabled:border disabled:border-border-subtle disabled:bg-surface-sunken disabled:bg-none disabled:text-text-disabled disabled:shadow-none";
const variants = {
  primary: "bg-linear-to-r from-accent-primary to-accent-primary-hover text-text-on-accent",
  secondary: "border border-border-default bg-surface-default text-text-primary",
};

export function Button({ variant = "primary", ...props }: Props) {
  return <AriaButton {...props} className={`${base} ${variants[variant]}`} />;
}
