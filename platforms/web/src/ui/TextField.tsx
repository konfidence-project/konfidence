import { FieldError, Input, Label, TextField as AriaTextField } from "react-aria-components";

export function TextField(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  type?: "text" | "email";
  autoComplete?: string;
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
      <Label className="font-medium">{props.label}</Label>
      <Input className="rounded border border-gray-400 px-3 py-2 data-[invalid]:border-red-600" />
      <FieldError className="text-sm text-red-700">{props.error}</FieldError>
    </AriaTextField>
  );
}
