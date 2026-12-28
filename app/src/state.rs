use crate::client::{Catalog, Daemon, Item, Scope, Snapshot, string};
use crate::drafts::{self, Drafts, Writer};
use crate::runtime;
use anyhow::{Context, Result};
use rune::{TextEdit, Tx, Waker};
use serde_json::{Value, json};
use std::{collections::HashSet, sync::mpsc, time::Duration};
pub mod session;
pub mod settings;
mod sync;

#[derive(Clone, Copy, PartialEq)]
pub enum Menu {
    Session,
    Filter,
    Commands,
    Sessions,
    Projects,
    Agents,
    Models,
}

enum Update {
    Inspection(u64, Result<Value>),
    Edited(bool, Result<Value>),
    Commands(u64, Vec<Value>),
    Settings(u64, settings::Operation, Result<Value>),
    Connected(Result<(Daemon, Catalog)>),
    Scope(u64, Result<Scope>),
    Models(u64, Result<Vec<String>>),
    DraftError(bool),
    Change(u64, Value),
    Resumed(u64, Daemon),
    Interrupted(u64, bool),
    RetryRecent(u64),
    Sessions(u64, String, Result<Vec<Item>>),
    ProjectList(u64, Result<Value>),
    Projects(u64, u64, Result<Value>),
    Created(Result<String>),
    Sent(Result<Value>),
    Reply(Result<Value>),
    Snapshot(u64, Result<Snapshot>),
    RetrySnapshot(u64),
    Event(u64, Value),
    Disconnected(u64),
}

#[derive(Clone)]
struct Sender(mpsc::Sender<Update>, Waker);

impl Sender {
    fn send(&self, update: Update) {
        if self.0.send(update).is_ok() {
            (self.1)();
        }
    }
}

pub struct State {
    #[cfg(target_arch = "wasm32")]
    pub browser_path: String,
    #[cfg(target_arch = "wasm32")]
    pub requested_item: Option<String>,
    pub back: Vec<(String, String)>,
    pub forward: Vec<(String, String)>,
    pub collapsed_projects: HashSet<String>,
    pub panel_width: f32,
    pub preferences: settings::Preferences,
    pub filter: Option<String>,
    pub inspector: session::Inspector,
    pub commands: Vec<Value>,
    pub reasoning: String,
    pub settings: settings::Settings,
    pub api: Option<Daemon>,
    pub catalog: Catalog,
    pub current: Option<Snapshot>,
    pub id: String,
    pub project: String,
    pub agent: String,
    pub model: String,
    pub input: TextEdit,
    pub search: TextEdit,
    pub selection: usize,
    pub answers: Vec<TextEdit>,
    pub menu: Option<Menu>,
    pub sidebar: bool,
    pub drawer: bool,
    pub expanded: HashSet<String>,
    pub streaming: String,
    pub error: String,
    pub busy: bool,
    pub reconnecting: bool,
    pub draft_error: bool,
    drafts: Drafts,
    writer: Option<Writer>,
    scope_generation: u64,
    project_generation: u64,
    recent_generation: u64,
    recent_pending: bool,
    recent_dirty: bool,
    sync_generation: u64,
    changes: Option<runtime::Task>,
    pub sync_offline: bool,
    stale_snapshot: bool,
    pub loading_scope: bool,
    pub loading_models: bool,
    tracked_run: String,
    stream_run: String,
    pub run_error: Option<String>,
    generation: u64,
    live: bool,
    refreshing: bool,
    dirty: bool,
    feed: Option<runtime::Task>,
    sender: Sender,
    receiver: mpsc::Receiver<Update>,
}

impl State {
    pub fn new() -> Self {
        let drafts = drafts::path().and_then(|p| drafts::load(&p));
        let failed = drafts.is_err();
        let mut state = Self::with_drafts(drafts.unwrap_or_default());
        state.preferences = settings::Preferences::load().unwrap_or_default();
        state.draft_error = failed;
        state
    }

