import { useEffect, useState } from "react";
import type { HighlighterCore } from "shiki/core";
import { useTheme } from "#components/theme-context";

const supportedLanguages = new Set([
  "bash",
  "css",
  "go",
  "html",
  "java",
  "javascript",
  "json",
  "jsx",
  "markdown",
  "python",
  "rust",
  "sql",
  "text",
  "tsx",
  "typescript",
  "yaml",
]);

const languageAliases: Record<string, string> = {
  js: "javascript",
  shell: "bash",
  shellscript: "bash",
  md: "markdown",
  py: "python",
  sh: "bash",
  ts: "typescript",
  yml: "yaml",
};

let highlighterPromise: Promise<HighlighterCore> | null = null;

async function createMarkdownHighlighter() {
  const [
    { createHighlighterCore },
    { createJavaScriptRegexEngine },
    githubDark,
    githubLight,
    gruvboxDark,
    gruvboxLight,
    dracula,
    nord,
    rosePine,
    rosePineDawn,
    bash,
    css,
    go,
    html,
    java,
    javascript,
    json,
    jsx,
    markdown,
    python,
    rust,
    sql,
    tsx,
    typescript,
    yaml,
  ] = await Promise.all([
    import("shiki/core"),
    import("shiki/engine/javascript"),
    import("shiki/themes/github-dark.mjs"),
    import("shiki/themes/github-light.mjs"),
    import("shiki/themes/gruvbox-dark-medium.mjs"),
    import("shiki/themes/gruvbox-light-medium.mjs"),
    import("shiki/themes/dracula.mjs"),
    import("shiki/themes/nord.mjs"),
    import("shiki/themes/rose-pine.mjs"),
    import("shiki/themes/rose-pine-dawn.mjs"),
    import("shiki/langs/bash.mjs"),
    import("shiki/langs/css.mjs"),
    import("shiki/langs/go.mjs"),
    import("shiki/langs/html.mjs"),
    import("shiki/langs/java.mjs"),
    import("shiki/langs/javascript.mjs"),
    import("shiki/langs/json.mjs"),
    import("shiki/langs/jsx.mjs"),
    import("shiki/langs/markdown.mjs"),
    import("shiki/langs/python.mjs"),
    import("shiki/langs/rust.mjs"),
    import("shiki/langs/sql.mjs"),
    import("shiki/langs/tsx.mjs"),
    import("shiki/langs/typescript.mjs"),
    import("shiki/langs/yaml.mjs"),
  ]);

  return createHighlighterCore({
    engine: createJavaScriptRegexEngine(),
    themes: [
      githubDark.default,
      githubLight.default,
      gruvboxDark.default,
      gruvboxLight.default,
      dracula.default,
      nord.default,
      rosePine.default,
      rosePineDawn.default,
    ],
    langs: [
      bash.default,
      css.default,
      go.default,
      html.default,
      java.default,
      javascript.default,
      json.default,
      jsx.default,
      markdown.default,
      python.default,
      rust.default,
      sql.default,
      tsx.default,
      typescript.default,
      yaml.default,
    ],
  });
}

function getMarkdownHighlighter() {
  highlighterPromise ??= createMarkdownHighlighter();
  return highlighterPromise;
}

function normalizeLanguage(lang?: string) {
  if (!lang) return "text";

  const normalized = languageAliases[lang] ?? lang;
  return supportedLanguages.has(normalized) ? normalized : "text";
}

function useCodeTheme() {
  const { theme, resolvedColorMode } = useTheme();
  return theme.shiki[resolvedColorMode] ?? `github-${resolvedColorMode}`;
}

export function PlainCodeBlock({ code, lang }: { code: string; lang?: string }) {
  return (
    <div className="my-4 overflow-hidden rounded-md border bg-card">
      {lang && (
        <div className="border-b bg-muted px-3 py-1.5 text-[0.65rem] font-semibold uppercase tracking-[0.16em] text-muted-foreground">
          {lang}
        </div>
      )}
      <pre className="overflow-x-auto p-4 text-[0.82rem] leading-6">
        <code>{code}</code>
      </pre>
    </div>
  );
}

type HighlightedCode = {
  key: string;
  html: string;
};

export function CodeBlock({ code, lang }: { code: string; lang?: string }) {
  const theme = useCodeTheme();
  const highlightKey = `${code}\u0000${lang}\u0000${theme}`;
  const [highlightedCode, setHighlightedCode] = useState<HighlightedCode | null>(null);

  useEffect(() => {
    let mounted = true;
    const shikiLang = normalizeLanguage(lang);

    async function highlight() {
      const highlighter = await getMarkdownHighlighter();

      const highlighted = highlighter.codeToHtml(code, {
        lang: shikiLang,
        theme,
      });

      if (mounted) setHighlightedCode({ key: highlightKey, html: highlighted });
    }

    void highlight().catch(() => {});

    return () => {
      mounted = false;
    };
  }, [code, lang, theme, highlightKey]);

  if (highlightedCode?.key !== highlightKey) return <PlainCodeBlock code={code} lang={lang} />;

  return (
    <div className="my-4 overflow-hidden rounded-md border bg-card">
      {lang && (
        <div className="border-b bg-muted px-3 py-1.5 text-[0.65rem] font-semibold uppercase tracking-[0.16em] text-muted-foreground">
          {lang}
        </div>
      )}
      <div
        className="[&_.shiki]:m-0 [&_.shiki]:overflow-x-auto [&_.shiki]:bg-transparent! [&_.shiki]:p-4 [&_.shiki]:text-[0.82rem] [&_.shiki]:leading-6 [&_.shiki_code]:font-mono"
        dangerouslySetInnerHTML={{ __html: highlightedCode.html }}
      />
    </div>
  );
}
