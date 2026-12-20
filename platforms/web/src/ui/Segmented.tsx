import { FieldError, Label, Radio, RadioGroup } from "react-aria-components";

export function Segmented(props: {
  label: string;
  options: { id: string; label: string; isDisabled?: boolean }[];
  value: string;
  onChange: (id: string) => void;
  error?: string;
  isDisabled?: boolean;
}) {
  return (
    <RadioGroup
      value={props.value}
      onChange={props.onChange}
      isDisabled={props.isDisabled}
      isInvalid={props.error !== undefined}
      orientation="horizontal"
      validationBehavior="aria"
      className="flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <div className="flex w-fit gap-1 rounded-md bg-surface-subtle p-1">
        {props.options.map((option) => (
          <Radio
            key={option.id}
            value={option.id}
            isDisabled={option.isDisabled}
            className="cursor-default rounded-sm px-3 py-1.5 text-compact-regular text-text-secondary data-[disabled]:text-text-disabled data-[focus-visible]:outline-2 data-[focus-visible]:outline-border-focus data-[selected]:bg-surface-default data-[selected]:text-compact-strong data-[selected]:text-text-primary data-[selected]:shadow-xs"
          >
            {option.label}
          </Radio>
        ))}
      </div>
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </RadioGroup>
  );
}