    fn with_drafts(drafts: Drafts) -> Self {
        let (tx, receiver) = mpsc::channel();
        let draft = drafts.get("").cloned().unwrap_or_default();
        Self {
            #[cfg(target_arch = "wasm32")]
            browser_path: String::new(),
            #[cfg(target_arch = "wasm32")]
            requested_item: None,
            back: vec![],
            forward: vec![],
            collapsed_projects: HashSet::new(),
            panel_width: 388.,
            preferences: settings::Preferences::default(),
            filter: None,
            inspector: session::Inspector::default(),
            commands: vec![],
            reasoning: String::new(),
            settings: settings::Settings::default(),
            api: None,
            catalog: Catalog::default(),
            current: None,
            id: String::new(),
            project: String::new(),
            agent: draft.agent,
            model: draft.model,
            input: TextEdit::new(draft.text),
            search: TextEdit::new(""),
            selection: 0,
            answers: vec![],
            menu: None,
            sidebar: true,
            drawer: false,
            expanded: HashSet::new(),
            streaming: String::new(),
            error: String::new(),
            busy: false,
            reconnecting: false,
            drafts,
            writer: None,
            scope_generation: 0,
            project_generation: 0,
            recent_generation: 0,
            recent_pending: false,
            recent_dirty: false,
            sync_generation: 0,
            changes: None,
            sync_offline: false,
            stale_snapshot: false,
            loading_scope: false,
            loading_models: false,
            tracked_run: String::new(),
            stream_run: String::new(),
            run_error: None,
            draft_error: false,
            generation: 0,
            live: false,
            refreshing: false,
            dirty: false,
            feed: None,
            sender: Sender(tx, std::sync::Arc::new(|| {})),
            receiver,
        }
    }

    pub fn setup(&mut self, wake: Waker) {
        #[cfg(target_arch = "wasm32")]
        {
            let legacy = rune::web::current_url()
                .and_then(|href| reqwest::Url::parse(&href).ok())
                .is_some_and(|url| url.path().starts_with("/console/"));
            rune_kit::syntax::set_web_highlights_url(if legacy {
                "/console/highlights.wasm"
            } else {
                "/app/highlights.wasm"
            });
            let notify = wake.clone();
            rune_kit::syntax::set_web_waker(move || notify());
        }
        self.sender.1 = wake;
        if !self.draft_error
            && let Ok(path) = drafts::path()
        {
            let sender = self.sender.clone();
            self.writer = Some(Writer::start(path, self.drafts.clone(), move |failed| {
                sender.send(Update::DraftError(failed))
            }));
        }
        self.connect();
    }

    pub fn connect(&mut self) {
        if self.busy {
            return;
        }
        self.busy = true;
        self.error.clear();
        let sender = self.sender.clone();
        runtime::spawn(async move {
            sender.send(Update::Connected(
                async {
                    let mut api = Daemon::discover().await?;
                    let catalog = api.catalog().await?;
                    Ok((api, catalog))
                }
                .await,
            ));
        });
    }

    pub fn save(&mut self) {
        let key = drafts::key(&self.id, &self.project);
        if self.input.text.is_empty() {
            self.drafts.remove(&key);
        } else {
            self.drafts.entry(key.clone()).or_default().update(
                &self.input.text,
                &self.agent,
                &self.model,
            );
        }
        if let Some(writer) = &self.writer {
            writer.edit(key.clone(), self.drafts.get(&key).cloned());
        }
    }

    fn restore(&mut self) {
        let draft = self.drafts.get(&drafts::key(&self.id, &self.project));
        self.input = TextEdit::new(draft.map_or("", |d| &d.text));
        if let Some(d) = draft {
            self.agent = d.agent.clone();
            self.model = d.model.clone();
        }
    }

    fn discard_submitted(&mut self, key: String) {
        if let Some(previous) = self.drafts.remove(&key)
            && let Some(writer) = &self.writer
        {
            writer.remove_if_unchanged(key, &previous);
        }
    }

    pub fn change_project(&mut self, project: String) {
        if self.busy || !self.id.is_empty() || self.project == project {
            return;
        }
        if let Some(writer) = &self.writer {
            writer.flush();
        }
        self.project = project;
        self.model.clear();
        self.restore();
        self.reload_scope();
    }

    fn reload_scope(&mut self) {
        self.scope_generation += 1;
        let Some(api) = self.api.clone() else {
            return;
        };
        let directory = self.directory();
        self.commands.clear();
        let id = self.id.clone();
        self.catalog.scope = Scope::default();
        self.loading_scope = true;
        self.loading_models = true;
        let generation = self.scope_generation;
        let sender = self.sender.clone();
        runtime::spawn(async move {
            tokio::join!(
                async { sender.send(Update::Scope(generation, api.scope(&directory).await)) },
                async {
                    sender.send(Update::Commands(
                        generation,
                        session::commands(&api, &id, &directory).await,
                    ))
                },
                async { sender.send(Update::Models(generation, api.models(&directory).await)) }
            );
        });
    }

