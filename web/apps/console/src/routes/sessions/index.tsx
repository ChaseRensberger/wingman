import { Empty, EmptyDescription } from "@wingman/core/components/core/empty";
import { useEffect, useMemo, useState } from "react";
import { useForm } from "@tanstack/react-form";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import {
  CheckIcon,
  CaretLeftIcon,
  DotsThreeVerticalIcon,
  FolderIcon,
  MagnifyingGlassIcon,
  PencilSimpleIcon,
  PlusIcon,
  TrashIcon,
  XIcon,
} from "@phosphor-icons/react";

import { PageBreadcrumb } from "@/components/page-breadcrumb";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@wingman/core/components/core/alert-dialog";
import { Button } from "@wingman/core/components/core/button";
import { Card } from "@wingman/core/components/core/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@wingman/core/components/core/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@wingman/core/components/core/dropdown-menu";
import { Input } from "@wingman/core/components/core/input";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@wingman/core/components/core/field";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@wingman/core/components/core/table";
import { Spinner } from "@wingman/core/components/core/spinner";
import { client, moveSession, purgeSession, renameSession } from "@/lib/client";
import { showErrorToast } from "@/lib/toast";
import type { SessionSummary, Workspace } from "@/lib/types";
import type { DirectoryListing } from "@/lib/types";
import { cn, timeAgo, workspaceColor } from "@/lib/utils";
import { queryKeys, sessionsQuery, workspacesQuery } from "@/lib/queries";

type SessionsSearch = {
  workspace?: string;
};

const workspaceFormSchema = z.object({
  name: z.string().trim().min(1, "Name is required."),
  path: z.string(),
});

const sessionFormSchema = z.object({
  title: z.string(),
  workDir: z.string(),
});

const emptySessions: SessionSummary[] = [];
const emptyWorkspaces: Workspace[] = [];

export const Route = createFileRoute("/sessions/")({
  validateSearch: (search: Record<string, unknown>): SessionsSearch => ({
    workspace: typeof search.workspace === "string" ? search.workspace : undefined,
  }),
  component: SessionsPage,
});

function displayPath(path: string) {
  if (!path) return "No directory";
  if (path.length <= 56) return path;
  return `...${path.slice(-53)}`;
}

