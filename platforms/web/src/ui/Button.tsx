import { Button as AriaButton, type ButtonProps } from "react-aria-components";

export function Button(props: ButtonProps) {
  return (
    <AriaButton
      {...props}
      className="rounded bg-blue-600 px-4 py-2 font-medium text-white hover:bg-blue-700 disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-600"
    />
  );
}