    pub fn directory(&self) -> String {
        self.current
            .as_ref()
            .map(|v| string(&v.detail, "work_dir"))
            .filter(|v| !v.is_empty())
            .or_else(|| {
                self.catalog
                    .projects
                    .iter()
                    .find(|p| p.id == self.project)
                    .map(|p| p.path.as_str())
            })
            .unwrap_or(&self.project)
            .to_owned()
    }

    pub fn agents(&self) -> impl Iterator<Item = &Item> {
        let directory = !self.project.is_empty()
            || self
                .current
                .as_ref()
                .is_some_and(|c| !string(&c.detail, "work_dir").is_empty());
        self.catalog.scope.agents.iter().filter(move |a| {
            directory
                || !a
                    .tools
                    .iter()
                    .any(|t| self.catalog.scope.directory_tools.contains(t))
        })
    }

    pub fn select_agent(&mut self, id: &str) {
        let next = self
            .agents()
            .find(|a| a.id == id)
            .or_else(|| self.agents().next())
            .map(|a| a.id.clone())
            .unwrap_or_default();
        if self.agent != next {
            self.model.clear();
        }
        self.agent = next;
    }

    pub fn show(&mut self, menu: Option<Menu>, tx: &mut Tx) {
        if self.settings.locked() {
            return;
        }
        self.settings.close();
        self.menu = menu;
        self.selection = 0;
        self.search.clear();
        self.drawer = false;
        tx.focus(
            match menu {
                Some(Menu::Session) => "edit-session",
                Some(_) => "search",
                None => "prompt",
            },
            false,
        );
    }

    pub fn new_session(&mut self, tx: &mut Tx) {
        if self.busy || self.settings.locked() {
            return;
        }
        if let Some(id) = &self.filter {
            if id != &self.project {
                self.model.clear();
            }
            self.project = id.clone();
        }
        self.open(String::new(), tx);
    }

    pub fn navigate(&mut self, forward: bool, tx: &mut Tx) {
        if self.busy || self.settings.locked() {
            return;
        }
        let (from, to) = if forward {
            (&mut self.forward, &mut self.back)
        } else {
            (&mut self.back, &mut self.forward)
        };
        if let Some((id, project)) = from.pop() {
            to.push((self.id.clone(), self.project.clone()));
            if self.project != project {
                self.model.clear();
            }
            self.project = project;
            self.load_session(id, tx);
        }
    }

    pub fn open(&mut self, id: String, tx: &mut Tx) {
        if self.busy || self.settings.locked() {
            return;
        }
        if id != self.id {
            self.back.push((self.id.clone(), self.project.clone()));
            self.forward.clear();
        }
        self.load_session(id, tx);
    }

    pub(crate) fn load_session(&mut self, id: String, tx: &mut Tx) {
        self.show(None, tx);
        if let Some(writer) = &self.writer {
            writer.flush();
        }
        if let Some(task) = self.feed.take() {
            task.abort();
        }
        self.generation += 1;
        self.scope_generation += 1;
        self.id = id;
        self.inspector.close();
        self.commands.clear();
        self.reasoning.clear();
        self.restore();
        self.current = None;
        self.answers.clear();
        self.expanded.clear();
        self.streaming.clear();
        self.stream_run.clear();
        self.tracked_run.clear();
        self.run_error = None;
        self.error.clear();
        self.live = false;
        self.reconnecting = false;
        self.refreshing = false;
        self.stale_snapshot = false;
        self.dirty = false;
        if self.id.is_empty() {
            self.reload_scope();
            return;
        }
        self.loading_scope = true;
        self.refresh();
        self.start_feed();
    }

    fn start_feed(&mut self) {
        if let Some(task) = self.feed.take() {
            task.abort();
        }
        let Some(api) = self.api.clone() else { return };
        let id = self.id.clone();
        let sender = self.sender.clone();
        let generation = self.generation;
        self.feed = Some(runtime::spawn(async move {
            let mut cursor = 0;
            loop {
                let _ = api
                    .stream(&id, &mut cursor, |v| {
                        sender.send(Update::Event(generation, v))
                    })
                    .await;
                sender.send(Update::Disconnected(generation));
                runtime::sleep(Duration::from_secs(2)).await;
            }
        }));
    }

    fn refresh(&mut self) {
        if self.refreshing {
            self.dirty = true;
            return;
        }
        let Some(api) = self.api.clone() else { return };
        self.refreshing = true;
        self.refresh_inspector();
        let id = self.id.clone();
        let generation = self.generation;
        let sender = self.sender.clone();
        runtime::spawn(async move {
            sender.send(Update::Snapshot(generation, api.snapshot(&id).await));
        });
    }