function SessionsPage() {
  const navigate = useNavigate();
  const { workspace: workspaceFilter } = Route.useSearch();
  const queryClient = useQueryClient();
  const workspacesResult = useQuery(workspacesQuery);
  const sessionsResult = useQuery({ ...sessionsQuery, refetchInterval: 2_000 });
  const workspaces = workspacesResult.data ?? emptyWorkspaces;
  const sessions = sessionsResult.data ?? emptySessions;
  const loading = workspacesResult.isPending || sessionsResult.isPending;
  const [search, setSearch] = useState("");

  const [workspaceMenuFilter, setWorkspaceMenuFilter] = useState("");
  const [workspaceDialogOpen, setWorkspaceDialogOpen] = useState(false);
  const [editingWorkspace, setEditingWorkspace] = useState<Workspace | null>(null);
  const [directoryPickerOpen, setDirectoryPickerOpen] = useState(false);
  const [directoryListing, setDirectoryListing] = useState<DirectoryListing | null>(null);
  const [directoryPickerPath, setDirectoryPickerPath] = useState("");
  const [directoryFilter, setDirectoryFilter] = useState("");
  const [directoryPickerError, setDirectoryPickerError] = useState("");
  const [loadingDirectories, setLoadingDirectories] = useState(false);
  const [savingWorkspace, setSavingWorkspace] = useState(false);
  const [deleteWorkspace, setDeleteWorkspace] = useState<Workspace | null>(null);
  const [deletingWorkspaceId, setDeletingWorkspaceId] = useState("");

  const [editingSession, setEditingSession] = useState<SessionSummary | null>(null);
  const [savingSession, setSavingSession] = useState(false);
  const [deleteSession, setDeleteSession] = useState<SessionSummary | null>(null);
  const [deletingSessionId, setDeletingSessionId] = useState("");

  useEffect(() => {
    const error = workspacesResult.error ?? sessionsResult.error;
    if (error) showErrorToast(error);
  }, [sessionsResult.error, workspacesResult.error]);

  const workspaceForm = useForm({
    defaultValues: { name: "", path: "" },
    validators: {
      onBlur: workspaceFormSchema,
      onSubmit: workspaceFormSchema,
    },
    onSubmit: async ({ value }) => {
      setSavingWorkspace(true);
      try {
        const payload = { name: value.name.trim(), path: value.path.trim() };
        let saved: Workspace;
        if (editingWorkspace) {
          saved = (await client.workspaces.update(editingWorkspace.id, payload)) as Workspace;
        } else {
          saved = (await client.workspaces.create(payload)) as Workspace;
          setWorkspaceFilter(saved.id);
        }
        await refreshData();
        setWorkspaceDialogOpen(false);
      } catch (err) {
        showErrorToast(err);
      } finally {
        setSavingWorkspace(false);
      }
    },
  });

  const sessionForm = useForm({
    defaultValues: { title: "", workDir: "" },
    validators: {
      onBlur: sessionFormSchema,
      onSubmit: sessionFormSchema,
    },
    onSubmit: async ({ value }) => {
      if (!editingSession) return;
      setSavingSession(true);
      try {
        let updated = editingSession;
        const title = value.title.trim();
        const workDir = value.workDir.trim();
        if (title !== (updated.title ?? "")) updated = await renameSession(updated, title);
        if (workDir !== (updated.work_dir ?? "")) updated = await moveSession(updated, workDir);
        queryClient.setQueryData<SessionSummary[]>(queryKeys.sessions, (previous = []) =>
          previous.map((session) => (session.id === updated.id ? updated : session)),
        );
        setEditingSession(null);
      } catch (err) {
        showErrorToast(err);
      } finally {
        setSavingSession(false);
      }
    },
  });

  const workspacesById = useMemo(
    () => new Map(workspaces.map((workspace) => [workspace.id, workspace])),
    [workspaces],
  );
  const selectedWorkspace =
    workspaceFilter && workspaceFilter !== "none"
      ? (workspacesById.get(workspaceFilter) ?? null)
      : null;
  const workspaceCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const session of sessions) {
      if (session.workspace_id)
        counts.set(session.workspace_id, (counts.get(session.workspace_id) ?? 0) + 1);
    }
    return counts;
  }, [sessions]);
  const noWorkspaceCount = sessions.filter((session) => !session.workspace_id).length;

  const filteredWorkspaces = workspaces.filter((workspace) => {
    const haystack = `${workspace.name} ${workspace.path}`.toLowerCase();
    return haystack.includes(workspaceMenuFilter.toLowerCase());
  });
  const filteredSessions = sessions
    .filter((session) => {
      if (workspaceFilter === "none") return !session.workspace_id;
      if (workspaceFilter) return session.workspace_id === workspaceFilter;
      return true;
    })
    .filter((session) => {
      const workspace = session.workspace_id ? workspacesById.get(session.workspace_id) : null;
      const haystack =
        `${session.title || ""} ${session.id} ${session.work_dir || ""} ${workspace?.name || ""}`.toLowerCase();
      return haystack.includes(search.toLowerCase());
    })
    .sort((a, b) => (b.updated_at || b.created_at).localeCompare(a.updated_at || a.created_at));

  async function refreshData() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.workspaces }),
      queryClient.invalidateQueries({ queryKey: queryKeys.sessions }),
    ]);
  }

  function setWorkspaceFilter(workspace?: string) {
    navigate({ to: "/sessions", search: workspace ? { workspace } : {} });
  }

  function handleCreate() {
    navigate({
      to: "/sessions/$sessionId",
      params: { sessionId: "new" },
      search: selectedWorkspace ? { workspace: selectedWorkspace.id } : {},
    });
  }

  function openCreateWorkspace() {
    setEditingWorkspace(null);
    workspaceForm.reset();
    setWorkspaceDialogOpen(true);
  }

  function openEditWorkspace(workspace: Workspace) {
    setEditingWorkspace(workspace);
    workspaceForm.reset({ name: workspace.name, path: workspace.path });
    setWorkspaceDialogOpen(true);
  }

  function openEditSession(session: SessionSummary) {
    setEditingSession(session);
    sessionForm.reset({ title: session.title || "", workDir: session.work_dir || "" });
  }

  async function loadDirectories(path = "") {
    setLoadingDirectories(true);
    setDirectoryPickerError("");
    try {
      const listing = (await client.filesystem.directories(path || undefined)) as DirectoryListing;
      setDirectoryListing(listing);
      setDirectoryPickerPath(listing.path);
    } catch (err) {
      setDirectoryPickerError(
        err instanceof Error ? err.message : "Could not open this directory.",
      );
    } finally {
      setLoadingDirectories(false);
    }
  }

  function openDirectoryPicker() {
    setDirectoryFilter("");
    setDirectoryPickerOpen(true);
    void loadDirectories(workspaceForm.state.values.path || "~");
  }

  async function handleDeleteWorkspace() {
    if (!deleteWorkspace) return;
    setDeletingWorkspaceId(deleteWorkspace.id);
    try {
      await client.workspaces.delete(deleteWorkspace.id);
      if (workspaceFilter === deleteWorkspace.id) setWorkspaceFilter();
      await refreshData();
      setDeleteWorkspace(null);
      setWorkspaceDialogOpen(false);
    } catch (err) {
      showErrorToast(err);
    } finally {
      setDeletingWorkspaceId("");
    }
  }

  async function handleDeleteSession() {
    if (!deleteSession) return;
    setDeletingSessionId(deleteSession.id);
    try {
      await purgeSession(deleteSession);
      queryClient.setQueryData<SessionSummary[]>(queryKeys.sessions, (previous = []) =>
        previous.filter((session) => session.id !== deleteSession.id),
      );
      setDeleteSession(null);
    } catch (err) {
      showErrorToast(err);
    } finally {
      setDeletingSessionId("");
    }
  }

  const selectedWorkspaceColor = selectedWorkspace
    ? workspaceColor(selectedWorkspace.id)
    : "bg-muted-foreground";
  const visibleDirectories =
    directoryListing?.entries.filter((entry) =>
      entry.name.toLowerCase().includes(directoryFilter.toLowerCase()),
    ) ?? [];

  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-8 sm:py-10">
      <div className="mb-4">
        <PageBreadcrumb items={[{ label: "Sessions" }]} />
      </div>

      {loading ? (
        <div className="flex items-center gap-3 py-8 text-sm text-muted-foreground">
          <Spinner className="[&_svg]:size-6" />
          <span>Loading...</span>
        </div>
      ) : (
        <div className="space-y-4">
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-3">
              <div className="flex min-w-0 items-center gap-1">
                <DropdownMenu>
                  <DropdownMenuTrigger
                    render={
                      <Button
                        variant="outline"
                        className="h-10 min-w-0 shrink gap-2 px-3 text-muted-foreground"
                      />
                    }
                  >
                    <FolderIcon />
                    <span className="hidden sm:inline">Workspace</span>
                    {selectedWorkspace ? (
                      <span className="flex min-w-0 items-center gap-2 text-foreground">
                        <span className={cn("size-2 rounded-sm", selectedWorkspaceColor)} />
                        <span className="truncate">{selectedWorkspace.name}</span>
                      </span>
                    ) : workspaceFilter === "none" ? (
                      <span className="normal-case tracking-normal text-foreground">None</span>
                    ) : (
                      <span className="normal-case tracking-normal text-foreground">All</span>
                    )}
                  </DropdownMenuTrigger>
                  <DropdownMenuContent className="w-80 max-w-[calc(100vw-2rem)] p-2" align="start">
                    <Input
                      className="mb-2 h-9"
                      aria-label="Filter workspaces"
                      placeholder="Filter workspaces..."
                      value={workspaceMenuFilter}
                      onChange={(e) => setWorkspaceMenuFilter(e.target.value)}
                    />
                    <DropdownMenuItem
                      className="min-h-9 justify-between"
                      onClick={() => setWorkspaceFilter()}
                    >
                      <span className="flex items-center gap-2">
                        <span className="size-2 rounded-sm bg-muted-foreground" />
                        All sessions
                      </span>
                      <span className="flex items-center gap-2 text-muted-foreground">
                        <span>{sessions.length}</span>
                        {!workspaceFilter && <CheckIcon className="size-4 text-link" />}
                      </span>
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      className="min-h-9 justify-between"
                      onClick={() => setWorkspaceFilter("none")}
                    >
                      <span className="flex items-center gap-2 italic text-muted-foreground">
                        <span className="size-2 rounded-sm border border-dashed" />
                        No workspace
                      </span>
                      <span className="flex items-center gap-2 text-muted-foreground">
                        <span>{noWorkspaceCount}</span>
                        {workspaceFilter === "none" && <CheckIcon className="size-4 text-link" />}
                      </span>
                    </DropdownMenuItem>
                    {filteredWorkspaces.length > 0 && <DropdownMenuSeparator />}
                    {filteredWorkspaces.map((workspace) => {
                      const color = workspaceColor(workspace.id);
                      return (
                        <DropdownMenuItem
                          key={workspace.id}
                          className="min-h-9 justify-between"
                          onClick={() => setWorkspaceFilter(workspace.id)}
                        >
                          <span className="flex min-w-0 items-center gap-2">
                            <span className={cn("size-2 rounded-sm", color)} />
                            <span className="truncate">{workspace.name}</span>
                            {!workspace.path && (
                              <span className="text-xs italic text-muted-foreground">
                                no directory
                              </span>
                            )}
                          </span>
                          <span className="flex items-center gap-2 text-muted-foreground">
                            <span>{workspaceCounts.get(workspace.id) ?? 0}</span>
                            {workspaceFilter === workspace.id && (
                              <CheckIcon className="size-4 text-link" />
                            )}
                          </span>
                        </DropdownMenuItem>
                      );
                    })}
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      className="min-h-9 text-muted-foreground"
                      onClick={openCreateWorkspace}
                    >
                      <PlusIcon className="size-4" />
                      New workspace
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
                {selectedWorkspace && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    onClick={() => setWorkspaceFilter()}
                    aria-label="Clear workspace filter"
                  >
                    <XIcon className="size-4" />
                  </Button>
                )}
              </div>

              <Button size="lg" onClick={handleCreate}>
                <PlusIcon />
                New session
              </Button>
            </div>

            <div className="relative">
              <MagnifyingGlassIcon className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                className="h-10 pl-9"
                aria-label="Search sessions"
                placeholder="Search sessions…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </div>
          </div>

          {selectedWorkspace && (
            <Card size="sm" className="flex-row gap-3 px-4 py-3 sm:items-center sm:justify-between">
              <div className="min-w-0 font-mono text-sm">
                <div className="flex min-w-0 items-center gap-2">
                  <span className={cn("size-2 rounded-sm", selectedWorkspaceColor)} />
                  <span className="font-semibold">{selectedWorkspace.name}</span>
                  <span className="truncate text-muted-foreground">
                    {displayPath(selectedWorkspace.path)}
                  </span>
                </div>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => openEditWorkspace(selectedWorkspace)}
              >
                <PencilSimpleIcon className="size-4" />
                Edit
              </Button>
            </Card>
          )}

          {filteredSessions.length === 0 ? (
            <Empty className="rounded-md border bg-card">
              <EmptyDescription>No sessions found.</EmptyDescription>
            </Empty>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Title</TableHead>
                  <TableHead className="hidden sm:table-cell">Workspace</TableHead>
                  <TableHead>Updated</TableHead>
                  <TableHead className="hidden lg:table-cell">Directory</TableHead>
                  <TableHead className="w-0">
                    <span className="sr-only">Actions</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredSessions.map((session) => {
                  const workspace = session.workspace_id
                    ? workspacesById.get(session.workspace_id)
                    : undefined;
                  const color = workspace ? workspaceColor(workspace.id) : "bg-muted-foreground";
                  return (
                    <TableRow
                      key={session.id}
                      className="cursor-pointer"
                      onClick={() =>
                        navigate({ to: "/sessions/$sessionId", params: { sessionId: session.id } })
                      }
                    >
                      <TableCell className="max-w-[42vw] font-medium sm:max-w-[320px]">
                        <span className="flex min-w-0 items-center gap-2">
                          {session.run_status === "running" && (
                            <Spinner label="Running" className="shrink-0" />
                          )}
                          <Link
                            to="/sessions/$sessionId"
                            params={{ sessionId: session.id }}
                            onClick={(event) => event.stopPropagation()}
                            className="min-w-0 truncate rounded-sm font-medium hover:underline focus-visible:-outline-offset-2"
                            title={session.title || session.id}
                          >
                            {session.title || session.id}
                          </Link>
                          {session.run_status === "queued" && (
                            <span className="shrink-0 text-xs font-normal text-muted-foreground">
                              Queued
                            </span>
                          )}
                        </span>
                      </TableCell>
                      <TableCell className="hidden max-w-[420px] sm:table-cell">
                        {workspace ? (
                          <div className="flex min-w-0 items-center gap-2">
                            <span className={cn("size-2 rounded-sm", color)} />
                            <span className="font-medium">{workspace.name}</span>
                          </div>
                        ) : (
                          <span className="italic text-muted-foreground">No workspace</span>
                        )}
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-muted-foreground">
                        {timeAgo(session.updated_at || session.created_at)}
                      </TableCell>
                      <TableCell className="hidden max-w-[320px] truncate text-muted-foreground lg:table-cell">
                        {session.work_dir || "-"}
                      </TableCell>
                      <TableCell className="w-0 text-right" onClick={(e) => e.stopPropagation()}>
                        <DropdownMenu>
                          <DropdownMenuTrigger
                            render={
                              <Button variant="ghost" size="icon-sm" aria-label="Session actions" />
                            }
                          >
                            <DotsThreeVerticalIcon className="size-4" />
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end" className="w-44">
                            <DropdownMenuItem onClick={() => openEditSession(session)}>
                              <PencilSimpleIcon className="size-4" />
                              Edit session
                            </DropdownMenuItem>
                            <DropdownMenuSeparator />
                            <DropdownMenuItem
                              variant="destructive"
                              onClick={() => setDeleteSession(session)}
                            >
                              <TrashIcon className="size-4" />
                              Delete session
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          )}
        </div>
      )}

      <Dialog
        open={workspaceDialogOpen}
        onOpenChange={(open) => !open && setWorkspaceDialogOpen(false)}
      >
        <DialogContent className="sm:max-w-2xl">
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              workspaceForm.handleSubmit();
            }}
            className="grid gap-4"
          >
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <FolderIcon className="size-4" />
                {editingWorkspace ? "Edit workspace" : "New workspace"}
              </DialogTitle>
              <DialogDescription>
                A workspace groups sessions and can set their initial working directory.
              </DialogDescription>
            </DialogHeader>
            <FieldGroup className="gap-3">
              <workspaceForm.Field
                name="name"
                children={(field) => (
                  <Field
                    className="gap-1"
                    data-invalid={field.state.meta.errors.length > 0 || undefined}
                  >
                    <FieldLabel
                      htmlFor="workspace-name"
                      className="text-xs uppercase tracking-[0.16em] text-muted-foreground"
                    >
                      Name <span aria-hidden="true">*</span>
                      <span className="sr-only"> required</span>
                    </FieldLabel>
                    <Input
                      id="workspace-name"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(e) => field.handleChange(e.target.value)}
                      placeholder="e.g. Research project"
                      aria-describedby={
                        field.state.meta.errors.length ? "workspace-name-error" : undefined
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FieldError
                      id="workspace-name-error"
                      errors={field.state.meta.errors as Array<{ message?: string }>}
                    />
                  </Field>
                )}
              />
              <workspaceForm.Field
                name="path"
                children={(field) => (
                  <Field
                    className="gap-1"
                    data-invalid={field.state.meta.errors.length > 0 || undefined}
                  >
                    <FieldLabel
                      htmlFor="workspace-directory"
                      className="text-xs uppercase tracking-[0.16em] text-muted-foreground"
                    >
                      Working directory
                    </FieldLabel>
                    <div className="flex gap-2">
                      <Input
                        id="workspace-directory"
                        value={field.state.value}
                        onBlur={field.handleBlur}
                        onChange={(e) => field.handleChange(e.target.value)}
                        placeholder="~/Projects/wingman"
                        aria-describedby={
                          field.state.meta.errors.length
                            ? "workspace-directory-description workspace-directory-error"
                            : "workspace-directory-description"
                        }
                        aria-invalid={field.state.meta.errors.length > 0}
                      />
                      <Button type="button" variant="outline" onClick={openDirectoryPicker}>
                        Browse
                      </Button>
                    </div>
                    <FieldDescription id="workspace-directory-description">
                      Optional. New sessions use this as their working directory.
                    </FieldDescription>
                    <FieldError
                      id="workspace-directory-error"
                      errors={field.state.meta.errors as Array<{ message?: string }>}
                    />
                  </Field>
                )}
              />
            </FieldGroup>
            <DialogFooter className="items-center sm:justify-between">
              {editingWorkspace ? (
                <Button
                  type="button"
                  variant="outline"
                  className="text-destructive hover:text-destructive"
                  onClick={() => setDeleteWorkspace(editingWorkspace)}
                  disabled={savingWorkspace}
                >
                  <TrashIcon className="size-4" />
                  Delete
                </Button>
              ) : (
                <span />
              )}
              <div className="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => setWorkspaceDialogOpen(false)}
                  disabled={savingWorkspace}
                >
                  Cancel
                </Button>
                <Button type="submit" aria-busy={savingWorkspace} disabled={savingWorkspace}>
                  {editingWorkspace ? "Save" : "Create"}
                </Button>
              </div>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={directoryPickerOpen} onOpenChange={setDirectoryPickerOpen}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <FolderIcon className="size-4" />
              Choose working directory
            </DialogTitle>
          </DialogHeader>
          <div className="grid gap-3">
            <div className="flex gap-2">
              <Input
                value={directoryPickerPath}
                onChange={(e) => setDirectoryPickerPath(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void loadDirectories(directoryPickerPath);
                  }
                }}
                aria-label="Directory path"
                placeholder="~/Projects"
              />
              <Button
                type="button"
                variant="outline"
                onClick={() => void loadDirectories(directoryPickerPath)}
                aria-busy={loadingDirectories}
                disabled={loadingDirectories}
              >
                Open
              </Button>
            </div>
            <Input
              value={directoryFilter}
              onChange={(e) => setDirectoryFilter(e.target.value)}
              aria-label="Filter directories"
              placeholder="Filter directories..."
            />
            {directoryPickerError ? (
              <p className="text-sm text-destructive">{directoryPickerError}</p>
            ) : null}
            <div className="max-h-80 overflow-y-auto rounded-md border">
              {directoryListing?.parent && (
                <Button
                  variant="ghost"
                  type="button"
                  className="h-auto min-h-10 w-full justify-start whitespace-normal break-all gap-2 border-b px-3 text-left text-sm hover:bg-muted"
                  onClick={() => {
                    setDirectoryFilter("");
                    void loadDirectories(directoryListing.parent!);
                  }}
                >
                  <CaretLeftIcon className="size-4" />
                  Parent directory
                </Button>
              )}
              {loadingDirectories ? (
                <p className="px-3 py-6 text-sm text-muted-foreground">Loading directories...</p>
              ) : visibleDirectories.length ? (
                visibleDirectories.map((entry) => (
                  <Button
                    variant="ghost"
                    key={entry.path}
                    type="button"
                    className="h-auto min-h-10 w-full justify-start whitespace-normal break-all gap-2 px-3 text-left text-sm hover:bg-muted"
                    onClick={() => {
                      setDirectoryFilter("");
                      void loadDirectories(entry.path);
                    }}
                  >
                    <FolderIcon className="size-4 text-muted-foreground" />
                    {entry.name}
                  </Button>
                ))
              ) : (
                <p className="px-3 py-6 text-sm text-muted-foreground">
                  {directoryFilter ? "No matching directories." : "No child directories."}
                </p>
              )}
            </div>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setDirectoryPickerOpen(false)}>
              Cancel
            </Button>
            <Button
              type="button"
              disabled={!directoryListing}
              onClick={() => {
                if (directoryListing) {
                  workspaceForm.setFieldValue("path", directoryListing.path);
                  setDirectoryPickerOpen(false);
                }
              }}
            >
              Use
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={editingSession !== null}
        onOpenChange={(open) => !open && setEditingSession(null)}
      >
        <DialogContent>
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              sessionForm.handleSubmit();
            }}
            className="grid gap-4"
          >
            <DialogHeader>
              <DialogTitle>Edit session</DialogTitle>
              <DialogDescription>
                Change the session name or working directory. Editing the directory removes any
                workspace link.
              </DialogDescription>
            </DialogHeader>
            <FieldGroup className="gap-3">
              <sessionForm.Field
                name="title"
                children={(field) => (
                  <Field
                    className="gap-1"
                    data-invalid={field.state.meta.errors.length > 0 || undefined}
                  >
                    <FieldLabel htmlFor="session-name" className="text-xs">
                      Name
                    </FieldLabel>
                    <Input
                      id="session-name"
                      placeholder="Session name"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(e) => field.handleChange(e.target.value)}
                      aria-describedby={
                        field.state.meta.errors.length ? "session-name-error" : undefined
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FieldError
                      id="session-name-error"
                      errors={field.state.meta.errors as Array<{ message?: string }>}
                    />
                  </Field>
                )}
              />
              <sessionForm.Field
                name="workDir"
                children={(field) => (
                  <Field
                    className="gap-1"
                    data-invalid={field.state.meta.errors.length > 0 || undefined}
                  >
                    <FieldLabel htmlFor="session-directory" className="text-xs">
                      Working directory
                    </FieldLabel>
                    <Input
                      id="session-directory"
                      placeholder="Optional working directory"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(e) => field.handleChange(e.target.value)}
                      aria-describedby={
                        field.state.meta.errors.length
                          ? "session-directory-description session-directory-error"
                          : "session-directory-description"
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FieldDescription id="session-directory-description">
                      Clear this field to remove the working directory.
                    </FieldDescription>
                    <FieldError
                      id="session-directory-error"
                      errors={field.state.meta.errors as Array<{ message?: string }>}
                    />
                  </Field>
                )}
              />
            </FieldGroup>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setEditingSession(null)}
                disabled={savingSession}
              >
                Cancel
              </Button>
              <Button type="submit" aria-busy={savingSession} disabled={savingSession}>
                Save changes
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <AlertDialog
        open={deleteWorkspace !== null}
        onOpenChange={(open) => !open && setDeleteWorkspace(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete workspace?</AlertDialogTitle>
            <AlertDialogDescription>
              Linked sessions keep their working directories, but they will no longer be linked to{" "}
              {deleteWorkspace?.name}.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={!!deletingWorkspaceId}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              aria-busy={!!deletingWorkspaceId}
              disabled={!deleteWorkspace || !!deletingWorkspaceId}
              onClick={handleDeleteWorkspace}
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={deleteSession !== null}
        onOpenChange={(open) => !open && setDeleteSession(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete session?</AlertDialogTitle>
            <AlertDialogDescription>
              This will permanently delete {deleteSession?.title || deleteSession?.id}. This action
              cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={!!deletingSessionId}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              aria-busy={!!deletingSessionId}
              disabled={!deleteSession || !!deletingSessionId}
              onClick={handleDeleteSession}
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
