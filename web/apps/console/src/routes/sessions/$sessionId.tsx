import { useCallback, useEffect, useEffectEvent, useRef, useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { newRequestID } from "@wingman-actor/client";
import { APIError, client, moveSession, purgeSession, renameSession } from "@/lib/client";
import { actionInvocation } from "@/lib/action";
import { selectGreeting } from "@/lib/greeting";
import { macroInvocation } from "@/lib/macro";
import { withStartedRunMessages } from "@/lib/session-queue";
import { isProviderSelectable } from "@/lib/providers";
import {
  sessionAgents,
  selectSessionAgent,
  loadSessionTools,
  modelRefExists,
  persistLastAgentId,
  persistLastModelRef,
  persistModelVariant,
  shouldAutoGenerateTitle,
  titleSourceMessage,
  DEFAULT_SESSION_TITLE,
  storedModelVariant,
  withFailedUserMessage,
  LAST_AGENT_ID_KEY,
  LAST_MODEL_REF_KEY,
} from "@/lib/session-detail";
import { generateSessionTitle, generatedSessionTitle } from "@/lib/session-stream";
import { showErrorToast } from "@/lib/toast";
import type {
  Session,
  SessionSummary,
  Agent,
  Workspace,
  ModelCall,
  Provider,
  ProviderModel,
  ToolCallPart,
  ToolResultPart,
  Macro,
  PluginAction,
  ToolCatalogItem,
  ToolsResponse,
} from "@/lib/types";
import { toolActivityKey } from "@/lib/tool-activity-state";
import {
  buildModelRef,
  contextTokenCount,
  formatContextPercent,
  formatTokenCount,
  latestAssistantUsage,
  splitModelRef,
} from "@/lib/utils";
import { Spinner } from "@wingman/core/components/core/spinner";
import { SessionComposer } from "@/components/session-composer";
import { SessionQueue } from "@/components/session-queue";
import { SessionDialogs } from "@/components/session-dialogs";
import { SessionHeader } from "@/components/session-header";
import type { InspectorSelection } from "@/components/session-context-sheet";
import { SessionTranscript } from "@/components/session-transcript";
import { QuestionPanel } from "@/components/question-panel";
import { useSessionRun, type FailedRun } from "@/hooks/use-session-run";
import { useStreamReveal } from "@/hooks/use-stream-reveal";
import { useTranscriptScroll } from "@/hooks/use-transcript-scroll";
import {
  draftKey,
  readDraft,
  saveDraft,
  matchingSubmission,
  type PendingSubmission,
} from "@/lib/session-draft";

type SessionDetailSearch = {
  workspace?: string;
};

export const Route = createFileRoute("/sessions/$sessionId")({
  validateSearch: (search: Record<string, unknown>): SessionDetailSearch => ({
    workspace: typeof search.workspace === "string" ? search.workspace : undefined,
  }),
  component: SessionDetailPage,
});

function SessionDetailPage() {
  const { sessionId } = Route.useParams();
  const { workspace: draftWorkspaceId } = Route.useSearch();
  const navigate = useNavigate();
  const isDraft = sessionId === "new";
  const storageKey = draftKey(sessionId, draftWorkspaceId);
  const [greeting] = useState(() => selectGreeting());
  const [session, setSession] = useState<Session | null>(null);
  const [workspace, setWorkspace] = useState<Workspace | null>(null);
  const [loading, setLoading] = useState(true);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [tools, setTools] = useState<ToolCatalogItem[] | null>(null);
  const [providers, setProviders] = useState<Provider[]>([]);
  const [models, setModels] = useState<Record<string, ProviderModel[]>>({});
  const [macros, setMacros] = useState<Macro[]>([]);
  const [actions, setActions] = useState<PluginAction[]>([]);
  const [modelCalls, setModelCalls] = useState<ModelCall[]>([]);
  const [inspection, setInspection] = useState<InspectorSelection>(null);
  const [selectedAgentId, setSelectedAgent] = useState("");
  const availableAgents = sessionAgents(
    agents,
    tools,
    isDraft ? workspace?.path : session?.work_dir,
  );
  const selectedAgent = selectSessionAgent(availableAgents, selectedAgentId)?.id ?? "";
  const [selectedProvider, setSelectedProvider] = useState("");
  const [selectedModel, setSelectedModel] = useState("");
  const [selectedVariant, setSelectedVariant] = useState<string | null>(null);
  const [messageText, setMessageText] = useState(() => readDraft(storageKey).text);
  const [streamingTitle, setStreamingTitle] = useState("");
  const [pendingTitle, setPendingTitle] = useState<{ id: string; title: string } | null>(null);
  const [isTitleStreaming, setIsTitleStreaming] = useState(false);
  const [copiedFailedRunError, setCopiedFailedRunError] = useState(false);
  const [editingSession, setEditingSession] = useState(false);
  const [savingSession, setSavingSession] = useState(false);
  const [deleteSessionOpen, setDeleteSessionOpen] = useState(false);
  const [deletingSession, setDeletingSession] = useState(false);
  const [copiedValue, setCopiedValue] = useState<"id" | "path" | "">("");
  const [jsonMode, setJSONMode] = useState(false);
  const activeSessionIdRef = useRef(sessionId);
  const skipNextSessionLoadRef = useRef(false);
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const titleSessionIdRef = useRef("");
  const pendingSubmissionRef = useRef<PendingSubmission | null>(
    readDraft(storageKey).pending ?? null,
  );
  useEffect(() => {
    const draft = readDraft(storageKey);
    setMessageText(draft.text);
    pendingSubmissionRef.current = draft.pending ?? null;
  }, [storageKey]);

  function changeMessageText(text: string) {
    setMessageText(text);
    saveDraft(storageKey, { text, pending: pendingSubmissionRef.current ?? undefined });
  }

  useEffect(() => {
    activeSessionIdRef.current = sessionId;
    setPendingTitle((previous) => (previous?.id === sessionId ? previous : null));
    setJSONMode(false);
    setInspection(null);
    if (titleSessionIdRef.current !== sessionId) {
      setStreamingTitle("");
      setIsTitleStreaming(false);
    }
  }, [sessionId]);

  const loadSession = useCallback(
    async (id = sessionId) => {
      if (id === "new") {
        const now = new Date().toISOString();
        setSession({
          id: "new",
          version: 0,
          title: "New session",
          workspace_id: draftWorkspaceId,
          history: [],
          created_at: now,
          updated_at: now,
        });
        if (draftWorkspaceId) {
          try {
            setWorkspace((await client.workspaces.get(draftWorkspaceId)) as Workspace);
          } catch {
            setWorkspace(null);
          }
        } else {
          setWorkspace(null);
        }
        setLoading(false);
        setModelCalls([]);
        setMacros([]);
        return;
      }

      try {
        const [data, calls, macroData] = await Promise.all([
          client.sessions.get(id) as Promise<Session>,
          client.sessions.modelCalls.list(id) as Promise<ModelCall[]>,
          client.sessions.macros.list(id) as Promise<Macro[]>,
        ]);
        if (activeSessionIdRef.current !== id) return;
        setSession(data);
        setModelCalls(calls);
        setMacros(macroData);
        if (data.workspace_id) {
          setWorkspace((await client.workspaces.get(data.workspace_id)) as Workspace);
        } else {
          setWorkspace(null);
        }
      } catch (err) {
        console.error("Failed to load session", err);
        showErrorToast(err);
      } finally {
        setLoading(false);
      }
    },
    [draftWorkspaceId, sessionId],
  );

  const run = useSessionRun({ sessionId, loadSession, setSession });

  useEffect(() => {
    const pending = readDraft(storageKey).pending;
    if (!pending || isDraft) return;
    let cancelled = false;
    void client.sessions.runs
      .list(sessionId)
      .then((runs) => {
        if (cancelled || !runs?.some((item) => item.request_id === pending.requestId)) return;
        const draft = readDraft(storageKey);
        if (draft.pending?.requestId !== pending.requestId) return;
        const text = draft.text === pending.message ? "" : draft.text;
        saveDraft(storageKey, { text });
        pendingSubmissionRef.current = null;
        setMessageText(text);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [storageKey, isDraft, sessionId]);

  useEffect(() => {
    if (
      !session ||
      session.id !== sessionId ||
      sessionId === "new" ||
      !session.history.length ||
      !shouldAutoGenerateTitle(session) ||
      pendingTitle ||
      run.isStreaming ||
      isTitleStreaming ||
      titleSessionIdRef.current === sessionId
    )
      return;
    const message = titleSourceMessage(session, "");
    if (message) setPendingTitle({ id: sessionId, title: generatedSessionTitle("", message) });
  }, [session, sessionId, pendingTitle, run.isStreaming, isTitleStreaming]);

  useEffect(() => {
    if (!pendingTitle || pendingTitle.id !== sessionId) return;
    const { id, title } = pendingTitle;
    let cancelled = false;
    async function saveTitle() {
      try {
        for (let attempt = 0; attempt < 2; attempt++) {
          const latest = (await client.sessions.get(id)) as Session;
          if (cancelled) return;
          if (latest.title && latest.title !== DEFAULT_SESSION_TITLE) {
            setPendingTitle(null);
            return;
          }
          try {
            const updated = await renameSession(latest, title);
            if (cancelled) return;
            setSession((previous) =>
              previous?.id === updated.id
                ? {
                    ...previous,
                    title: updated.title,
                    version: Math.max(previous.version, updated.version),
                    updated_at: updated.updated_at,
                  }
                : previous,
            );
            setPendingTitle(null);
            return;
          } catch (err) {
            if (!(err instanceof APIError) || err.status !== 409) throw err;
            if (run.isStreaming) return;
          }
        }
      } catch (err) {
        if (!cancelled) console.warn("Failed to persist generated session title", err);
      }
    }
    void saveTitle();
    return () => {
      cancelled = true;
    };
  }, [pendingTitle, run.isStreaming, sessionId]);
  const visibleStreamingText = useStreamReveal(run.streamingText, run.isStreaming);
  const visibleStreamingTitle = useStreamReveal(streamingTitle, isTitleStreaming);
  const transcriptScroll = useTranscriptScroll(
    `${session?.id}:${session?.history.length}:${visibleStreamingText.length}:${jsonMode}`,
    `${loading}:${session?.id}`,
  );
  const resetTranscriptScroll = useEffectEvent(() => transcriptScroll.reset());

  useEffect(() => {
    resetTranscriptScroll();
  }, [sessionId]);

  useEffect(() => {
    if (skipNextSessionLoadRef.current) {
      skipNextSessionLoadRef.current = false;
      return;
    }

    let cancelled = false;
    async function load() {
      setTools(null);
      try {
        const [sessData, agentsData, providerData, callsData, macrosData, actionsData, toolsData] =
          await Promise.all([
            isDraft ? Promise.resolve(null) : (client.sessions.get(sessionId) as Promise<Session>),
            client.agents.list() as Promise<Agent[]>,
            client.providers.list() as Promise<Provider[]>,
            isDraft
              ? Promise.resolve([] as ModelCall[])
              : (client.sessions.modelCalls.list(sessionId) as Promise<ModelCall[]>),
            isDraft
              ? Promise.resolve([] as Macro[])
              : (client.sessions.macros.list(sessionId) as Promise<Macro[]>),
            client.actions.list() as Promise<PluginAction[]>,
            loadSessionTools(client.tools.list() as Promise<ToolsResponse>, (error) => {
              if (!cancelled) showErrorToast(error, "Could not load tools");
            }),
          ]);
        const selectableProviders = providerData.filter(isProviderSelectable);
        const modelEntries = await Promise.all(
          selectableProviders.map(async (provider) => {
            try {
              const data = (await client.providers.models.list(provider.id)) as Record<
                string,
                ProviderModel
              >;
              return [
                provider.id,
                Object.values(data).sort((a, b) => a.id.localeCompare(b.id)),
              ] as const;
            } catch {
              return [provider.id, []] as const;
            }
          }),
        );
        if (!cancelled) {
          if (sessData) {
            setSession(sessData);
          } else {
            const now = new Date().toISOString();
            setSession({
              id: "new",
              version: 0,
              title: "New session",
              workspace_id: draftWorkspaceId,
              history: [],
              created_at: now,
              updated_at: now,
            });
          }
          const workspaceID = sessData?.workspace_id ?? (isDraft ? draftWorkspaceId : undefined);
          let loadedWorkspace: Workspace | null = null;
          if (workspaceID) {
            try {
              loadedWorkspace = (await client.workspaces.get(workspaceID)) as Workspace;
            } catch {
              loadedWorkspace = null;
            }
          }
          setWorkspace(loadedWorkspace);
          const modelMap: Record<string, ProviderModel[]> = Object.fromEntries(modelEntries);
          setAgents(agentsData);
          setTools(toolsData);
          setProviders(providerData);
          setModels(modelMap);
          setMacros(macrosData);
          setActions(actionsData);
          setModelCalls(callsData);
          const initialAgent = selectSessionAgent(
            sessionAgents(
              agentsData,
              toolsData,
              isDraft ? loadedWorkspace?.path : sessData?.work_dir,
            ),
            pendingSubmissionRef.current?.agentId ?? localStorage.getItem(LAST_AGENT_ID_KEY) ?? "",
          );
          setSelectedAgent(initialAgent?.id ?? "");
          if (initialAgent) {
            const storedModelRef =
              pendingSubmissionRef.current?.modelRef ??
              localStorage.getItem(LAST_MODEL_REF_KEY) ??
              "";
            const initialModelRef = modelRefExists(modelMap, storedModelRef)
              ? storedModelRef
              : initialAgent.model_ref;
            const modelRef = splitModelRef(initialModelRef);
            setSelectedProvider(modelRef.provider);
            setSelectedModel(modelRef.model);
            const variants =
              modelMap[modelRef.provider]?.find((model) => model.id === modelRef.model)?.variants ??
              [];
            const preferredVariant =
              modelRef.variant || storedModelVariant(modelRef.provider, modelRef.model);
            setSelectedVariant(
              preferredVariant && variants.includes(preferredVariant) ? preferredVariant : null,
            );
          }
        }
      } catch (err) {
        console.error("Failed to load session/agents", err);
        showErrorToast(err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    load();
    return () => {
      cancelled = true;
    };
  }, [draftWorkspaceId, isDraft, sessionId]);

  useEffect(() => {
    if (!loading) setSelectedAgent(selectedAgent);
  }, [loading, selectedAgent]);

  useEffect(() => {
    if (!isDraft || loading || run.isStreaming || session?.history.length) return;
    const frame = requestAnimationFrame(() => composerRef.current?.focus());
    return () => cancelAnimationFrame(frame);
  }, [isDraft, run.isStreaming, loading, session?.history.length]);

  async function copyFailedRunError() {
    if (!run.failedRun) return;
    try {
      await navigator.clipboard.writeText(run.failedRun.error);
      setCopiedFailedRunError(true);
      window.setTimeout(() => setCopiedFailedRunError(false), 1200);
    } catch (err) {
      showErrorToast(err, "Could not copy error");
    }
  }

  async function handleAbort() {
    try {
      await run.abort(activeSessionIdRef.current);
    } catch (err) {
      showErrorToast(err, "Could not stop generation");
    }
  }

  async function handleReplyPermission(requestID: string, response: "once" | "always" | "reject") {
    try {
      await run.replyPermission(requestID, response);
    } catch (err) {
      showErrorToast(err, "Could not reply to permission request");
    }
  }

  async function handleSend(e?: React.FormEvent, retry?: Omit<FailedRun, "error">) {
    if (e) e.preventDefault();
    const outboundText = retry?.message ?? messageText.trim();
    const outboundAgentId = retry?.agentId ?? selectedAgent;
    const outboundModelRef =
      retry?.modelRef ?? buildModelRef(selectedProvider, selectedModel, selectedVariant);
    if (
      (!outboundText && !retry?.action) ||
      !availableAgents.some((agent) => agent.id === outboundAgentId)
    )
      return;

    // Recovery can clear the pending ref while cursor capture is in flight.
    const requestId =
      matchingSubmission(
        pendingSubmissionRef.current,
        sessionId,
        outboundAgentId,
        outboundModelRef,
        outboundText,
      ) ?? newRequestID();

    const command = actionInvocation(outboundText, actions);
    const action = retry?.action ?? command?.action;
    const input = retry?.action
      ? retry.input
      : command?.arguments
        ? { arguments: command.arguments }
        : {};
    let invocation = action ? undefined : macroInvocation(outboundText, macros);
    const controller = run.begin({
      message: outboundText,
      agentId: outboundAgentId,
      modelRef: outboundModelRef,
      kind: action ? "action" : "message",
      action,
      input: action ? input : undefined,
    });
    if (!controller) return;

    const shouldGenerateTitle = !action && shouldAutoGenerateTitle(session);
    const titleSource = titleSourceMessage(session, outboundText);
    persistLastAgentId(outboundAgentId);
    persistLastModelRef(outboundModelRef);
    saveDraft(storageKey, {
      text: outboundText,
      pending: pendingSubmissionRef.current ?? undefined,
    });
    setMessageText("");
    transcriptScroll.reset();
    let accepted = false;
    let activeSessionId = sessionId;
    let titlePromise: Promise<string> | null = null;

    if (shouldGenerateTitle) {
      titleSessionIdRef.current = sessionId;
      const fallback = generatedSessionTitle("", titleSource);
      if (outboundModelRef) {
        setIsTitleStreaming(true);
        setStreamingTitle("");
        titlePromise = generateSessionTitle(
          titleSource,
          outboundModelRef,
          controller.signal,
          (title) => {
            if (title) setStreamingTitle(title);
          },
        )
          .catch((err) => {
            if ((err as Error).name !== "AbortError")
              console.warn("Session title generation failed", err);
            return fallback;
          })
          .finally(() => {
            setIsTitleStreaming(false);
          });
      } else {
        titlePromise = Promise.resolve(fallback);
      }
    }

    const persistGeneratedTitle = (id: string) => {
      if (!titlePromise) return;
      void titlePromise.then((title) => {
        if (title && titleSessionIdRef.current === id) setPendingTitle({ id, title });
      });
    };

    try {
      if (isDraft) {
        const created = (await client.sessions.create(
          draftWorkspaceId ? { workspace_id: draftWorkspaceId } : {},
        )) as SessionSummary;
        if (controller.signal.aborted) return;
        activeSessionId = created.id;
        run.attachSession(created.id);
        activeSessionIdRef.current = created.id;
        saveDraft(draftKey(created.id), { text: outboundText });
        saveDraft(storageKey, { text: "" });
        if (titlePromise) titleSessionIdRef.current = created.id;
        skipNextSessionLoadRef.current = true;
        setSession({
          ...created,
          history: [],
        });
        navigate({ to: "/sessions/$sessionId", params: { sessionId: created.id }, replace: true });
        const createdMacros = (await client.sessions.macros.list(created.id)) as Macro[];
        setMacros(createdMacros);
        invocation = macroInvocation(outboundText, createdMacros);
      }
      await run.captureCursor(activeSessionId);
      if (controller.signal.aborted) return;
      pendingSubmissionRef.current = {
        requestId,
        sessionId: activeSessionId,
        agentId: outboundAgentId,
        modelRef: outboundModelRef,
        message: outboundText,
      };
      saveDraft(draftKey(activeSessionId), {
        text: outboundText,
        pending: pendingSubmissionRef.current,
      });

      const admitted = action
        ? await client.sessions.actions.admit(activeSessionId, action, {
            request_id: requestId,
            agent_id: outboundAgentId,
            model_ref: outboundModelRef,
            input,
          })
        : invocation
          ? await client.sessions.macros.admit(activeSessionId, {
              request_id: requestId,
              macro_id: invocation.macroID,
              arguments: invocation.arguments,
              agent_id: outboundAgentId,
              model_ref: outboundModelRef,
            })
          : await client.sessions.admit(activeSessionId, {
              request_id: requestId,
              agent_id: outboundAgentId,
              model_ref: outboundModelRef,
              message: outboundText,
            });
      if (!admitted.run_id || !admitted.status || !admitted.session_version) {
        throw new Error("Message was not accepted for execution");
      }
      if (controller.signal.aborted) return;
      setSession((prev) =>
        prev && prev.id === activeSessionId
          ? { ...prev, version: admitted.session_version! }
          : prev,
      );
      persistGeneratedTitle(activeSessionId);
      const savedDraftKey = draftKey(activeSessionId);
      const draft = readDraft(savedDraftKey);
      if (draft.pending?.requestId === requestId) {
        saveDraft(savedDraftKey, { text: draft.text === outboundText ? "" : draft.text });
      }
      if (pendingSubmissionRef.current?.requestId === requestId) {
        pendingSubmissionRef.current = null;
        if (activeSessionIdRef.current === activeSessionId)
          setMessageText((text) => (text === outboundText ? "" : text));
      }
      accepted = true;
      await run.accept(activeSessionId, admitted.run_id);
    } catch (err) {
      if ((err as Error).name !== "AbortError" && !controller.signal.aborted) {
        console.error("Send failed", err);
        setMessageText(outboundText);
        await run.fail(err, activeSessionId);
      }
    } finally {
      run.finishSubmission(controller);
      if (
        !accepted &&
        controller.signal.aborted &&
        activeSessionIdRef.current === activeSessionId
      ) {
        setMessageText(outboundText);
      }
    }
  }

  function openEditSession() {
    if (!session) return;
    setEditingSession(true);
  }

  async function handleSaveSession(title: string, workDir: string) {
    if (!session || isDraft) return;
    setSavingSession(true);
    try {
      const workingDirectoryChanged = workDir.trim() !== (session.work_dir ?? "");
      let updated: SessionSummary = session;
      if (title.trim() !== (updated.title ?? ""))
        updated = await renameSession(updated, title.trim());
      if (workingDirectoryChanged) updated = await moveSession(updated, workDir.trim());
      setSession((prev) => (prev && prev.id === updated.id ? { ...prev, ...updated } : prev));
      if (workingDirectoryChanged) setWorkspace(null);
      setEditingSession(false);
    } catch (err) {
      showErrorToast(err);
    } finally {
      setSavingSession(false);
    }
  }

  async function handleDeleteSession() {
    if (!session || isDraft) return;
    setDeletingSession(true);
    try {
      await purgeSession(session);
      navigate({ to: "/sessions" });
    } catch (err) {
      showErrorToast(err);
    } finally {
      setDeletingSession(false);
    }
  }

  async function copySessionValue(value: string, kind: "id" | "path") {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedValue(kind);
      window.setTimeout(() => setCopiedValue(""), 1200);
    } catch (err) {
      showErrorToast(err, "Could not copy");
    }
  }

  const selectedAgentName = availableAgents.find((a) => a.id === selectedAgent)?.name;
  const selectableProviders = providers.filter(isProviderSelectable);
  const selectedProviderName = selectableProviders.find(
    (provider) => provider.id === selectedProvider,
  )?.name;
  const selectedModelInfo = (models[selectedProvider] ?? []).find(
    (model) => model.id === selectedModel,
  );
  const hasModels = Object.values(models).some((providerModels) => providerModels.length > 0);
  const latestUsage = latestAssistantUsage(session?.history ?? []) ?? run.latestRunUsage;
  const persistedCall = session?.latest_model_call;
  const sessionTitle =
    visibleStreamingTitle ||
    (streamingTitle || isTitleStreaming ? "Generating title..." : session?.title);
  const contextTokens = persistedCall?.context_tokens ?? contextTokenCount(latestUsage);
  const contextWindow = persistedCall?.context_window || selectedModelInfo?.context_window;
  const contextPercent = persistedCall?.context_percent
    ? `${Math.round(persistedCall.context_percent)}%`
    : formatContextPercent(contextTokens, contextWindow);
  const contextTokenLabel = contextTokens > 0 ? formatTokenCount(contextTokens) : "0k";
  const contextLabel = contextWindow
    ? `${contextTokenLabel} / ${formatTokenCount(contextWindow)} context${contextPercent ? ` (${contextPercent})` : ""}`
    : `${contextTokenLabel} context`;
  const toolCallsById = new Map<string, ToolCallPart>();
  const toolResultsById = new Map<string, ToolResultPart>();
  const modelCallsByMessageId = new Map(
    modelCalls
      .filter((call) => call.assistant_message_id)
      .map((call) => [call.assistant_message_id!, call]),
  );
  const agentNames = new Map(agents.map((agent) => [agent.id, agent.name]));
  for (const msg of session?.history ?? []) {
    for (const part of msg.content) {
      if (part.type === "tool_call") {
        const toolCall = part as ToolCallPart;
        toolCallsById.set(toolActivityKey(toolCall) ?? toolCall.call_id, toolCall);
      } else if (part.type === "tool_result") {
        const toolResult = part as ToolResultPart;
        toolResultsById.set(toolActivityKey(toolResult) ?? toolResult.call_id, toolResult);
      }
    }
  }
  const transcriptHistory = withFailedUserMessage(
    withStartedRunMessages(
      (session?.history ?? []).filter((message) => message.role !== "tool"),
      run.runs,
    ),
    run.failedRun?.kind === "action" ? undefined : run.failedRun?.message,
  );

  if (loading) {
    return (
      <div className="flex items-center gap-3 px-4 py-6 text-sm text-muted-foreground">
        <Spinner className="[&_svg]:size-6" />
        <span>Loading...</span>
      </div>
    );
  }

  if (!session) {
    return <div className="px-4 py-6 text-sm text-muted-foreground">Session not found.</div>;
  }

  return (
    <div className="relative flex h-full min-h-0 flex-col bg-background">
      <SessionHeader
        session={session}
        workspace={workspace}
        calls={modelCalls}
        inspection={inspection}
        onInspect={setInspection}
        isDraft={isDraft}
        title={sessionTitle}
        contextLabel={contextLabel}
        jsonMode={jsonMode}
        copiedValue={copiedValue}
        onJsonModeChange={() => setJSONMode((value) => !value)}
        onCopy={(value, kind) => void copySessionValue(value, kind)}
        onEdit={openEditSession}
        onDelete={() => setDeleteSessionOpen(true)}
      />
      <SessionTranscript
        notices={session.notices ?? []}
        runs={run.runs}
        messages={transcriptHistory}
        rawMessages={session.history}
        jsonMode={jsonMode}
        greeting={greeting}
        streamingText={visibleStreamingText}
        streamingParts={run.streamingParts}
        isReasoningStreaming={run.isReasoningStreaming}
        isStreaming={run.isStreaming}
        toolCallsById={toolCallsById}
        toolResultsById={toolResultsById}
        toolActivitiesById={run.toolActivities}
        modelCallsByMessageId={modelCallsByMessageId}
        modelCalls={modelCalls}
        onInspectCall={(callId) => setInspection({ callId })}
        agentNames={agentNames}
        failedRun={run.failedRun}
        permissionRequests={run.permissionRequests}
        permissionRepliesInFlight={run.permissionRepliesInFlight}
        onReplyPermission={(requestID, response) => void handleReplyPermission(requestID, response)}
        copiedFailedRunError={copiedFailedRunError}
        onCopyFailedRunError={() => void copyFailedRunError()}
        onRetry={() => void handleSend(undefined, run.failedRun ?? undefined)}
        scroll={transcriptScroll}
      />
      {run.questions.length > 0 && (
        <QuestionPanel
          questions={run.questions}
          onReply={run.replyQuestion}
          onAbort={run.isStreaming ? handleAbort : undefined}
        />
      )}
      <SessionQueue runs={run.runs} />
      <SessionComposer
        composerRef={composerRef}
        messageText={messageText}
        selectedAgent={selectedAgent}
        selectedAgentName={selectedAgentName}
        selectedProvider={selectedProvider}
        selectedModel={selectedModel}
        selectedVariant={selectedVariant}
        selectedProviderName={selectedProviderName}
        agents={availableAgents}
        providers={selectableProviders}
        models={models}
        macros={macros}
        actions={actions}
        hasModels={hasModels}
        isStreaming={run.isStreaming}
        isSubmitting={run.isSubmitting}
        isNearTranscriptBottom={transcriptScroll.isNearBottom}
        onMessageChange={changeMessageText}
        onAgentChange={(agentId) => {
          setSelectedAgent(agentId);
          persistLastAgentId(agentId);
        }}
        onModelChange={(modelRef, selectedVariant) => {
          const ref = splitModelRef(modelRef);
          const variants =
            models[ref.provider]?.find((model) => model.id === ref.model)?.variants ?? [];
          const preferredVariant = storedModelVariant(ref.provider, ref.model);
          const variant =
            selectedVariant === undefined
              ? preferredVariant && variants.includes(preferredVariant)
                ? preferredVariant
                : null
              : selectedVariant;
          setSelectedProvider(ref.provider);
          setSelectedModel(ref.model);
          setSelectedVariant(variant);
          persistModelVariant(ref.provider, ref.model, variant);
          persistLastModelRef(buildModelRef(ref.provider, ref.model, variant));
        }}
        onSubmit={() => void handleSend()}
        onAbort={handleAbort}
        onJumpToBottom={transcriptScroll.jumpToBottom}
      />
      <SessionDialogs
        session={session}
        editing={editingSession}
        saving={savingSession}
        deleteOpen={deleteSessionOpen}
        deleting={deletingSession}
        onEditingChange={setEditingSession}
        onDeleteOpenChange={setDeleteSessionOpen}
        onSave={(title, workDir) => void handleSaveSession(title, workDir)}
        onDelete={() => void handleDeleteSession()}
      />
    </div>
  );
}
