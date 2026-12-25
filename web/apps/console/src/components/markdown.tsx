import type { ComponentProps } from "react";
import ReactMarkdown from "react-markdown";
import rehypeKatex from "rehype-katex";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@wingman/core/components/core/table";

import { CodeBlock, PlainCodeBlock } from "@wingman/core/components/core/code-block";

function MarkdownTable({ children }: ComponentProps<"table">) {
  return <Table>{children}</Table>;
}

function MarkdownTableHeader({ children }: ComponentProps<"thead">) {
  return <TableHeader>{children}</TableHeader>;
}

function MarkdownTableBody({ children }: ComponentProps<"tbody">) {
  return <TableBody>{children}</TableBody>;
}

function MarkdownTableRow({ children }: ComponentProps<"tr">) {
  return <TableRow>{children}</TableRow>;
}

function MarkdownTableHead({ children }: ComponentProps<"th">) {
  return <TableHead>{children}</TableHead>;
}

function MarkdownTableCell({ children }: ComponentProps<"td">) {
  return <TableCell>{children}</TableCell>;
}

export function Markdown({ text, isStreaming = false }: { text: string; isStreaming?: boolean }) {
  return (
    <div className="space-y-2 text-sm leading-relaxed [&_p]:my-1.5 [&_ul]:list-disc [&_ul]:pl-5 [&_ol]:list-decimal [&_ol]:pl-5 [&_li]:my-0.5 [&_li::marker]:text-[var(--markdown-list-marker)] [&_h1]:text-lg [&_h1]:font-semibold [&_h1]:text-[var(--markdown-heading)] [&_h2]:text-base [&_h2]:font-semibold [&_h2]:text-[var(--markdown-heading)] [&_h3]:text-sm [&_h3]:font-semibold [&_h3]:text-[var(--markdown-heading)] [&_strong]:font-semibold [&_strong]:text-[var(--markdown-strong)] [&_b]:font-semibold [&_b]:text-[var(--markdown-strong)] [&_em]:text-[var(--markdown-emph)] [&_i]:text-[var(--markdown-emph)] [&_a]:text-link [&_a]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-[color:var(--markdown-quote)] [&_blockquote]:pl-3 [&_blockquote]:text-[var(--markdown-quote)] [&_blockquote]:italic [&_hr]:my-3 [&>:first-child]:mt-0 [&>:last-child]:mb-0">
      <ReactMarkdown
        remarkPlugins={isStreaming ? [remarkGfm] : [remarkGfm, remarkMath]}
        rehypePlugins={isStreaming ? [] : [rehypeKatex]}
        components={{
          pre({ children }) {
            return <>{children}</>;
          },
          code({ className, children }) {
            const match = /language-(\w+)/.exec(className || "");
            const code = String(children).replace(/\n$/, "");
            if (!match) {
              return (
                <code className="rounded-md border bg-muted/55 px-1.5 py-0.5 text-[0.82em] font-medium text-[var(--markdown-code)]">
                  {children}
                </code>
              );
            }
            if (isStreaming) {
              return <PlainCodeBlock code={code} lang={match[1]} />;
            }
            return <CodeBlock code={code} lang={match[1]} />;
          },
          table: MarkdownTable,
          thead: MarkdownTableHeader,
          tbody: MarkdownTableBody,
          tr: MarkdownTableRow,
          th: MarkdownTableHead,
          td: MarkdownTableCell,
        }}
      >
        {text}
      </ReactMarkdown>
      {isStreaming && <span aria-hidden="true" className="streaming-caret" />}
    </div>
  );
}
