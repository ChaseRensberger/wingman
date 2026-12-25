import { Kbd } from "#components/core/kbd";

export function KbdShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Kbd</h2>
      <div className="space-y-4">
        <div className="flex flex-wrap gap-3 items-center">
          <Kbd>
            <span aria-hidden="true">⌘</span>
            <span className="sr-only">Command</span>
          </Kbd>
          <Kbd>K</Kbd>
          <Kbd>Enter</Kbd>
          <Kbd>Escape</Kbd>
          <Kbd>Tab</Kbd>
        </div>
        <div className="flex flex-wrap gap-1 items-center">
          <span className="text-sm text-muted-foreground">Open command palette:</span>
          <Kbd>
            <span aria-hidden="true">⌘</span>
            <span className="sr-only">Command</span>
          </Kbd>
          <span className="text-sm">+</span>
          <Kbd>K</Kbd>
        </div>
      </div>
    </section>
  );
}
