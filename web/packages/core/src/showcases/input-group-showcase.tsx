import { InputGroup, InputGroupAddon } from "#components/core/input-group";
import { Input } from "#components/core/input";
import { Label } from "#components/core/label";
import { MagnifyingGlassIcon, GlobeIcon } from "@phosphor-icons/react";

export function InputGroupShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Input Group</h2>
      <div className="space-y-4 max-w-sm">
        <Label htmlFor="amount">Amount in dollars</Label>
        <InputGroup>
          <InputGroupAddon>$</InputGroupAddon>
          <Input id="amount" inputMode="decimal" className="rounded-l-none" placeholder="0.00" />
        </InputGroup>
        <Label htmlFor="search">Search</Label>
        <InputGroup>
          <InputGroupAddon>
            <MagnifyingGlassIcon className="size-4" />
          </InputGroupAddon>
          <Input id="search" className="rounded-l-none" placeholder="Search..." />
        </InputGroup>
        <Label htmlFor="domain">Domain</Label>
        <InputGroup>
          <InputGroupAddon>
            <GlobeIcon className="size-4" />
          </InputGroupAddon>
          <Input id="domain" className="rounded-none" placeholder="yoursite" />
          <InputGroupAddon>.com</InputGroupAddon>
        </InputGroup>
      </div>
    </section>
  );
}
