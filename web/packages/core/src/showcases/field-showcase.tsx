import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldSet,
  FieldLegend,
} from "#components/core/field";
import { Input } from "#components/core/input";

export function FieldShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Field</h2>
      <FieldSet className="max-w-lg">
        <FieldLegend>Profile</FieldLegend>
        <FieldDescription>This appears on invoices and emails.</FieldDescription>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="name">Full name</FieldLabel>
            <Input
              id="name"
              autoComplete="name"
              placeholder="Alex Morgan"
              aria-describedby="name-description"
            />
            <FieldDescription id="name-description">
              This appears on invoices and emails.
            </FieldDescription>
          </Field>
          <Field>
            <FieldLabel htmlFor="username">Username</FieldLabel>
            <Input
              id="username"
              autoComplete="username"
              aria-invalid
              aria-describedby="username-error"
            />
            <FieldError id="username-error">Choose another username.</FieldError>
          </Field>
        </FieldGroup>
      </FieldSet>
    </section>
  );
}
