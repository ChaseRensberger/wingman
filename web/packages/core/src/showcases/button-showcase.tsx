import { PlusIcon, CircleNotchIcon } from "@phosphor-icons/react";
import { Button, buttonVariants } from "#components/core/button";
import { cn } from "#lib/utils";

export function ButtonShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Button</h2>
      <div className="flex flex-wrap gap-3">
        <Button>Primary</Button>
        <Button variant="secondary">Secondary</Button>
        <Button variant="outline">Outline</Button>
        <Button variant="ghost">Ghost</Button>
        <Button variant="destructive">Delete</Button>
        <Button variant="link">Link</Button>
        <a
          href="#pagination"
          className={cn(buttonVariants({ variant: "outline" }), "pointer-coarse:min-h-11")}
        >
          Button Link
        </a>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Button size="xs" variant="outline">
          Extra small
        </Button>
        <Button size="sm" variant="outline">
          Small
        </Button>
        <Button variant="outline">Default</Button>
        <Button size="lg" variant="outline">
          Large
        </Button>
        <Button size="icon" variant="outline" aria-label="Add item">
          <PlusIcon />
        </Button>
      </div>
      <div className="flex flex-wrap gap-3">
        <Button disabled>Disabled</Button>
        <Button disabled aria-busy="true">
          <CircleNotchIcon className="animate-spin motion-reduce:animate-none" /> Saving
        </Button>
      </div>
    </section>
  );
}
