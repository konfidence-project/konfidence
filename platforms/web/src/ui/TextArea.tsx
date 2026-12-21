import type { ReactNode } from "react";
import {
  FieldError,
  Label,
  Text,
  TextArea as AriaTextArea,
  TextField,
} from "react-aria-components";
import { inputClass } from "./TextField";

export function TextArea(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  hint?: ReactNode;
  error?: string;
  isDisabled?: boolean;
  rows?: number;
  monospace?: boolean;
  placeholder?: string;
  autoComplete?: string;
  spellCheck?: boolean;
}) {
  return (
    <TextField
      value={props.value}
      onChange={props.onChange}
      onBlur={props.onBlur}
      isDisabled={props.isDisabled}
      autoComplete={props.autoComplete}
      isInvalid={props.error !== undefined}
      validationBehavior="aria"
      className="flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <AriaTextArea
        rows={props.rows ?? 4}
        placeholder={props.placeholder}
        spellCheck={props.spellCheck}
        className={`${inputClass} h-auto py-2 ${props.monospace ? "font-mono text-mono-meta" : "text-body-regular"}`}
      />
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
      {props.hint === undefined ? null : (
        <Text slot="description" className="font-mono text-mono-meta text-text-secondary">
          {props.hint}
        </Text>
      )}
    </TextField>
  );
}
