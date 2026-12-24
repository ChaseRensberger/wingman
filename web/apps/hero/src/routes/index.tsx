import { createFileRoute } from "@tanstack/react-router";
import { useState } from "react";
import {
  CheckIcon,
  CopyIcon,
  GraphIcon,
  PuzzlePieceIcon,
  ShieldCheckIcon,
  SlidersHorizontalIcon,
  StackIcon,
  WarningCircleIcon,
  WaveformIcon,
} from "@phosphor-icons/react";
import { Button } from "@wingman/core/components/core/button";
import { Card } from "@wingman/core/components/core/card";
import { Markdown } from "@wingman/core/components/core/markdown";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@wingman/core/components/core/tabs";
import WingmanIcon from "../assets/WingmanBlue.png";
import { ASCIILOGO } from "../components/ascii-logo";
import { LatestRelease } from "../components/latest-release";

export const Route = createFileRoute("/")({
  component: RouteComponent,
});

function RouteComponent() {
  return <Hero />;
}

const SERVER_COMMAND = "curl -fsSL https://wingman.actor/install | bash";
const ENABLE_COMMAND = "wingman service start";
const GITHUB_URL = "https://github.com/chaserensberger/wingman";
const DOCS_URL = "https://docs.wingman.actor";
// const ISSUE_URL = "https://github.com/chaserensberger/wingman/issues/new";
// const DISCORD_URL = "https://discord.gg/Mw4KURek3Q";
const WINGMAN_API_EXAMPLE = `\`\`\`bash
wingman api createSession -d '{"title":"First session"}'
\`\`\``;
const HTTP_API_EXAMPLE = `\`\`\`bash
curl -sS -X POST "$WINGMAN_URL/sessions" \\
  -u "$WINGMAN_AUTH" \\
  -H "Content-Type: application/json" \\
  -d '{"title":"First session"}'
\`\`\``;
const TYPESCRIPT_SDK_EXAMPLE = `\`\`\`bash
npm install @wingman-actor/client@VERSION
\`\`\`

\`\`\`typescript
import { createWingmanClient } from "@wingman-actor/client";

const client = createWingmanClient({
  baseUrl: process.env.WINGMAN_URL!,
  username: process.env.WINGMAN_USERNAME,
  password: process.env.WINGMAN_PASSWORD,
});

const session = await client.sessions.create({ title: "First session" });
\`\`\``;
const GO_SDK_EXAMPLE = `\`\`\`bash
go get github.com/chaserensberger/wingman/client@VERSION
\`\`\`

\`\`\`go
package main

import (
  "context"
  "log"

  "github.com/chaserensberger/wingman/client"
)

func main() {
  ctx := context.Background()
  wingman, err := client.NewLocal(ctx)
  if err != nil {
    log.Fatal(err)
  }

  title := "First session"
  _, err = wingman.CreateSessionWithResponse(
    ctx, nil, client.CreateSessionRequest{Title: &title},
  )
  if err != nil {
    log.Fatal(err)
  }
}
\`\`\``;
const FEATURES = [
  {
    icon: GraphIcon,
    title: "Shared server",
    description:
      "Connect multiple applications to one Wingman server. Each can keep its own sessions and workspaces.",
  },
  {
    icon: StackIcon,
    title: "Multi-provider support",
    description: "Use models from Anthropic, OpenAI, Google, and other providers through one API.",
  },
  {
    icon: ShieldCheckIcon,
    title: "Tool permissions",
    description: "Choose which actions agents can take and which need your approval.",
  },
  {
    icon: WaveformIcon,
    title: "Event streams",
    description: "Follow a session live or replay saved events from where you left off.",
  },
  {
    icon: SlidersHorizontalIcon,
    title: "Model switching",
    description: "Switch models mid-conversation without losing the session history.",
  },
  {
    icon: PuzzlePieceIcon,
    title: "Plugins",
    description: "Add custom tools, connect new providers, or change how agents handle prompts.",
  },
];

function CopyCommand({ command, label }: { command: string; label: string }) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    await navigator.clipboard.writeText(command);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <div className="grid grid-cols-[1fr_auto] items-center gap-x-3 gap-y-1 px-4 py-3 sm:grid-cols-[5rem_1fr_auto] sm:px-5">
      <span className="font-mono text-xs text-muted-foreground">{label}</span>
      <code className="col-start-1 min-w-0 text-xs [overflow-wrap:anywhere] sm:col-start-2 sm:text-sm">
        <span aria-hidden="true" className="mr-2 select-none text-primary">
          $
        </span>
        {command}
      </code>
      <Button
        variant="ghost"
        size="icon-sm"
        onClick={handleCopy}
        className="col-start-2 row-span-2 row-start-1 text-muted-foreground sm:col-start-3 sm:row-span-1"
        aria-label={`Copy ${label.toLowerCase()} command`}
      >
        {copied ? (
          <CheckIcon className="size-4 text-green-500" weight="bold" />
        ) : (
          <CopyIcon className="size-4" />
        )}
      </Button>
    </div>
  );
}

