import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { cn } from "#lib/utils";
import { CodeBlock } from "./code-block";

type MarkdownProps = Omit<React.ComponentProps<"div">, "children"> & {
  children: string;
};

function Markdown({ children, className, ...props }: MarkdownProps) {
  return (
    <div
      data-slot="markdown"
      className={cn(
        "space-y-3 text-sm leading-relaxed [&_a]:text-link [&_a]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-muted [&_blockquote]:pl-3 [&_blockquote]:italic [&_h1]:scroll-m-20 [&_h1]:text-3xl [&_h1]:font-semibold [&_h1]:tracking-tight [&_h2]:scroll-m-20 [&_h2]:text-2xl [&_h2]:font-semibold [&_h2]:tracking-tight [&_h3]:scroll-m-20 [&_h3]:text-xl [&_h3]:font-semibold [&_h4]:scroll-m-20 [&_h4]:text-lg [&_h4]:font-semibold [&_hr]:my-4 [&_hr]:border-border [&_li]:my-1 [&_ol]:list-decimal [&_ol]:pl-6 [&_p]:leading-7 [&_table]:w-full [&_table]:text-left [&_tbody_tr]:border-b [&_td]:py-2 [&_td]:pr-4 [&_th]:border-b [&_th]:py-2 [&_th]:pr-4 [&_th]:font-semibold [&_ul]:list-disc [&_ul]:pl-6",
        className,
      )}
      {...props}
    >
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          pre({ children }) {
            return <>{children}</>;
          },
          code({ className, children }) {
            const match = /language-([\w-]+)/.exec(className || "");
            const code = String(children).replace(/\n$/, "");

            if (!match) {
              return (
                <code className="rounded-sm border bg-muted px-1.5 py-0.5 text-[0.82em] font-medium text-foreground">
                  {children}
                </code>
              );
            }

            return <CodeBlock code={code} lang={match[1]} />;
          },
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}

export { Markdown };
