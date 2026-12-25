import { Checkbox } from "#components/core/checkbox";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "#components/core/field";

export function CheckboxShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Checkbox</h2>
      <FieldGroup>
        <Field orientation="horizontal">
          <Checkbox id="terms" />
          <FieldLabel htmlFor="terms">Accept terms and conditions</FieldLabel>
        </Field>
        <Field orientation="horizontal">
          <Checkbox id="checkbox-notifications" defaultChecked />
          <FieldContent>
            <FieldLabel htmlFor="checkbox-notifications">Enable notifications</FieldLabel>
            <FieldDescription>
              You can enable or disable notifications at any time.
            </FieldDescription>
          </FieldContent>
        </Field>
        <Field orientation="horizontal">
          <Checkbox id="checkbox-disabled" disabled />
          <FieldLabel htmlFor="checkbox-disabled">Disabled option</FieldLabel>
        </Field>
        <Field orientation="horizontal">
          <Checkbox id="checkbox-mixed" indeterminate />
          <FieldLabel htmlFor="checkbox-mixed">Some items selected</FieldLabel>
        </Field>
      </FieldGroup>
    </section>
  );
}
