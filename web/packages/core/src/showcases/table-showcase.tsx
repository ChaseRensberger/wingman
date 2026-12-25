import { useState } from "react";
import { ArrowsDownUpIcon } from "@phosphor-icons/react";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
  TableCaption,
} from "#components/core/table";
import { Button } from "#components/core/button";
import { Badge } from "#components/core/badge";

const invoices = [
  { id: "INV001", status: "Paid", method: "Credit card", amount: 250 },
  { id: "INV002", status: "Pending", method: "Bank transfer", amount: 150 },
  { id: "INV003", status: "Overdue", method: "Bank transfer", amount: 350 },
  { id: "INV004", status: "Paid", method: "Credit card", amount: 450 },
];
const currency = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" });

export function TableShowcase() {
  const [sort, setSort] = useState<"none" | "ascending" | "descending">("none");
  const rows =
    sort === "none"
      ? invoices
      : [...invoices].sort((a, b) => (a.amount - b.amount) * (sort === "ascending" ? 1 : -1));
  return (
    <section className="flex flex-col gap-6 py-8">
      <h2 className="text-2xl font-semibold">Table</h2>
      <Table>
        <TableCaption>Recent invoices. Sort by amount using the column heading.</TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">Invoice</TableHead>
            <TableHead scope="col">Status</TableHead>
            <TableHead scope="col">Method</TableHead>
            <TableHead scope="col" aria-sort={sort} className="text-right">
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  setSort(
                    sort === "none" ? "ascending" : sort === "ascending" ? "descending" : "none",
                  )
                }
              >
                Amount <ArrowsDownUpIcon />
              </Button>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((invoice) => (
            <TableRow key={invoice.id}>
              <TableCell className="font-medium">{invoice.id}</TableCell>
              <TableCell>
                <Badge
                  variant={
                    invoice.status === "Paid"
                      ? "success"
                      : invoice.status === "Overdue"
                        ? "destructive"
                        : "secondary"
                  }
                >
                  {invoice.status}
                </Badge>
              </TableCell>
              <TableCell className="whitespace-nowrap">{invoice.method}</TableCell>
              <TableCell className="text-right tabular-nums">
                {currency.format(invoice.amount)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </section>
  );
}
