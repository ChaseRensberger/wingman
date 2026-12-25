import { Input } from "#components/core/input";
import { Field, FieldLabel, FieldDescription, FieldError } from "#components/core/field";

export function InputShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Input</h2>
      <div className="flex max-w-sm flex-col gap-4">
        <Field>
          <FieldLabel htmlFor="input-email">Email</FieldLabel>
          <Input
            id="input-email"
            type="email"
            autoComplete="email"
            placeholder="you@example.com"
            aria-describedby="input-email-help"
          />
          <FieldDescription id="input-email-help">Use your work email.</FieldDescription>
        </Field>
        <Field>
          <FieldLabel htmlFor="input-disabled">Account ID</FieldLabel>
          <Input id="input-disabled" defaultValue="account-204" disabled />
        </Field>
        <Field data-invalid>
          <FieldLabel htmlFor="input-invalid">Project name</FieldLabel>
          <Input id="input-invalid" defaultValue="" aria-invalid aria-describedby="input-error" />
          <FieldError id="input-error">Enter a project name.</FieldError>
        </Field>
      </div>
    </section>
  );
}
