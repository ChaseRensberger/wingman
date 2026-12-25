import * as React from "react";
import { CaretDownIcon } from "@phosphor-icons/react";
import { cn } from "#lib/utils";

function NativeSelect({ className, ...props }: React.ComponentProps<"select">) {
  return (
    <div className="relative">
      <select
        data-slot="native-select"
        className={cn(
          "peer flex h-9 w-full appearance-none items-center rounded-[var(--radius)] border border-input bg-background py-1 pr-9 pl-2.5 text-base transition-colors duration-150 outline-none focus-visible:border-ring disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive md:text-sm",
          className,
        )}
        {...props}
      />
      <CaretDownIcon
        aria-hidden="true"
        className="pointer-events-none absolute inset-y-0 right-2.5 my-auto h-full max-h-4 w-4 text-muted-foreground peer-disabled:opacity-50"
      />
    </div>
  );
}

export { NativeSelect };
