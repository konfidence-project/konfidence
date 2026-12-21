import { FieldError, Label, Radio, RadioGroup, Text } from "react-aria-components";

// A bordered list of options with a radio mark, such as the kinds of a credential (frame A3).
export function RadioList(props: {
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
      <Label className="sr-only">{props.label}</Label>
      <div className="flex flex-col overflow-hidden rounded-md">
        {props.options.map((option) => (
          <Radio
            key={option.id}
            value={option.id}
            isDisabled={option.isDisabled}
            className="group flex cursor-default items-start gap-3 px-4 py-3 data-[disabled]:text-text-disabled data-[focus-visible]:outline-2 data-[focus-visible]:-outline-offset-2 data-[focus-visible]:outline-border-focus data-[selected]:bg-surface-selection"
          >
            <span className="mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border border-border-strong group-data-[selected]:border-accent-primary">
              <span className="size-2 rounded-full bg-accent-primary opacity-0 group-data-[selected]:opacity-100" />
            </span>
            <span className="flex min-w-0 flex-col gap-0.5">
              <span className="text-body-strong text-text-primary group-data-[selected]:text-text-selection">
                {option.label}
              </span>
              {option.description === undefined ? null : (
                <Text slot="description" className="text-compact-regular text-text-secondary">
                  {option.description}
                </Text>
              )}
            </span>
          </Radio>
        ))}
      </div>
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </RadioGroup>
  );
}
