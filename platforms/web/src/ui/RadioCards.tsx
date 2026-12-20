import { FieldError, Label, Radio, RadioGroup, Text } from "react-aria-components";

export function RadioCards(props: {
  label: string;
  options: { id: string; label: string; description?: string; isDisabled?: boolean }[];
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
      validationBehavior="aria"
      className="flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <div className="grid gap-3 sm:grid-cols-[repeat(auto-fit,minmax(180px,1fr))]">
        {props.options.map((option) => (
          <Radio
            key={option.id}
            value={option.id}
            isDisabled={option.isDisabled}
            className="flex cursor-default flex-col gap-0.5 rounded-md border border-border-default bg-surface-default p-3 data-[disabled]:text-text-disabled data-[focus-visible]:outline-2 data-[focus-visible]:outline-border-focus data-[selected]:border-accent-primary data-[selected]:bg-surface-selection"
          >
            <span className="text-compact-strong text-text-primary">{option.label}</span>
            {option.description === undefined ? null : (
              <Text slot="description" className="text-meta-regular text-text-secondary">
                {option.description}
              </Text>
            )}
          </Radio>
        ))}
      </div>
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </RadioGroup>
  );
}
