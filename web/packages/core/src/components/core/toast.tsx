import { Toast as ToastPrimitive } from "@base-ui/react/toast";
import { XIcon } from "@phosphor-icons/react";
import { cn } from "#lib/utils";
import { cva, type VariantProps } from "class-variance-authority";

const toastVariants = cva(
  "group/toast relative flex w-full items-start gap-3 rounded-[var(--radius)] border bg-popover p-4 pr-12 text-popover-foreground shadow-overlay",
  {
    variants: {
      variant: {
        default: "border-border",
        destructive: "border-destructive text-destructive",
        success: "border-success text-success",
        warning: "border-warning text-warning",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  },
);

function ToastProvider({ ...props }: ToastPrimitive.Provider.Props) {
  return <ToastPrimitive.Provider limit={3} {...props} />;
}

function ToastViewport({ className, ...props }: ToastPrimitive.Viewport.Props) {
  return (
    <ToastPrimitive.Viewport
      data-slot="toast-viewport"
      className={cn(
        "fixed bottom-0 right-0 z-[100] flex max-h-dvh w-full max-w-[420px] flex-col-reverse gap-2 p-4 pb-[max(1rem,env(safe-area-inset-bottom))]",
        className,
      )}
      {...props}
    />
  );
}

function Toast({
  className,
  variant,
  ...props
}: ToastPrimitive.Root.Props & VariantProps<typeof toastVariants>) {
  return (
    <ToastPrimitive.Root
      data-slot="toast"
      className={cn(toastVariants({ variant }), className)}
      {...props}
    />
  );
}

function ToastTitle({ className, ...props }: ToastPrimitive.Title.Props) {
  return (
    <ToastPrimitive.Title
      data-slot="toast-title"
      className={cn("text-sm font-semibold leading-none tracking-tight", className)}
      {...props}
    />
  );
}

function ToastDescription({ className, ...props }: ToastPrimitive.Description.Props) {
  return (
    <ToastPrimitive.Description
      data-slot="toast-description"
      className={cn("text-sm", className)}
      {...props}
    />
  );
}

function ToastClose({ className, ...props }: ToastPrimitive.Close.Props) {
  return (
    <ToastPrimitive.Close
      data-slot="toast-close"
      aria-label="Dismiss notification"
      className={cn(
        "absolute right-2 top-2 flex size-8 items-center justify-center rounded-[var(--radius)] text-muted-foreground transition-colors duration-150 hover:bg-muted hover:text-foreground",
        className,
      )}
      {...props}
    >
      <XIcon className="size-4" />
    </ToastPrimitive.Close>
  );
}

export { ToastProvider, ToastViewport, Toast, ToastTitle, ToastDescription, ToastClose };