    fn recent(&mut self) {
        if self.recent_pending {
            self.recent_dirty = true;
            return;
        }
        if let Some(api) = self.api.clone() {
            self.recent_pending = true;
            self.recent_generation += 1;
            let revision = self.recent_generation;
            let sender = self.sender.clone();
            let id = self.id.clone();
            runtime::spawn(async move {
                sender.send(Update::Sessions(revision, id, api.sessions().await));
            });
        }
    }

    pub fn send(&mut self, tx: &mut Tx) {
        let Some(api) = self.api.clone() else { return };
        if self.busy
            || self.loading_scope
            || !self.agents().any(|a| a.id == self.agent)
            || self.input.text.trim().is_empty()
            || (!self.id.is_empty() && self.current.is_none())
        {
            return;
        }
        if self.model.is_empty()
            && !self
                .agents()
                .any(|agent| agent.id == self.agent && !agent.model_ref.is_empty())
        {
            self.show(Some(Menu::Models), tx);
            return;
        }
        self.error.clear();
        self.run_error = None;
        self.busy = true;
        if self.id.is_empty() {
            let project = self.project.clone();
            let message = self.input.text.clone();
            let sender = self.sender.clone();
            runtime::spawn(async move {
                sender.send(Update::Created(api.create(&project, message.trim()).await));
            });
        } else {
            self.admit(api);
        }
    }

    pub fn restore_failed(&mut self, tx: &mut Tx) {
        if self.busy || !self.input.text.is_empty() {
            return;
        }
        let Some(run) = self.failed_message() else {
            return;
        };
        let text = run.message.clone();
        let agent = string(&run.agent, "id").to_owned();
        let model = string(&run.agent, "model_ref").to_owned();
        if self.agents().any(|v| v.id == agent) {
            self.agent = agent;
            self.model = model;
        }
        self.input = TextEdit::new(text);
        self.save();
        tx.focus("prompt", false);
    }

    pub fn failed_message(&self) -> Option<&crate::client::Run> {
        let current = self.current.as_ref()?;
        if current.run.is_some() {
            return None;
        }
        current
            .runs
            .iter()
            .rev()
            .find(|r| self.tracked_run.is_empty() || self.tracked_run == r.id)
            .filter(|r| r.status == "failed" && !r.message.is_empty() && r.action.is_empty())
    }

    fn admit(&mut self, api: Daemon) {
        let id = self.id.clone();
        let directory = self.directory();
        let draft = self.drafts.entry(id.clone()).or_default();
        draft.update(&self.input.text, &self.agent, &self.model);
        let body = json!({
            "request_id": draft.request(),
            "message": draft.text,
            "agent_id": draft.agent,
            "model_ref": draft.model
        });
        let saved = self.writer.as_ref().map(|writer| {
            writer.edit(id.clone(), Some(draft.clone()));
            writer.checkpoint()
        });
        let sender = self.sender.clone();
        runtime::spawn(async move {
            let result = async {
                if let Some(saved) = saved
                    && !matches!(saved.await, Ok(Ok(())))
                {
                    sender.send(Update::DraftError(true));
                }
                let (route, body) = if session::is_command(&body) {
                    let commands = session::load_commands(&api, &id, &directory).await?;
                    session::invocation(body, &commands)?
                } else {
                    ("message".into(), body)
                };
                let admitted = api.post(&format!("/sessions/{id}/{route}"), body).await?;
                anyhow::ensure!(
                    !string(&admitted, "run_id").is_empty(),
                    "Daemon did not confirm admission"
                );
                Ok(admitted)
            }
            .await;
            sender.send(Update::Sent(result));
        });
    }

    pub fn reply(&mut self, action: String, body: Value) {
        let Some(api) = self.api.clone() else { return };
        if self.busy {
            return;
        }
        self.busy = true;
        self.error.clear();
        let path = format!("/sessions/{}/{action}", self.id);
        let sender = self.sender.clone();
        runtime::spawn(async move {
            sender.send(Update::Reply(api.post(&path, body).await));
        });
    }

