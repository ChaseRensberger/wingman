import { TypographyH1 } from "@wingman/core/components/core/typography";
import { createLink } from "@tanstack/react-router";
import { Fragment } from "react";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@wingman/core/components/core/breadcrumb";

const Link = createLink(BreadcrumbLink);

interface PageBreadcrumbItem {
  label: string;
  to?: string;
}

export function PageBreadcrumb({ items }: { items: PageBreadcrumbItem[] }) {
  if (items.length === 1) return <TypographyH1 className="mb-6">{items[0].label}</TypographyH1>;
  return (
    <Breadcrumb>
      <BreadcrumbList>
        <BreadcrumbItem>
          <Link to="/">Home</Link>
        </BreadcrumbItem>
        {items.map((item) => (
          <Fragment key={item.label}>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              {item.to ? (
                <Link to={item.to}>{item.label}</Link>
              ) : (
                <BreadcrumbPage>{item.label}</BreadcrumbPage>
              )}
            </BreadcrumbItem>
          </Fragment>
        ))}
      </BreadcrumbList>
    </Breadcrumb>
  );
}
