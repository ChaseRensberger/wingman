import { InputOTP, InputOTPSlot, InputOTPSeparator } from "#components/core/input-otp";
import { Label } from "#components/core/label";

export function InputOTPShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Input OTP</h2>
      <div className="space-y-4">
        <Label htmlFor="verification-code">Verification code</Label>
        <InputOTP id="verification-code" length={6}>
          <InputOTPSlot autoComplete="one-time-code" />
          <InputOTPSlot aria-label="Digit 2" />
          <InputOTPSlot aria-label="Digit 3" />
          <InputOTPSeparator />
          <InputOTPSlot aria-label="Digit 4" />
          <InputOTPSlot aria-label="Digit 5" />
          <InputOTPSlot aria-label="Digit 6" />
        </InputOTP>
      </div>
    </section>
  );
}
