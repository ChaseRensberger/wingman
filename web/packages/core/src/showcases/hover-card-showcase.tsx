import { HoverCard, HoverCardTrigger, HoverCardContent } from "#components/core/hover-card";

export function HoverCardShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Hover Card</h2>
      <HoverCard>
        <HoverCardTrigger
          render={
            <a
              href="#typography"
              aria-label="Typography reference"
              className="w-fit text-link underline underline-offset-4"
            />
          }
        >
          Typography reference
        </HoverCardTrigger>
        <HoverCardContent>
          <div className="flex flex-col gap-2">
            <p className="font-medium">OpenMono</p>
            <p className="text-sm text-muted-foreground">Font sizes, weights, and text roles.</p>
          </div>
        </HoverCardContent>
      </HoverCard>
    </section>
  );
}
