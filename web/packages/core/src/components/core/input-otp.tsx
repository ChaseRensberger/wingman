import { OTPField as OtpFieldPrimitive } from "@base-ui/react/otp-field";
import { cn } from "#lib/utils";

function InputOTP({ className, ...props }: OtpFieldPrimitive.Root.Props) {
  return (
    <OtpFieldPrimitive.Root
      data-slot="input-otp"
      className={cn("flex items-center gap-1 sm:gap-2", className)}
      {...props}
    />
  );
}

function InputOTPSlot({ className, ...props }: OtpFieldPrimitive.Input.Props) {
  return (
    <OtpFieldPrimitive.Input
      data-slot="input-otp-slot"
      className={cn(
        "relative flex size-9 min-w-0 items-center justify-center rounded-[var(--radius)] border border-input bg-background text-base font-medium text-center caret-transparent outline-none transition-colors duration-150 data-active:border-ring data-disabled:pointer-events-none data-disabled:opacity-50 md:text-sm",
        className,
      )}
      {...props}
    />
  );
}

function InputOTPSeparator({ className, ...props }: React.ComponentProps<"span">) {
  return (
    <span
      data-slot="input-otp-separator"
      aria-hidden="true"
      className={cn("text-muted-foreground", className)}
      {...props}
    >
      -
    </span>
  );
}

export { InputOTP, InputOTPSlot, InputOTPSeparator };
