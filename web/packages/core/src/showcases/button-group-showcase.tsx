import { ButtonGroup } from "#components/core/button-group";
import { Button } from "#components/core/button";
import { TextAlignLeftIcon, TextAlignCenterIcon, TextAlignRightIcon } from "@phosphor-icons/react";

export function ButtonGroupShowcase() {
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Button Group</h2>
      <div className="space-y-4">
        <ButtonGroup aria-label="Example actions">
          <Button variant="outline">First</Button>
          <Button variant="outline">Second</Button>
          <Button variant="outline">Third</Button>
        </ButtonGroup>
        <ButtonGroup aria-label="Text alignment">
          <Button variant="outline" size="icon" aria-label="Align left">
            <TextAlignLeftIcon />
          </Button>
          <Button variant="outline" size="icon" aria-label="Align center">
            <TextAlignCenterIcon />
          </Button>
          <Button variant="outline" size="icon" aria-label="Align right">
            <TextAlignRightIcon />
          </Button>
        </ButtonGroup>
      </div>
    </section>
  );
}