function InstallSection() {
  return (
    <div className="mx-auto mt-10 max-w-2xl space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-mono text-xs uppercase tracking-widest">Quickstart</p>
        <LatestRelease />
      </div>
      <div className="divide-y rounded-lg border bg-card shadow-sm">
        <CopyCommand label="Install" command={SERVER_COMMAND} />
        <CopyCommand label="Start" command={ENABLE_COMMAND} />
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 text-sm">
        <p className="text-muted-foreground">
          Linux with systemd or macOS with launchd · x86_64 and ARM64
        </p>
        <a
          className="font-medium text-primary hover:underline"
          href={`${DOCS_URL}/start-here/quickstart/#connect-a-provider`}
        >
          Connect a provider →
        </a>
      </div>
    </div>
  );
}

function SectionHeader({ title, markerId }: { title: string; markerId: string }) {
  return (
    <h2 className="mb-5 flex items-center gap-4 text-2xl font-semibold tracking-tight sm:text-3xl">
      <span aria-hidden="true" className="font-mono text-xs tracking-wide text-primary">
        [{markerId}]
      </span>
      {title}
    </h2>
  );
}

function FeaturesSection() {
  return (
    <section className="px-6 py-8 border-b space-y-4 sm:px-12">
      <SectionHeader title="Features" markerId="01" />
      <div className="grid gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-2 lg:grid-cols-3">
        {FEATURES.map((feature) => (
          <div key={feature.title} className="bg-background p-6">
            <feature.icon aria-hidden="true" className="mb-5 size-6 text-primary" />
            <h3 className="mb-1 font-semibold">{feature.title}</h3>
            <p className="text-sm leading-relaxed text-muted-foreground">{feature.description}</p>
          </div>
        ))}
      </div>
    </section>
  );
}

function DurableExecutionSection() {
  return (
    <section className="px-6 py-8 border-b space-y-4 sm:px-12">
      <SectionHeader title="Durable execution" markerId="02" />
      <p className="max-w-3xl text-sm text-muted-foreground">
        Saved sessions keep work running after a client disconnects. After a server restart, queued
        runs continue and interrupted runs recover when Wingman can safely resume them.
      </p>
      <div className="grid gap-3 lg:grid-cols-[1.35fr_1fr]">
        <Card size="sm" className="gap-0 overflow-hidden p-0 text-xs">
          <div className="flex items-center justify-between border-b px-5 py-3 font-mono text-muted-foreground">
            <span>Example run</span>
            <span className="flex items-center gap-1 text-success">
              <CheckIcon weight="bold" />
              Completed
            </span>
          </div>
          <div className="space-y-5 p-5">
            <ExecutionRow state="01" title="Queued" detail="Prompt, agent, and model saved" />
            <ExecutionRow
              state="02"
              title="Model attempt"
              detail="anthropic/claude-sonnet-5-6 · 1,248 tokens"
            />
            <ExecutionRow state="03" title="Tool use" detail="bash · authorized · completed" />
            <ExecutionRow
              state="04"
              title="Completed"
              detail="Run and final message saved together"
              active
            />
          </div>
        </Card>
        <div className="space-y-4 py-4 lg:p-6">
          <h3 className="font-semibold">After a restart</h3>
          <ul className="space-y-3 text-sm text-muted-foreground">
            <li className="flex gap-2">
              <CheckIcon className="mt-1 shrink-0 text-primary" />
              <span>Queued runs continue.</span>
            </li>
            <li className="flex gap-2">
              <CheckIcon className="mt-1 shrink-0 text-primary" />
              <span>Saved results are reused. Eligible interrupted calls can run again.</span>
            </li>
            <li className="flex gap-2">
              <WarningCircleIcon className="mt-1 shrink-0 text-warning" />
              <span>
                If a tool's effects are unknown and it cannot safely repeat, recovery stops.
              </span>
            </li>
          </ul>
        </div>
      </div>
    </section>
  );
}

