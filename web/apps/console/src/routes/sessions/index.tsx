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
import type { SessionSummary, Project } from "@/lib/types";
import type { DirectoryListing } from "@/lib/types";
import { cn, timeAgo, projectColor } from "@/lib/utils";
import { queryKeys, sessionsQuery, projectsQuery } from "@/lib/queries";

type SessionsSearch = {
  project?: string;
};

const projectFormSchema = z.object({
  name: z.string().trim().min(1, "Name is required."),
  path: z.string(),
});

const sessionFormSchema = z.object({
  title: z.string(),
  workDir: z.string(),
});

const emptySessions: SessionSummary[] = [];
const emptyProjects: Project[] = [];

export const Route = createFileRoute("/sessions/")({
  validateSearch: (search: Record<string, unknown>): SessionsSearch => ({
    project: typeof search.project === "string" ? search.project : undefined,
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
  const { project: projectFilter } = Route.useSearch();
  const queryClient = useQueryClient();
  const projectsResult = useQuery(projectsQuery);
  const sessionsResult = useQuery({ ...sessionsQuery, refetchInterval: 2_000 });
  const projects = projectsResult.data ?? emptyProjects;
  const sessions = sessionsResult.data ?? emptySessions;
  const loading = projectsResult.isPending || sessionsResult.isPending;
  const [search, setSearch] = useState("");

  const [projectMenuFilter, setProjectMenuFilter] = useState("");
  const [projectDialogOpen, setProjectDialogOpen] = useState(false);
  const [editingProject, setEditingProject] = useState<Project | null>(null);
  const [directoryPickerOpen, setDirectoryPickerOpen] = useState(false);
  const [directoryListing, setDirectoryListing] = useState<DirectoryListing | null>(null);
  const [directoryPickerPath, setDirectoryPickerPath] = useState("");
  const [directoryFilter, setDirectoryFilter] = useState("");
  const [directoryPickerError, setDirectoryPickerError] = useState("");
  const [loadingDirectories, setLoadingDirectories] = useState(false);
  const [savingProject, setSavingProject] = useState(false);
  const [deleteProject, setDeleteProject] = useState<Project | null>(null);
  const [deletingProjectId, setDeletingProjectId] = useState("");

  const [editingSession, setEditingSession] = useState<SessionSummary | null>(null);
  const [savingSession, setSavingSession] = useState(false);
  const [deleteSession, setDeleteSession] = useState<SessionSummary | null>(null);
  const [deletingSessionId, setDeletingSessionId] = useState("");

  useEffect(() => {
    const error = projectsResult.error ?? sessionsResult.error;
    if (error) showErrorToast(error);
  }, [sessionsResult.error, projectsResult.error]);

  const projectForm = useForm({
    defaultValues: { name: "", path: "" },
    validators: {
      onBlur: projectFormSchema,
      onSubmit: projectFormSchema,
    },
    onSubmit: async ({ value }) => {
      setSavingProject(true);
      try {
        const payload = { name: value.name.trim(), path: value.path.trim() };
        let saved: Project;
        if (editingProject) {
          saved = (await client.projects.update(editingProject.id, payload)) as Project;
        } else {
          saved = (await client.projects.create(payload)) as Project;
          setProjectFilter(saved.id);
        }
        await refreshData();
        setProjectDialogOpen(false);
      } catch (err) {
        showErrorToast(err);
      } finally {
        setSavingProject(false);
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

  const projectsById = useMemo(
    () => new Map(projects.map((project) => [project.id, project])),
    [projects],
  );
  const selectedProject =
    projectFilter && projectFilter !== "none" ? (projectsById.get(projectFilter) ?? null) : null;
  const projectCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const session of sessions) {
      if (session.project_id)
        counts.set(session.project_id, (counts.get(session.project_id) ?? 0) + 1);
    }
    return counts;
  }, [sessions]);
  const noProjectCount = sessions.filter((session) => !session.project_id).length;

  const filteredProjects = projects.filter((project) => {
    const haystack = `${project.name} ${project.path}`.toLowerCase();
    return haystack.includes(projectMenuFilter.toLowerCase());
  });
  const filteredSessions = sessions
    .filter((session) => {
      if (projectFilter === "none") return !session.project_id;
      if (projectFilter) return session.project_id === projectFilter;
      return true;
    })
    .filter((session) => {
      const project = session.project_id ? projectsById.get(session.project_id) : null;
      const haystack =
        `${session.title || ""} ${session.id} ${session.work_dir || ""} ${project?.name || ""}`.toLowerCase();
      return haystack.includes(search.toLowerCase());
    })
    .sort((a, b) => (b.updated_at || b.created_at).localeCompare(a.updated_at || a.created_at));

  async function refreshData() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.projects }),
      queryClient.invalidateQueries({ queryKey: queryKeys.sessions }),
    ]);
  }

  function setProjectFilter(project?: string) {
    navigate({ to: "/sessions", search: project ? { project } : {} });
  }

  function handleCreate() {
    navigate({
      to: "/sessions/$sessionId",
      params: { sessionId: "new" },
      search: selectedProject ? { project: selectedProject.id } : {},
    });
  }

  function openCreateProject() {
    setEditingProject(null);
    projectForm.reset();
    setProjectDialogOpen(true);
  }

  function openEditProject(project: Project) {
    setEditingProject(project);
    projectForm.reset({ name: project.name, path: project.path });
    setProjectDialogOpen(true);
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
    void loadDirectories(projectForm.state.values.path || "~");
  }

  async function handleDeleteProject() {
    if (!deleteProject) return;
    setDeletingProjectId(deleteProject.id);
    try {
      await client.projects.delete(deleteProject.id);
      if (projectFilter === deleteProject.id) setProjectFilter();
      await refreshData();
      setDeleteProject(null);
      setProjectDialogOpen(false);
    } catch (err) {
      showErrorToast(err);
    } finally {
      setDeletingProjectId("");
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

  const selectedProjectColor = selectedProject
    ? projectColor(selectedProject.id)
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
                    <span className="hidden sm:inline">Project</span>
                    {selectedProject ? (
                      <span className="flex min-w-0 items-center gap-2 text-foreground">
                        <span className={cn("size-2 rounded-sm", selectedProjectColor)} />
                        <span className="truncate">{selectedProject.name}</span>
                      </span>
                    ) : projectFilter === "none" ? (
                      <span className="normal-case tracking-normal text-foreground">None</span>
                    ) : (
                      <span className="normal-case tracking-normal text-foreground">All</span>
                    )}
                  </DropdownMenuTrigger>
                  <DropdownMenuContent className="w-80 max-w-[calc(100vw-2rem)] p-2" align="start">
                    <Input
                      className="mb-2 h-9"
                      aria-label="Filter projects"
                      placeholder="Filter projects..."
                      value={projectMenuFilter}
                      onChange={(e) => setProjectMenuFilter(e.target.value)}
                    />
                    <DropdownMenuItem
                      className="min-h-9 justify-between"
                      onClick={() => setProjectFilter()}
                    >
                      <span className="flex items-center gap-2">
                        <span className="size-2 rounded-sm bg-muted-foreground" />
                        All sessions
                      </span>
                      <span className="flex items-center gap-2 text-muted-foreground">
                        <span>{sessions.length}</span>
                        {!projectFilter && <CheckIcon className="size-4 text-link" />}
                      </span>
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      className="min-h-9 justify-between"
                      onClick={() => setProjectFilter("none")}
                    >
                      <span className="flex items-center gap-2 italic text-muted-foreground">
                        <span className="size-2 rounded-sm border border-dashed" />
                        No project
                      </span>
                      <span className="flex items-center gap-2 text-muted-foreground">
                        <span>{noProjectCount}</span>
                        {projectFilter === "none" && <CheckIcon className="size-4 text-link" />}
                      </span>
                    </DropdownMenuItem>
                    {filteredProjects.length > 0 && <DropdownMenuSeparator />}
                    {filteredProjects.map((project) => {
                      const color = projectColor(project.id);
                      return (
                        <DropdownMenuItem
                          key={project.id}
                          className="min-h-9 justify-between"
                          onClick={() => setProjectFilter(project.id)}
                        >
                          <span className="flex min-w-0 items-center gap-2">
                            <span className={cn("size-2 rounded-sm", color)} />
                            <span className="truncate">{project.name}</span>
                            {!project.path && (
                              <span className="text-xs italic text-muted-foreground">
                                no directory
                              </span>
                            )}
                          </span>
                          <span className="flex items-center gap-2 text-muted-foreground">
                            <span>{projectCounts.get(project.id) ?? 0}</span>
                            {projectFilter === project.id && (
                              <CheckIcon className="size-4 text-link" />
                            )}
                          </span>
                        </DropdownMenuItem>
                      );
                    })}
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      className="min-h-9 text-muted-foreground"
                      onClick={openCreateProject}
                    >
                      <PlusIcon className="size-4" />
                      New project
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
                {selectedProject && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    onClick={() => setProjectFilter()}
                    aria-label="Clear project filter"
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

          {selectedProject && (
            <Card size="sm" className="flex-row gap-3 px-4 py-3 sm:items-center sm:justify-between">
              <div className="min-w-0 font-mono text-sm">
                <div className="flex min-w-0 items-center gap-2">
                  <span className={cn("size-2 rounded-sm", selectedProjectColor)} />
                  <span className="font-semibold">{selectedProject.name}</span>
                  <span className="truncate text-muted-foreground">
                    {displayPath(selectedProject.path)}
                  </span>
                </div>
              </div>
              <Button variant="outline" size="sm" onClick={() => openEditProject(selectedProject)}>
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
                  <TableHead className="hidden sm:table-cell">Project</TableHead>
                  <TableHead>Updated</TableHead>
                  <TableHead className="hidden lg:table-cell">Directory</TableHead>
                  <TableHead className="w-0">
                    <span className="sr-only">Actions</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredSessions.map((session) => {
                  const project = session.project_id
                    ? projectsById.get(session.project_id)
                    : undefined;
                  const color = project ? projectColor(project.id) : "bg-muted-foreground";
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
                        {project ? (
                          <div className="flex min-w-0 items-center gap-2">
                            <span className={cn("size-2 rounded-sm", color)} />
                            <span className="font-medium">{project.name}</span>
                          </div>
                        ) : (
                          <span className="italic text-muted-foreground">No project</span>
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
        open={projectDialogOpen}
        onOpenChange={(open) => !open && setProjectDialogOpen(false)}
      >
        <DialogContent className="sm:max-w-2xl">
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              projectForm.handleSubmit();
            }}
            className="grid gap-4"
          >
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <FolderIcon className="size-4" />
                {editingProject ? "Edit project" : "New project"}
              </DialogTitle>
              <DialogDescription>
                A project groups sessions and can set their initial working directory.
              </DialogDescription>
            </DialogHeader>
            <FieldGroup className="gap-3">
              <projectForm.Field
                name="name"
                children={(field) => (
                  <Field
                    className="gap-1"
                    data-invalid={field.state.meta.errors.length > 0 || undefined}
                  >
                    <FieldLabel
                      htmlFor="project-name"
                      className="text-xs uppercase tracking-[0.16em] text-muted-foreground"
                    >
                      Name <span aria-hidden="true">*</span>
                      <span className="sr-only"> required</span>
                    </FieldLabel>
                    <Input
                      id="project-name"
                      value={field.state.value}
                      onBlur={field.handleBlur}
                      onChange={(e) => field.handleChange(e.target.value)}
                      placeholder="e.g. Research project"
                      aria-describedby={
                        field.state.meta.errors.length ? "project-name-error" : undefined
                      }
                      aria-invalid={field.state.meta.errors.length > 0}
                    />
                    <FieldError
                      id="project-name-error"
                      errors={field.state.meta.errors as Array<{ message?: string }>}
                    />
                  </Field>
                )}
              />
              <projectForm.Field
                name="path"
                children={(field) => (
                  <Field
                    className="gap-1"
                    data-invalid={field.state.meta.errors.length > 0 || undefined}
                  >
                    <FieldLabel
                      htmlFor="project-directory"
                      className="text-xs uppercase tracking-[0.16em] text-muted-foreground"
                    >
                      Working directory
                    </FieldLabel>
                    <div className="flex gap-2">
                      <Input
                        id="project-directory"
                        value={field.state.value}
                        onBlur={field.handleBlur}
                        onChange={(e) => field.handleChange(e.target.value)}
                        placeholder="~/Projects/wingman"
                        aria-describedby={
                          field.state.meta.errors.length
                            ? "project-directory-description project-directory-error"
                            : "project-directory-description"
                        }
                        aria-invalid={field.state.meta.errors.length > 0}
                      />
                      <Button type="button" variant="outline" onClick={openDirectoryPicker}>
                        Browse
                      </Button>
                    </div>
                    <FieldDescription id="project-directory-description">
                      Optional. New sessions use this as their working directory.
                    </FieldDescription>
                    <FieldError
                      id="project-directory-error"
                      errors={field.state.meta.errors as Array<{ message?: string }>}
                    />
                  </Field>
                )}
              />
            </FieldGroup>
            <DialogFooter className="items-center sm:justify-between">
              {editingProject ? (
                <Button
                  type="button"
                  variant="outline"
                  className="text-destructive hover:text-destructive"
                  onClick={() => setDeleteProject(editingProject)}
                  disabled={savingProject}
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
                  onClick={() => setProjectDialogOpen(false)}
                  disabled={savingProject}
                >
                  Cancel
                </Button>
                <Button type="submit" aria-busy={savingProject} disabled={savingProject}>
                  {editingProject ? "Save" : "Create"}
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
                  projectForm.setFieldValue("path", directoryListing.path);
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
                project link.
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
        open={deleteProject !== null}
        onOpenChange={(open) => !open && setDeleteProject(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete project?</AlertDialogTitle>
            <AlertDialogDescription>
              Linked sessions keep their working directories, but they will no longer be linked to{" "}
              {deleteProject?.name}.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={!!deletingProjectId}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              aria-busy={!!deletingProjectId}
              disabled={!deleteProject || !!deletingProjectId}
              onClick={handleDeleteProject}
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
