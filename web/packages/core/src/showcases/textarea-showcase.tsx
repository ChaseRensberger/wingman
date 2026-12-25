import { Textarea } from "#components/core/textarea";
import { Field, FieldLabel, FieldError } from "#components/core/field";

export function TextareaShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Textarea</h2>
      <div className="flex max-w-sm flex-col gap-4">
        <Field>
          <FieldLabel htmlFor="message">Message</FieldLabel>
          <Textarea id="message" placeholder="Enter your message" />
        </Field>
        <Field>
          <FieldLabel htmlFor="disabled-message">Archived message</FieldLabel>
          <Textarea id="disabled-message" defaultValue="This message is archived." disabled />
        </Field>
        <Field data-invalid>
          <FieldLabel htmlFor="invalid-message">Required message</FieldLabel>
          <Textarea id="invalid-message" aria-invalid aria-describedby="message-error" />
          <FieldError id="message-error">Enter a message.</FieldError>
        </Field>
      </div>
    </section>
  );
}
