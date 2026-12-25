import {
  NavigationMenu,
  NavigationMenuList,
  NavigationMenuItem,
  NavigationMenuTrigger,
  NavigationMenuContent,
  NavigationMenuLink,
} from "#components/core/navigation-menu";

export function NavigationMenuShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Navigation Menu</h2>
      <NavigationMenu aria-label="Example navigation">
        <NavigationMenuList>
          <NavigationMenuItem>
            <NavigationMenuTrigger>Foundations</NavigationMenuTrigger>
            <NavigationMenuContent>
              <div className="grid w-60 max-w-full gap-2 p-2">
                <NavigationMenuLink
                  href="#typography"
                  closeOnClick
                  className="rounded-sm p-2 hover:bg-accent"
                >
                  Typography
                </NavigationMenuLink>
                <NavigationMenuLink
                  href="#button"
                  closeOnClick
                  className="rounded-sm p-2 hover:bg-accent"
                >
                  Actions
                </NavigationMenuLink>
              </div>
            </NavigationMenuContent>
          </NavigationMenuItem>
          <NavigationMenuItem>
            <NavigationMenuTrigger>Forms</NavigationMenuTrigger>
            <NavigationMenuContent>
              <div className="grid w-60 max-w-full grid-cols-2 gap-2 p-2">
                {["Input", "Select", "Checkbox", "Switch"].map((label) => (
                  <NavigationMenuLink
                    key={label}
                    href={`#${label.toLowerCase()}`}
                    closeOnClick
                    className="rounded-sm p-2 hover:bg-accent"
                  >
                    {label}
                  </NavigationMenuLink>
                ))}
              </div>
            </NavigationMenuContent>
          </NavigationMenuItem>
          <NavigationMenuItem>
            <NavigationMenuLink
              href="#table"
              className="inline-flex h-9 items-center rounded-sm px-3 hover:bg-accent"
            >
              Table
            </NavigationMenuLink>
          </NavigationMenuItem>
        </NavigationMenuList>
      </NavigationMenu>
    </section>
  );
}
