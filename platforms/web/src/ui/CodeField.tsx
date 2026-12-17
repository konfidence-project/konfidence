import { FieldError, Input, Label, TextField as AriaTextField } from "react-aria-components";
import { inputClass } from "./TextField";

export function CodeField(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  error?: string;
  isDisabled?: boolean;
}) {
  return (
    <AriaTextField
      value={props.value}
      onChange={props.onChange}
      onBlur={props.onBlur}
      inputMode="numeric"
      autoComplete="one-time-code"
      isDisabled={props.isDisabled}
      isInvalid={props.error !== undefined}
      validationBehavior="aria"
      className="flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <Input className={`${inputClass} font-mono text-mono-meta`} />
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </AriaTextField>
  );
}
