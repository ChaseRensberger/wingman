import { InputGroup } from "@wingman/core/components/core/input-group";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import { useForm } from "@tanstack/react-form";
import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@wingman/core/components/core/button";
import { Input } from "@wingman/core/components/core/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@wingman/core/components/core/select";
import { Textarea } from "@wingman/core/components/core/textarea";
import { Badge } from "@wingman/core/components/core/badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@wingman/core/components/core/table";
import { Empty, EmptyDescription, EmptyTitle } from "@wingman/core/components/core/empty";
import { Field, FieldLabel, FieldError } from "@wingman/core/components/core/field";
import { isProviderSelectable } from "@/lib/providers";
import { client } from "@/lib/client";
import { showErrorToast } from "@/lib/toast";
import { timeAgo } from "@/lib/utils";
import { emptyForm, agentFormSchema, buildAgentPayload } from "@/lib/agent-form";
import { MagnifyingGlassIcon, XIcon } from "@phosphor-icons/react";
import { Spinner } from "@wingman/core/components/core/spinner";
import { PageBreadcrumb } from "@/components/page-breadcrumb";
import {
  agentsQuery,
  providerModelsQuery,
  providersQuery,
  queryKeys,
  toolsQuery,
} from "@/lib/queries";

export const Route = createFileRoute("/agents/")({
  component: AgentsPage,
});

