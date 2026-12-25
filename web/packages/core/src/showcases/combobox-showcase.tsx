import { useState } from "react";
import {
  Combobox,
  ComboboxInputGroup,
  ComboboxInput,
  ComboboxTrigger,
  ComboboxPopup,
  ComboboxList,
  ComboboxItem,
  ComboboxItemIndicator,
  ComboboxEmpty,
} from "#components/core/combobox";
import { Label } from "#components/core/label";
import { CaretUpDownIcon } from "@phosphor-icons/react";

const frameworks = ["React", "Vue", "Angular", "Svelte", "Solid", "Qwik"];

export function ComboboxShowcase() {
  const [value, setValue] = useState<string | null>(null);
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Combobox</h2>
      <div className="flex max-w-xs flex-col gap-2">
        <Label htmlFor="framework-search">Framework</Label>
        <Combobox items={frameworks} value={value} onValueChange={setValue}>
          <ComboboxInputGroup>
            <ComboboxInput id="framework-search" placeholder="Search frameworks" />
            <ComboboxTrigger aria-label="Show frameworks">
              <CaretUpDownIcon className="size-4" />
            </ComboboxTrigger>
          </ComboboxInputGroup>
          <ComboboxPopup>
            <ComboboxEmpty>No framework found.</ComboboxEmpty>
            <ComboboxList>
              {(framework: string) => (
                <ComboboxItem key={framework} value={framework}>
                  <ComboboxItemIndicator />
                  {framework}
                </ComboboxItem>
              )}
            </ComboboxList>
          </ComboboxPopup>
        </Combobox>
      </div>
    </section>
  );
}
