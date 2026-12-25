import { NativeSelect } from "#components/core/native-select";
import { Label } from "#components/core/label";

export function NativeSelectShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Native Select</h2>
      <div className="space-y-4 max-w-sm">
        <Label htmlFor="native-framework">Framework</Label>
        <NativeSelect id="native-framework">
          <option value="">Select a framework</option>
          <option value="react">React</option>
          <option value="vue">Vue</option>
          <option value="angular">Angular</option>
          <option value="svelte">Svelte</option>
        </NativeSelect>
        <Label htmlFor="native-disabled">Unavailable framework</Label>
        <NativeSelect id="native-disabled" disabled>
          <option>Disabled</option>
        </NativeSelect>
      </div>
    </section>
  );
}