function AgentsPage() {
  const navigate = useNavigate();
  const [createOpen, setCreateOpen] = useState(false);
  const [filter, setFilter] = useState("");
  const [filterOpen, setFilterOpen] = useState(false);
  const filterInputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const agentsResult = useQuery(agentsQuery);
  const providersResult = useQuery(providersQuery);
  const toolsResult = useQuery(toolsQuery);
  const agents = agentsResult.data ?? [];
  const providers = providersResult.data ?? [];
  const toolCatalog = toolsResult.data?.tools.tools ?? [];
  const selectableProviders = providers.filter(isProviderSelectable);
  const modelResults = useQueries({
    queries: selectableProviders.map((provider) => providerModelsQuery(provider.id)),
  });
  const models = Object.fromEntries(
    selectableProviders.map((provider, index) => [provider.id, modelResults[index].data ?? []]),
  );
  const loading =
    agentsResult.isPending ||
    providersResult.isPending ||
    toolsResult.isPending ||
    modelResults.some((result) => result.isPending);

  useEffect(() => {
    const error = agentsResult.error ?? providersResult.error ?? toolsResult.error;
    if (error) showErrorToast(error);
  }, [agentsResult.error, providersResult.error, toolsResult.error]);

  const form = useForm({
    defaultValues: emptyForm,
    validators: {
      onBlur: agentFormSchema,
      onSubmit: agentFormSchema,
    },
    onSubmit: async ({ value }) => {
      try {
        await createAgent.mutateAsync(value);
        form.reset();
        setCreateOpen(false);
      } catch {}
    },
  });
  const createAgent = useMutation({
    mutationFn: (value: typeof emptyForm) => client.agents.create(buildAgentPayload(value)),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.agents }),
    onError: (error) => showErrorToast(error),
  });

  useEffect(() => {
    if (filterOpen) filterInputRef.current?.focus();
  }, [filterOpen]);

  function openNew() {
    form.reset();
    form.setFieldValue(
      "tools",
      toolCatalog.map((tool) => tool.name),
    );
    setCreateOpen((open) => !open);
  }

  const availableTools = toolCatalog.map((tool) => tool.name);
  const filteredAgents = agents.filter((agent) => {
    const haystack =
      `${agent.name} ${agent.model_ref || ""} ${(agent.tools ?? []).join(" ")}`.toLowerCase();
    return haystack.includes(filter.toLowerCase());
  });

  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-8 sm:py-10">
      <div className="mb-4">
        <PageBreadcrumb items={[{ label: "Agents" }]} />
        <div className="mt-4 flex items-center justify-between gap-3">
          {filterOpen || filter ? (
            <InputGroup className="min-w-0 max-w-64 gap-2">
              <Input
                ref={filterInputRef}
                aria-label="Filter agents"
                placeholder="Filter agents..."
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
              />
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                onClick={() => {
                  setFilter("");
                  setFilterOpen(false);
                }}
                aria-label="Close filter"
              >
                <XIcon />
              </Button>
            </InputGroup>
          ) : (
            <Button
              type="button"
              variant="outline"
              size="icon"
              onClick={() => setFilterOpen(true)}
              aria-label="Filter agents"
            >
              <MagnifyingGlassIcon />
            </Button>
          )}
          <Button size="lg" onClick={openNew}>
            New
          </Button>
        </div>
      </div>

      {createOpen && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            e.stopPropagation();
            form.handleSubmit();
          }}
          noValidate
          className="mb-4 rounded-xl border bg-card p-4"
        >
          <div className="grid gap-3">
            <form.Field
              name="name"
              children={(field) => (
                <Field
                  className="gap-1"
                  data-invalid={field.state.meta.errors.length > 0 || undefined}
                >
                  <FieldLabel htmlFor={`agent-${field.name}`} className="text-xs">
                    Name <span aria-hidden="true">*</span>
                    <span className="sr-only"> required</span>
                  </FieldLabel>
                  <Input
                    name={field.name}
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(e) => field.handleChange(e.target.value)}
                    id={`agent-${field.name}`}
                    aria-describedby={
                      field.state.meta.errors.length ? `agent-${field.name}-error` : undefined
                    }
                    aria-invalid={field.state.meta.errors.length > 0}
                  />
                  <FieldError
                    id={`agent-${field.name}-error`}
                    errors={field.state.meta.errors as Array<{ message?: string }>}
                  />
                </Field>
              )}
            />
            <form.Field
              name="instructions"
              children={(field) => (
                <Field
                  className="gap-1"
                  data-invalid={field.state.meta.errors.length > 0 || undefined}
                >
                  <FieldLabel htmlFor={`agent-${field.name}`} className="text-xs">
                    Instructions
                  </FieldLabel>
                  <Textarea
                    className="min-h-28"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(e) => field.handleChange(e.target.value)}
                    id={`agent-${field.name}`}
                    aria-describedby={
                      field.state.meta.errors.length ? `agent-${field.name}-error` : undefined
                    }
                    aria-invalid={field.state.meta.errors.length > 0}
                  />
                  <FieldError
                    id={`agent-${field.name}-error`}
                    errors={field.state.meta.errors as Array<{ message?: string }>}
                  />
                </Field>
              )}
            />
            <form.Subscribe
              selector={(state) => [state.values.provider, state.values.model] as const}
              children={([provider, selectedModel]) => {
                const providerModels = models[provider] ?? [];
                const variants =
                  providerModels.find((model) => model.id === selectedModel)?.variants ?? [];
                return (
                  <div className="grid gap-3 sm:grid-cols-2">
                    <form.Field
                      name="provider"
                      children={(field) => (
                        <Field
                          className="gap-1"
                          data-invalid={field.state.meta.errors.length > 0 || undefined}
                        >
                          <FieldLabel htmlFor={`agent-${field.name}`} className="text-xs">
                            Provider
                          </FieldLabel>
                          <Select
                            value={field.state.value}
                            onValueChange={(value) => {
                              field.handleChange(value ?? "");
                              form.setFieldValue("model", "");
                              form.setFieldValue("variant", "");
                            }}
                          >
                            <SelectTrigger
                              id={`agent-${field.name}`}
                              aria-invalid={field.state.meta.errors.length > 0}
                              aria-describedby={
                                field.state.meta.errors.length
                                  ? `agent-${field.name}-error`
                                  : undefined
                              }
                            >
                              <SelectValue placeholder="Select provider" />
                            </SelectTrigger>
                            <SelectContent>
                              {selectableProviders.map((p) => (
                                <SelectItem key={p.id} value={p.id}>
                                  {p.name}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                          <FieldError
                            id={`agent-${field.name}-error`}
                            errors={field.state.meta.errors as Array<{ message?: string }>}
                          />
                        </Field>
                      )}
                    />
                    <form.Field
                      name="model"
                      children={(field) => (
                        <Field
                          className="gap-1"
                          data-invalid={field.state.meta.errors.length > 0 || undefined}
                        >
                          <FieldLabel htmlFor={`agent-${field.name}`} className="text-xs">
                            Model
                          </FieldLabel>
                          <Select
                            value={field.state.value}
                            onValueChange={(value) => {
                              field.handleChange(value ?? "");
                              form.setFieldValue("variant", "");
                            }}
                            disabled={!provider || providerModels.length === 0}
                          >
                            <SelectTrigger
                              id={`agent-${field.name}`}
                              aria-invalid={field.state.meta.errors.length > 0}
                              aria-describedby={
                                field.state.meta.errors.length
                                  ? `agent-${field.name}-error`
                                  : undefined
                              }
                            >
                              <SelectValue
                                placeholder={provider ? "Select model" : "Select provider first"}
                              />
                            </SelectTrigger>
                            <SelectContent>
                              {providerModels.map((model) => (
                                <SelectItem key={model.id} value={model.id}>
                                  {model.id}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                          <FieldError
                            id={`agent-${field.name}-error`}
                            errors={field.state.meta.errors as Array<{ message?: string }>}
                          />
                        </Field>
                      )}
                    />
                    {variants.length > 0 && (
                      <form.Field
                        name="variant"
                        children={(field) => (
                          <Field
                            className="gap-1"
                            data-invalid={field.state.meta.errors.length > 0 || undefined}
                          >
                            <FieldLabel htmlFor={`agent-${field.name}`} className="text-xs">
                              Variant
                            </FieldLabel>
                            <Select
                              value={field.state.value || null}
                              onValueChange={(value) => field.handleChange(value ?? "")}
                            >
                              <SelectTrigger
                                id={`agent-${field.name}`}
                                aria-invalid={field.state.meta.errors.length > 0}
                                aria-describedby={
                                  field.state.meta.errors.length
                                    ? `agent-${field.name}-error`
                                    : undefined
                                }
                              >
                                <SelectValue placeholder="Select variant">
                                  {(value) => value ?? "Provider default"}
                                </SelectValue>
                              </SelectTrigger>
                              <SelectContent>
                                <SelectItem>Provider default</SelectItem>
                                {variants.map((variant) => (
                                  <SelectItem key={variant} value={variant}>
                                    {variant}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                            <FieldError
                              id={`agent-${field.name}-error`}
                              errors={field.state.meta.errors as Array<{ message?: string }>}
                            />
                          </Field>
                        )}
                      />
                    )}
                  </div>
                );
              }}
            />
            <form.Field
              name="tools"
              children={(field) => (
                <div className="grid gap-2">
                  <div className="flex items-center justify-between gap-3">
                    <span id="agent-tools" className="text-xs font-medium">
                      Tools
                    </span>
                    <div className="flex gap-1">
                      <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        onClick={() => field.handleChange(availableTools)}
                      >
                        All on
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="xs"
                        onClick={() => field.handleChange([])}
                      >
                        All off
                      </Button>
                    </div>
                  </div>
                  <div role="group" aria-labelledby="agent-tools" className="flex flex-wrap gap-2">
                    {toolCatalog.map((tool) => (
                      <Button
                        key={tool.name}
                        aria-pressed={field.state.value.includes(tool.name)}
                        type="button"
                        onClick={() => {
                          const current = field.state.value;
                          const next = current.includes(tool.name)
                            ? current.filter((item) => item !== tool.name)
                            : [...current, tool.name];
                          field.handleChange(next);
                        }}
                        variant="ghost"
                        className="h-auto rounded-md p-0"
                        title={`${tool.source}${tool.server ? `: ${tool.server}` : ""}`}
                      >
                        <Badge
                          variant={field.state.value.includes(tool.name) ? "default" : "outline"}
                        >
                          {tool.name}
                        </Badge>
                      </Button>
                    ))}
                  </div>
                </div>
              )}
            />
            <form.Field
              name="outputSchema"
              children={(field) => (
                <Field
                  className="gap-1"
                  data-invalid={field.state.meta.errors.length > 0 || undefined}
                >
                  <FieldLabel htmlFor={`agent-${field.name}`} className="text-xs">
                    Output schema JSON
                  </FieldLabel>
                  <Textarea
                    className="min-h-24"
                    placeholder="Optional JSON Schema"
                    value={field.state.value}
                    onBlur={field.handleBlur}
                    onChange={(e) => field.handleChange(e.target.value)}
                    id={`agent-${field.name}`}
                    aria-describedby={
                      field.state.meta.errors.length ? `agent-${field.name}-error` : undefined
                    }
                    aria-invalid={field.state.meta.errors.length > 0}
                  />
                  <FieldError
                    id={`agent-${field.name}-error`}
                    errors={field.state.meta.errors as Array<{ message?: string }>}
                  />
                </Field>
              )}
            />
            <div className="flex justify-end">
              <Button
                type="submit"
                aria-busy={createAgent.isPending}
                disabled={createAgent.isPending}
              >
                Create
              </Button>
            </div>
          </div>
        </form>
      )}

      {loading ? (
        <div className="flex items-center gap-3 py-8 text-sm text-muted-foreground">
          <Spinner className="[&_svg]:size-6" />
          <span>Loading...</span>
        </div>
      ) : filteredAgents.length === 0 && filter ? (
        <Empty>
          <EmptyTitle>No agents found</EmptyTitle>
          <EmptyDescription>Try a different search.</EmptyDescription>
        </Empty>
      ) : filteredAgents.length === 0 ? (
        <Empty>
          <EmptyTitle>No agents yet</EmptyTitle>
          <EmptyDescription>
            Create an agent to define reusable model instructions and tools.
          </EmptyDescription>
        </Empty>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Model</TableHead>
              <TableHead>Tools</TableHead>
              <TableHead>Created</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {filteredAgents.map((agent) => (
              <TableRow
                key={agent.id}
                className="cursor-pointer"
                onClick={() => navigate({ to: "/agents/$agentId", params: { agentId: agent.id } })}
              >
                <TableCell>
                  <Link
                    to="/agents/$agentId"
                    params={{ agentId: agent.id }}
                    onClick={(event) => event.stopPropagation()}
                    className="rounded-sm font-medium hover:underline focus-visible:-outline-offset-2"
                  >
                    {agent.name}
                  </Link>
                </TableCell>
                <TableCell className="text-muted-foreground">{agent.model_ref || "-"}</TableCell>
                <TableCell>
                  <div className="flex flex-wrap gap-1">
                    {(agent.tools ?? []).map((tool) => (
                      <Badge key={tool} variant="outline">
                        {tool}
                      </Badge>
                    ))}
                  </div>
                </TableCell>
                <TableCell className="text-muted-foreground">{timeAgo(agent.created_at)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </div>
  );
}