    fn event(&mut self, event: Value) {
        let kind = string(&event, "type");
        if kind == "session.events.synchronized" {
            self.live = true;
            self.reconnecting = false;
            self.refresh();
        } else if self.live {
            let run = string(&event["data"], "run_id");
            let matches = run.is_empty()
                || if self.stream_run.is_empty() {
                    self.tracked_run.is_empty() || self.tracked_run == run
                } else {
                    self.stream_run == run
                };
            match kind {
                "session.run.started" => {
                    self.stale_snapshot = self.refreshing;
                    self.reasoning.clear();
                    self.tracked_run = run.to_owned();
                    self.stream_run.clear();
                    self.streaming.clear();
                    self.run_error = None;
                    self.refresh();
                }
                "session.reasoning.delta" if matches => {
                    self.stream_run = run.to_owned();
                    self.reasoning.push_str(string(&event["data"], "delta"));
                }
                "session.text.delta" if matches => {
                    self.stream_run = run.to_owned();
                    self.streaming.push_str(string(&event["data"], "delta"));
                }
                "session.message.created"
                | "session.run.completed"
                | "session.run.failed"
                | "session.run.aborted" => {
                    if matches {
                        self.reasoning.clear();
                        self.streaming.clear();
                        self.stream_run.clear();
                    }
                    if matches && kind == "session.run.failed" {
                        self.run_error = Some(
                            event["data"]["error_message"]
                                .as_str()
                                .unwrap_or("Run failed")
                                .to_owned(),
                        );
                    }
                    if kind != "session.message.created" {
                        self.recent();
                    }
                    self.refresh();
                }
                _ if kind.starts_with("session.run.")
                    || kind.starts_with("session.permission.")
                    || kind.starts_with("session.question.")
                    || matches!(
                        kind,
                        "session.tool.updated" | "session.tool.completed" | "session.tool.failed"
                    ) =>
                {
                    self.refresh()
                }
                _ => {}
            }
        }
    }