function ExecutionRow({
  state,
  title,
  detail,
  active = false,
}: {
  state: string;
  title: string;
  detail: string;
  active?: boolean;
}) {
  return (
    <div className="relative flex gap-4 text-sm not-last:before:absolute not-last:before:top-6 not-last:before:-bottom-5 not-last:before:left-3 not-last:before:border-l">
      <div
        className={`flex size-6 shrink-0 items-center justify-center rounded-full border font-mono text-[0.625rem] ${active ? "border-primary bg-primary/10 text-primary" : "text-muted-foreground"}`}
      >
        {state}
      </div>
      <div className="min-w-0 pt-0.5">
        <p className="font-medium text-foreground">{title}</p>
        <p className="mt-1 text-xs text-muted-foreground [overflow-wrap:anywhere]">{detail}</p>
      </div>
    </div>
  );
}

function ConnectSection() {
  return (
    <section className="px-6 py-8 border-b space-y-4 sm:px-12">
      <SectionHeader title="Start building" markerId="03" />
      <p className="text-sm text-muted-foreground">
        Create a session on your running Wingman server. The CLI and Go examples use the local
        service credentials automatically.
      </p>
      <Tabs defaultValue="wingman-cli">
        <TabsList className="mb-3">
          <TabsTrigger value="wingman-cli">CLI</TabsTrigger>
          <TabsTrigger value="http">HTTP</TabsTrigger>
          <TabsTrigger value="typescript">TypeScript</TabsTrigger>
          <TabsTrigger value="go">Go</TabsTrigger>
        </TabsList>
        <TabsContent value="wingman-cli">
          <div className="space-y-4">
            <Markdown>{WINGMAN_API_EXAMPLE}</Markdown>
            <a
              href={`${DOCS_URL}/reference/cli/#api-command`}
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              Read the docs -&gt;
            </a>
          </div>
        </TabsContent>
        <TabsContent value="http">
          <div className="space-y-4">
            <p className="text-sm text-muted-foreground">
              <a
                href={`${DOCS_URL}/concepts/authentication#direct-http-requests`}
                className="text-primary underline-offset-4 hover:underline"
              >
                Load your server URL and credentials
              </a>{" "}
              before running this example.
            </p>
            <Markdown>{HTTP_API_EXAMPLE}</Markdown>
            <a
              href={`${DOCS_URL}/build-clients/http-api-basics`}
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              Read the docs -&gt;
            </a>
          </div>
        </TabsContent>
        <TabsContent value="typescript">
          <div className="space-y-4">
            <p className="text-sm text-muted-foreground">
              Replace <code>VERSION</code> with your server version, without the leading{" "}
              <code>v</code>. Set <code>WINGMAN_URL</code>, <code>WINGMAN_USERNAME</code>, and{" "}
              <code>WINGMAN_PASSWORD</code> in your Node.js or Bun environment. The{" "}
              <a
                href={`${DOCS_URL}/build-clients/typescript-sdk#connect`}
                className="text-primary underline-offset-4 hover:underline"
              >
                SDK connection guide
              </a>{" "}
              shows how to load them from the local managed service.
            </p>
            <Markdown>{TYPESCRIPT_SDK_EXAMPLE}</Markdown>
            <a
              href={`https://www.npmjs.com/package/@wingman-actor/client`}
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              NPM Package -&gt;
            </a>
            <br />
            <a
              href={`${DOCS_URL}/build-clients/typescript-sdk`}
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              Read the docs -&gt;
            </a>
          </div>
        </TabsContent>
        <TabsContent value="go">
          <div className="space-y-4">
            <p className="text-sm text-muted-foreground">
              Replace <code>VERSION</code> with your server version, including the leading{" "}
              <code>v</code>. Run <code>wingman version</code> to read it.
            </p>
            <Markdown>{GO_SDK_EXAMPLE}</Markdown>

            <a
              href={`https://pkg.go.dev/github.com/chaserensberger/wingman/client`}
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              Go Package -&gt;
            </a>
            <br />
            <a
              href={`${DOCS_URL}/build-clients/go-sdk`}
              className="text-sm text-primary underline-offset-4 hover:underline"
            >
              Read the docs -&gt;
            </a>
          </div>
        </TabsContent>
      </Tabs>
    </section>
  );
}

