import type { ReactNode } from "react";
import { FieldError, Input, Label, Text, TextField as AriaTextField } from "react-aria-components";

export const inputClass =
  "h-10 w-full rounded-md border border-border-strong bg-surface-default px-3 text-text-primary focus:outline-2 focus:-outline-offset-1 focus:outline-border-focus data-[invalid]:border-status-error-solid data-[disabled]:border-border-default data-[disabled]:bg-surface-subtle data-[disabled]:text-text-secondary";

export function TextField(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  type?: "text" | "email";
  autoComplete?: string;
  hint?: ReactNode;
  error?: string;
  isDisabled?: boolean;
}) {
  return (
    <AriaTextField
      value={props.value}
      onChange={props.onChange}
      onBlur={props.onBlur}
      type={props.type}
      autoComplete={props.autoComplete}
      isDisabled={props.isDisabled}
      isInvalid={props.error !== undefined}
      validationBehavior="aria"
      className="flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <Input className={`${inputClass} text-body-regular`} />
      {props.hint === undefined ? null : (
        <Text slot="description" className="text-mono-meta text-text-secondary">
          {props.hint}
        </Text>
      )}
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </AriaTextField>
  );
}
