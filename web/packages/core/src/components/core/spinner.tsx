import { CircleNotchIcon } from "@phosphor-icons/react";
import { cn } from "#lib/utils";

function Spinner({ className, label = "Loading" }: { className?: string; label?: string }) {
  return (
    <span data-slot="spinner" role="status" className={cn("inline-flex shrink-0", className)}>
      <CircleNotchIcon
        aria-hidden="true"
        className="size-4 animate-spin motion-reduce:animate-none"
      />
      <span className="sr-only">{label}</span>
    </span>
  );
}

export { Spinner };