    fn apply(&mut self, update: Update, tx: &mut Tx) -> Result<()> {
        match update {
            Update::Commands(g, commands) if g == self.scope_generation => self.commands = commands,
            Update::Inspection(g, result) if g == self.inspector.generation => {
                self.inspector.receive(result);
                if self.inspector.dirty {
                    self.refresh_inspector();
                }
            }
            Update::Edited(deleted, result) => self.edited(deleted, result, tx),
            Update::Settings(g, op, result) => self.settings_result(g, op, result, tx),
            Update::Connected(result) => {
                self.busy = false;
                let (api, catalog) = result?;
                self.recent_generation += 1;
                self.recent_pending = false;
                self.recent_dirty = false;
                self.api = Some(api);
                self.catalog = catalog;
                self.watch_changes();
                #[cfg(target_arch = "wasm32")]
                if self.browser_path.is_empty() {
                    self.route(&rune::web::current_url().unwrap_or_default(), tx);
                    return Ok(());
                }
                if self.id.is_empty() {
                    self.reload_scope();
                    tx.focus("prompt", false);
                } else {
                    self.open(self.id.clone(), tx);
                }
            }
            Update::Scope(g, result) if g == self.scope_generation => {
                self.loading_scope = false;
                let models = std::mem::take(&mut self.catalog.scope.models);
                self.catalog.scope = result?;
                self.catalog.scope.models = models;
                self.select_agent(&self.agent.clone());
            }
            Update::Models(g, result) if g == self.scope_generation => {
                self.loading_models = false;
                self.catalog.scope.models = result?;
            }
            Update::DraftError(failed) => self.draft_error = failed,
            Update::Change(g, event) if g == self.sync_generation => self.change(event),
            Update::Interrupted(g, legacy) if g == self.sync_generation => {
                self.sync_offline = !legacy;
                if legacy {
                    self.recent();
                }
            }
            Update::Resumed(g, api) if g == self.sync_generation => {
                self.api = Some(api);
                if !self.id.is_empty() {
                    self.generation += 1;
                    self.refreshing = false;
                    self.dirty = false;
                    self.stale_snapshot = false;
                    self.live = false;
                    self.start_feed();
                }
            }
            Update::ProjectList(g, result) if g == self.project_generation => {
                self.update_projects(serde_json::from_value(result?)?);
            }
            Update::RetryRecent(g) if g == self.recent_generation => self.recent(),
            Update::Sessions(g, id, result) if g == self.recent_generation => {
                self.recent_pending = false;
                if std::mem::take(&mut self.recent_dirty) {
                    self.recent();
                } else if let Ok(sessions) = result {
                    self.catalog.sessions = sessions;
                    if !id.is_empty()
                        && self.id == id
                        && !self.catalog.sessions.iter().any(|s| s.id == id)
                    {
                        if self.busy || self.settings.visible {
                            self.retry_recent(g);
                        } else {
                            self.back.retain(|(key, _)| key != &id);
                            self.forward.retain(|(key, _)| key != &id);
                            self.load_session(String::new(), tx);
                            self.error = "This session is no longer available.".into();
                        }
                    }
                } else {
                    self.retry_recent(g);
                }
            }
            Update::Projects(revision, g, result) if revision == self.project_generation => {
                let result = result.and_then(|value| {
                    self.update_projects(serde_json::from_value(value.clone())?);
                    Ok(value)
                });
                self.settings_result(g, settings::Operation::List, result, tx);
            }
            Update::Created(result) => {
                self.busy = false;
                let id = result?;
                let key = drafts::key("", &self.project);
                self.discard_submitted(key);
                self.back.push((String::new(), self.project.clone()));
                self.forward.clear();
                self.id = id;
                self.busy = true;
                self.admit(self.api.clone().context("Disconnected")?);
            }
            Update::Sent(result) => {
                self.busy = false;
                if result.is_ok() {
                    self.input.clear();
                    self.discard_submitted(self.id.clone());
                    if let Some(writer) = &self.writer {
                        writer.flush();
                    }
                }
                if self.current.is_none() {
                    self.open(self.id.clone(), tx);
                } else {
                    self.refresh();
                }
                if let Ok(v) = &result
                    && self.current.as_ref().is_none_or(|s| s.run.is_none())
                {
                    self.tracked_run = string(v, "run_id").to_owned();
                    if let Some(session) = &mut self.current {
                        session.run = Some(self.tracked_run.clone());
                    }
                }
                self.recent();
                tx.focus("prompt", false);
                result?;
            }
            Update::Reply(result) => {
                self.busy = false;
                self.refresh();
                result?;
            }
            Update::RetrySnapshot(g) if g == self.generation && !self.refreshing => self.refresh(),
            Update::Snapshot(g, result) if g == self.generation => {
                self.refreshing = false;
                if self.dirty {
                    self.dirty = false;
                    self.refresh();
                }
                if std::mem::take(&mut self.stale_snapshot) {
                    return Ok(());
                }
                let snapshot = match result {
                    Ok(snapshot) => snapshot,
                    Err(e) => {
                        if !self.refreshing && self.api.is_some() {
                            let sender = self.sender.clone();
                            runtime::spawn(async move {
                                runtime::sleep(Duration::from_secs(3)).await;
                                sender.send(Update::RetrySnapshot(g));
                            });
                        }
                        self.error = format!("Could not refresh session: {e}");
                        return Ok(());
                    }
                };
                if self.error.starts_with("Could not refresh session: ") {
                    self.error.clear();
                }
                if !self.busy
                    && let Some(request) = self
                        .drafts
                        .get(&self.id)
                        .and_then(|d| d.request_id.as_ref())
                    && let Some(admitted) = snapshot.runs.iter().find(|r| r.request_id == *request)
                {
                    if self.tracked_run.is_empty()
                        || admitted.status != "queued" && snapshot.run.is_none()
                    {
                        self.tracked_run = admitted.id.clone();
                    }
                    self.input.clear();
                    self.discard_submitted(self.id.clone());
                    self.error.clear();
                }
                if let Some(failure) = snapshot.failure(&self.tracked_run) {
                    self.run_error = Some(failure);
                }
                if let Some(active) = &snapshot.run {
                    if active != &self.tracked_run {
                        self.streaming.clear();
                        self.reasoning.clear();
                        self.stream_run.clear();
                        self.run_error = None;
                    }
                    self.tracked_run = active.clone();
                }
                if self.current.as_ref().and_then(|c| c.question.as_ref())
                    != snapshot.question.as_ref()
                {
                    self.answers = snapshot
                        .question
                        .as_ref()
                        .map(|q| {
                            crate::client::items(&q["questions"])
                                .iter()
                                .map(|_| TextEdit::new(""))
                                .collect()
                        })
                        .unwrap_or_default();
                }
                let initial = self.current.is_none();
                let project = ["project_id", "workspace_id", "work_dir"]
                    .into_iter()
                    .map(|key| string(&snapshot.detail, key))
                    .find(|v| !v.is_empty())
                    .unwrap_or_default()
                    .to_owned();
                let reload = initial
                    || self.project != project
                    || self
                        .current
                        .as_ref()
                        .is_some_and(|v| v.detail["work_dir"] != snapshot.detail["work_dir"]);
                self.project = project;
                self.current = Some(snapshot);
                if initial && !self.drafts.contains_key(&self.id) {
                    let call = self.current.as_ref().unwrap().detail["latest_model_call"].clone();
                    let agent = string(&call, "agent_id");
                    if !agent.is_empty() {
                        self.agent = agent.to_owned();
                    }
                    if !string(&call, "model_ref").is_empty() {
                        self.model = string(&call, "model_ref").to_owned();
                    }
                }
                if reload {
                    self.reload_scope();
                }
            }
            Update::Event(g, v) if g == self.generation => self.event(v),
            Update::Disconnected(g) if g == self.generation => {
                self.live = false;
                self.reconnecting = true;
                self.reasoning.clear();
                self.streaming.clear();
                self.stream_run.clear();
            }
            _ => {}
        }
        Ok(())
    }

