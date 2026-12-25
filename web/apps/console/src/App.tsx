import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { useEffect, useState } from "react";

import {
  NavigationMenu,
  NavigationMenuList,
  NavigationMenuItem,
  NavigationMenuLink,
} from "@wingman/core/components/core/navigation-menu";
import { Button } from "@wingman/core/components/core/button";
import { Badge } from "@wingman/core/components/core/badge";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@wingman/core/components/core/sheet";
import { ListIcon } from "@phosphor-icons/react";
import { CommandPalette } from "@/components/command-palette";
import { DaemonConnectionBanner } from "@/components/daemon-connection";
import { useDaemonConnection } from "@/components/daemon-connection-context";
import { navItems, sessionsWorkspace } from "@/lib/navigation";
import { client as wingman } from "@/lib/client";
import { cn } from "@/lib/utils";
import { PwaLifecycle } from "@/components/pwa";

type Client = { id: string; name: string };

function useCurrentClient(hasConnected: boolean, revision: number) {
  const [client, setClient] = useState<Client>();

  useEffect(() => {
    if (!hasConnected) return;
    let cancelled = false;
    void wingman.current
      .client()
      .then((current) => {
        if (!cancelled) setClient(current);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [hasConnected, revision]);

  return client;
}

function CurrentClientBadge({
  client,
  variant,
}: {
  client?: Client;
  variant: "ghost" | "secondary";
}) {
  const label = client?.name ?? client?.id ?? "Client";
  return (
    <Badge
      className="max-w-[32vw] truncate px-2.5 lg:max-w-48"
      variant={variant}
      title={client ? `Current Wingman client: ${client.id}` : "Current Wingman client"}
    >
      <span className="truncate">Client: {label}</span>
    </Badge>
  );
}

function NavLink({
  to,
  icon: Icon,
  label,
  className,
  onNavigate,
  workspace,
}: {
  to: string;
  icon: React.ComponentType<{ size?: number; className?: string }>;
  label: string;
  className?: string;
  onNavigate?: () => void;
  workspace?: string;
}) {
  const { location } = useRouterState();
  const isActive = location.pathname === to || location.pathname.startsWith(to + "/");

  return (
    <NavigationMenuItem>
      <NavigationMenuLink
        render={<Link to={to} search={to === "/sessions" ? { workspace } : {}} />}
        active={isActive}
        className={cn(
          "inline-flex min-h-9 items-center gap-1.5 rounded-sm px-2.5 text-sm font-medium hover:bg-accent hover:text-accent-foreground pointer-coarse:min-h-11",
          isActive && "bg-accent text-accent-foreground [&_svg]:text-link",
          className,
        )}
        onClick={onNavigate}
      >
        <Icon size={16} />
        {label}
      </NavigationMenuLink>
    </NavigationMenuItem>
  );
}

export default function App() {
  const { location } = useRouterState();
  const [navigationOpen, setNavigationOpen] = useState(false);
  const [lastWorkspace, setLastWorkspace] = useState<string>();
  const workspace = sessionsWorkspace(location.pathname, location.search.workspace, lastWorkspace);
  useEffect(() => {
    setLastWorkspace(workspace);
  }, [workspace]);
  const { revision, hasConnected } = useDaemonConnection();
  const client = useCurrentClient(hasConnected, revision);
  const isSessionDetail = /^\/sessions\/[^/]+$/.test(location.pathname);

  return (
    <div
      className={cn(
        "console-shell flex flex-col",
        isSessionDetail ? "console-session" : "min-h-dvh",
      )}
    >
      <PwaLifecycle />
      <CommandPalette workspace={workspace} />
      <DaemonConnectionBanner />
      {!isSessionDetail && (
        <>
          <header className="flex items-center justify-between gap-4 border-b px-4 py-3 lg:hidden">
            <Link to="/" className="flex items-center gap-3">
              <span className="font-semibold tracking-[0.25em]">WINGMAN</span>
            </Link>
            <div className="flex items-center gap-2">
              <CurrentClientBadge client={client} variant="secondary" />
              <Sheet open={navigationOpen} onOpenChange={setNavigationOpen}>
                <SheetTrigger
                  render={
                    <Button variant="outline" size="icon" aria-label="Open navigation">
                      <ListIcon />
                    </Button>
                  }
                />
                <SheetContent className="w-full max-w-sm gap-6">
                  <SheetHeader>
                    <SheetTitle>Navigation</SheetTitle>
                  </SheetHeader>
                  <NavigationMenu aria-label="Console" orientation="vertical">
                    <NavigationMenuList className="flex-col items-stretch gap-2">
                      {navItems.map((item) => (
                        <NavLink
                          key={item.to}
                          {...item}
                          workspace={workspace}
                          className="w-full justify-start text-sm"
                          onNavigate={() => setNavigationOpen(false)}
                        />
                      ))}
                    </NavigationMenuList>
                  </NavigationMenu>
                </SheetContent>
              </Sheet>
            </div>
          </header>
          <header className="hidden border-b lg:block">
            <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-8 py-4">
              <div className="flex items-center gap-5">
                <Link to="/">
                  <span className="font-semibold tracking-[0.25em]">WINGMAN</span>
                </Link>
                <NavigationMenu aria-label="Console">
                  <NavigationMenuList>
                    {navItems.map((item) => (
                      <NavLink key={item.to} {...item} workspace={workspace} />
                    ))}
                  </NavigationMenuList>
                </NavigationMenu>
              </div>
              <CurrentClientBadge client={client} variant="ghost" />
            </div>
          </header>
        </>
      )}
      <main className="flex-1 min-h-0">{hasConnected && <Outlet key={revision} />}</main>
    </div>
  );
}