/* function OperationsSection() {
	return (
		<section className="px-6 py-8 border-b space-y-4 sm:px-12">
			<SectionHeader title="Observability" markerId="07" />
			<p className="max-w-3xl text-sm text-muted-foreground">
				Use the daemon API to see where work is waiting, why an event client disconnected, and whether an external plugin is healthy.
			</p>
			<div className="overflow-hidden border bg-card font-mono text-xs">
				<div className="border-b px-4 py-3 text-muted-foreground">OPERATOR SURFACES</div>
				<div className="grid divide-y sm:grid-cols-3 sm:divide-x sm:divide-y-0">
					<ObservabilityItem endpoint="/diagnostics" question="Is the daemon under pressure?" detail="Queued and active runs, execution scopes, event subscriber backlog, and aggregate plugin health." />
					<ObservabilityItem endpoint="/rpc-plugins" question="Which plugin failed?" detail="Plugin status, process details, and recent diagnostics for each external plugin." />
					<ObservabilityItem endpoint="/logs" question="What happened recently?" detail="A bounded buffer of recent daemon log entries for local diagnosis." />
				</div>
			</div>
		</section>
	)
}

function ObservabilityItem({ endpoint, question, detail }: { endpoint: string; question: string; detail: string }) {
	return (
		<div className="space-y-3 p-4">
			<p className="text-primary">GET {endpoint}</p>
			<p className="font-sans font-semibold text-foreground">{question}</p>
			<p className="font-sans text-sm text-muted-foreground">{detail}</p>
		</div>
	)
}

function ComingSoonSection() {
	return (
		<section className="px-6 py-8 border-b space-y-4 sm:px-12">
			<div>
				<SectionHeader title="Coming Soon" markerId="08" />
				<p className="text-sm text-muted-foreground mb-4">Also many more things that aren't listed.</p>
			</div>
			<div className="grid auto-rows-fr gap-3 sm:grid-cols-2">
				<div className="h-full rounded-sm border bg-card p-4">
					<h3 className="font-semibold">Plugin Registry</h3>
					<p className="mt-1 text-sm text-muted-foreground">Discover and install community plugins from a shared registry.</p>
				</div>

				<div className="h-full rounded-sm border bg-card p-4">
					<h3 className="font-semibold">TypeScript SDK/OpenAPI Spec</h3>
					<p className="mt-1 text-sm text-muted-foreground">I want to make sure you can use Wingman in any language you would like.</p>
				</div>

				<div className="h-full rounded-sm border bg-card p-4">
					<h3 className="font-semibold">Scheduling</h3>
					<p className="mt-1 text-sm text-muted-foreground">Add Wingman agents to a trigger schedule for things like automatic triage.</p>
				</div>
			</div>
			<div className='flex items-center gap-2'>
				<span>Something missing?</span>
				<a href={ISSUE_URL} target="_blank" rel="noreferrer" className="inline-block">
					<Button>Open An Issue -&gt;</Button>
				</a>
			</div>
		</section>
	);
} */

function NavLink(navItem: { name: string; url: string }) {
  return (
    <a
      href={navItem.url}
      className="text-muted-foreground hover:text-foreground transition-colors hover:underline hover:underline-offset-4"
    >
      {navItem.name}
    </a>
  );
}

function Hero() {
  return (
    <main className="hero-page mx-auto min-h-screen max-w-6xl border-x">
      <nav className="sticky-header-glass sticky top-0 z-50 flex items-center justify-between border-b px-5 py-3 sm:px-12">
        <a href="/" className="flex items-center gap-2 text-lg font-semibold tracking-tight">
          <img src={WingmanIcon} alt="" className="size-9" />
          Wingman
        </a>
        <div className="flex items-center gap-5 text-sm font-medium sm:gap-8">
          <NavLink name="GitHub" url={GITHUB_URL} />
          <NavLink name="Docs" url={DOCS_URL} />
        </div>
      </nav>
      <section className="hero-intro relative isolate border-b pb-9 pt-14 sm:pt-20 sm:pb-12">
        <div aria-hidden="true" className="text-[min(2.2vw,1.05rem)]">
          <ASCIILOGO />
        </div>
        <div className="px-5 sm:px-12">
          <h1 className="mt-7 text-center text-3xl font-semibold tracking-tight text-balance sm:text-4xl">
            <span className="sr-only">Wingman: </span>An open-source, general-purpose agent harness
          </h1>
          <p className="mx-auto mt-4 max-w-xl text-center leading-relaxed text-pretty text-muted-foreground sm:text-lg">
            Run agents on your machine or server. One binary includes the CLI, web Console, and HTTP
            API. Connect your own application or embed Wingman in Go.
          </p>
          <aside className="mx-auto mt-8 flex max-w-2xl items-center gap-3 rounded-lg border border-warning/50 bg-warning/10 px-5 py-4">
            <WarningCircleIcon
              aria-hidden="true"
              weight="fill"
              className="size-6 shrink-0 text-warning"
            />
            <div>
              <strong>Wingman is not production ready.</strong>
              <p className="text-sm">APIs and data models may change between releases.</p>
            </div>
          </aside>
          <InstallSection />
        </div>
      </section>
      <FeaturesSection />
      <DurableExecutionSection />
      <ConnectSection />
    </main>
  );
}