    pub fn poll(&mut self, _: f64, tx: &mut Tx) -> bool {
        let mut changed = false;
        while let Ok(update) = self.receiver.try_recv() {
            changed = true;
            if let Err(e) = self.apply(update, tx) {
                self.error = e.to_string();
            }
        }
        #[cfg(target_arch = "wasm32")]
        self.sync_url(tx);
        changed
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::client::Run;
    use crate::drafts::Draft;

    #[test]
    fn stale_sync_updates_cannot_replace_newer_state() -> Result<()> {
        let mut state = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        state.sync_generation = 2;
        state.recent_generation = 3;
        state.recent_pending = true;
        state.apply(Update::Interrupted(1, false), &mut tx)?;
        assert!(!state.sync_offline);
        state.apply(
            Update::Sessions(2, String::new(), Ok(vec![Item::default()])),
            &mut tx,
        )?;
        assert!(state.catalog.sessions.is_empty());
        assert!(state.recent_pending);
        state.apply(
            Update::Change(2, json!({"type":"session.created"})),
            &mut tx,
        )?;
        assert!(state.recent_dirty);
        state.apply(
            Update::Sessions(3, String::new(), Ok(vec![Item::default()])),
            &mut tx,
        )?;
        assert!(state.catalog.sessions.is_empty());
        Ok(())
    }

    #[test]
    fn remote_deletion_keeps_local_drafts_and_clears_history() -> Result<()> {
        let mut state = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        state.input = TextEdit::new("unsent");
        state.save();
        state.open("removed".into(), &mut tx);
        state.input = TextEdit::new("local");
        state.save();
        state.back.push(("removed".into(), String::new()));
        state.apply(Update::Sessions(0, "removed".into(), Ok(vec![])), &mut tx)?;
        assert_eq!(state.input.text, "unsent");
        assert_eq!(state.drafts["removed"].text, "local");
        assert!(!state.back.iter().any(|(id, _)| id == "removed"));
        Ok(())
    }

    #[test]
    fn history_restores_project_drafts_and_discards_forward_branch() {
        let mut s = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        s.change_project("alpha".into());
        s.input = TextEdit::new("alpha draft");
        s.save();
        s.open("other".into(), &mut tx);
        s.project = "beta".into();
        s.navigate(false, &mut tx);
        assert_eq!(s.project, "alpha");
        assert_eq!(s.input.text, "alpha draft");
        s.navigate(true, &mut tx);
        assert_eq!(s.id, "other");
        assert_eq!(s.project, "beta");
        s.navigate(false, &mut tx);
        s.open("third".into(), &mut tx);
        assert!(s.forward.is_empty());
    }

    #[test]
    fn new_session_uses_its_own_project_draft() {
        let mut state = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        state.change_project("alpha".into());
        state.agent = "build".into();
        state.model = "local/code".into();
        state.input = TextEdit::new("edit alpha");
        state.save();
        state.open("session-b".into(), &mut tx);
        state
            .apply(
                Update::Snapshot(
                    state.generation,
                    Ok(Snapshot {
                        detail: json!({"project_id":"beta","work_dir":"/beta"}),
                        ..Snapshot::default()
                    }),
                ),
                &mut tx,
            )
            .unwrap();
        state.open(String::new(), &mut tx);
        assert_eq!(state.project, "beta");
        assert!(state.input.text.is_empty());
        let old = state.scope_generation;
        state.change_project("alpha".into());
        state
            .apply(Update::Models(old, Ok(vec!["beta/model".into()])), &mut tx)
            .unwrap();
        assert!(state.catalog.scope.models.is_empty());
        assert_eq!(state.input.text, "edit alpha");
        assert_eq!(state.agent, "build");
        assert_eq!(state.model, "local/code");
    }

    #[test]
    fn unrelated_run_events_do_not_corrupt_the_stream() {
        let mut state = State::with_drafts(Drafts::new());
        state.live = true;
        state.event(json!({"type":"session.text.delta","data":{"run_id":"one","delta":"hello"}}));
        state.event(json!({"type":"session.run.aborted","data":{"run_id":"two"}}));
        state.event(json!({"type":"session.message.created","data":{"run_id":"two"}}));
        state.event(json!({"type":"session.text.delta","data":{"run_id":"two","delta":"other"}}));
        state.event(json!({"type":"session.text.delta","data":{"run_id":"one","delta":" world"}}));
        assert_eq!(state.streaming, "hello world");
        state.event(json!({"type":"session.run.completed","data":{"run_id":"one"}}));
        assert!(state.streaming.is_empty());
    }

    #[test]
    fn reconcile_lost_admission_response_and_failure_while_disconnected() {
        let mut state = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        state.open("session".into(), &mut tx);
        state.input = TextEdit::new("run tests");
        state.save();
        let request_id = state.drafts.get_mut("session").unwrap().request();
        state
            .apply(Update::Sent(Err(anyhow::anyhow!("timeout"))), &mut tx)
            .unwrap_err();
        assert_eq!(
            state.drafts.get_mut("session").unwrap().request(),
            request_id
        );
        state.event(json!({"type":"session.run.failed","data":{"run_id":"one"}}));
        state.event(json!({"type":"session.events.synchronized"}));
        let snapshot = Snapshot {
            runs: vec![
                Run {
                    id: "one".into(),
                    request_id,
                    status: "failed".into(),
                    error_message: "provider unavailable".into(),
                    sequence: 1,
                    ..Run::default()
                },
                Run {
                    id: "other".into(),
                    status: "aborted".into(),
                    sequence: 2,
                    ..Run::default()
                },
            ],
            ..Snapshot::default()
        };
        state
            .apply(Update::Snapshot(state.generation, Ok(snapshot)), &mut tx)
            .unwrap();
        assert_eq!(state.run_error.as_deref(), Some("provider unavailable"));
        assert!(state.input.text.is_empty());
        assert!(!state.drafts.contains_key("session"));
    }

    #[test]
    fn switching_sessions_restores_drafts_and_rejects_late_events() {
        let mut state = State::with_drafts(Drafts::from([
            (
                "".to_owned(),
                Draft {
                    text: "first draft".to_owned(),
                    ..Draft::default()
                },
            ),
            (
                "two".to_owned(),
                Draft {
                    text: "second draft".to_owned(),
                    ..Draft::default()
                },
            ),
        ]));
        let mut tx = Tx::default();
        assert_eq!(state.input.text, "first draft");
        state.open("two".to_owned(), &mut tx);
        assert_eq!(state.input.text, "second draft");
        let old = state.generation;
        state.open(String::new(), &mut tx);
        state
            .apply(
                Update::Event(old, json!({"type":"session.events.synchronized"})),
                &mut tx,
            )
            .unwrap();
        assert!(!state.live);
        assert_eq!(state.input.text, "first draft");
    }

    #[test]
    fn reconnect_ignores_replay_and_replaces_partial_text() {
        let mut state = State::with_drafts(Drafts::new());
        let delta = json!({"type":"session.text.delta","data":{"delta":"ok"}});
        let sync = json!({"type":"session.events.synchronized"});
        state.event(sync.clone());
        state.event(delta.clone());
        assert_eq!(state.streaming, "ok");
        state
            .apply(Update::Disconnected(0), &mut Tx::default())
            .unwrap();
        state.event(delta.clone());
        assert!(state.streaming.is_empty());
        state.event(sync);
        state.event(delta);
        assert_eq!(state.streaming, "ok");
        state.event(json!({"type":"session.message.created"}));
        assert!(state.streaming.is_empty());
    }

    #[test]
    fn directory_scoped_agents_need_a_project_or_folder() {
        let mut state = State::with_drafts(Drafts::new());
        state.catalog.scope.directory_tools.push("read".into());
        state.catalog.scope.agents.push(Item {
            id: "build".into(),
            tools: vec!["read".into()],
            ..Item::default()
        });
        state.select_agent("build");
        assert!(state.agent.is_empty());
        state.project = "project".into();
        state.select_agent("build");
        assert_eq!(state.agent, "build");
    }
}
