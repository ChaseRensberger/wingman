import { Avatar, AvatarFallback, AvatarGroup, AvatarGroupCount } from "#components/core/avatar";

export function AvatarShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Avatar</h2>
      <div className="flex flex-wrap items-center gap-4">
        <Avatar size="sm" aria-label="Alex Morgan">
          <AvatarFallback>AM</AvatarFallback>
        </Avatar>
        <Avatar aria-label="Sam Lee">
          <AvatarFallback>SL</AvatarFallback>
        </Avatar>
        <Avatar size="lg" aria-label="Jordan Park">
          <AvatarFallback>JP</AvatarFallback>
        </Avatar>
        <AvatarGroup aria-label="Team members">
          <Avatar aria-label="Alex Morgan">
            <AvatarFallback>AM</AvatarFallback>
          </Avatar>
          <Avatar aria-label="Sam Lee">
            <AvatarFallback>SL</AvatarFallback>
          </Avatar>
          <AvatarGroupCount>
            <span aria-hidden="true">+3</span>
            <span className="sr-only">Three more members</span>
          </AvatarGroupCount>
        </AvatarGroup>
      </div>
    </section>
  );
}
