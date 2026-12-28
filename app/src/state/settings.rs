use super::*;
use reqwest::Method;

#[derive(Default, serde::Deserialize, serde::Serialize)]
#[serde(default)]
pub struct Preferences {
    pub name: String,
    pub light: bool,
}

impl Preferences {
    #[cfg(not(target_arch = "wasm32"))]
    fn path() -> Result<std::path::PathBuf> {
        Ok(crate::client::directory("XDG_CONFIG_HOME", ".config")?.join("desktop.json"))
    }
    pub fn load() -> Result<Self> {
        #[cfg(target_arch = "wasm32")]
        return match crate::web::read("wingman.preferences")? {
            Some(data) => Ok(serde_json::from_str(&data)?),
            None => Ok(Self {
                name: crate::web::read("wingman_display_name")?.unwrap_or_default(),
                light: false,
            }),
        };
        #[cfg(not(target_arch = "wasm32"))]
        Ok(serde_json::from_slice(&std::fs::read(Self::path()?)?)?)
    }
    fn save(&self) -> Result<()> {
        #[cfg(target_arch = "wasm32")]
        return crate::web::write("wingman.preferences", &serde_json::to_string(self)?);
        #[cfg(not(target_arch = "wasm32"))]
        drafts::write(&Self::path()?, self)
    }
}

#[derive(Clone, Copy, Default, PartialEq, Eq)]
pub enum Page {
    #[default]
    Home,
    Providers,
    Agents,
    Projects,
    Tools,
    Servers,
    Plugins,
    Clients,
    Appearance,
}

impl Page {
    pub const ALL: [Self; 8] = [
        Self::Providers,
        Self::Agents,
        Self::Projects,
        Self::Tools,
        Self::Servers,
        Self::Plugins,
        Self::Clients,
        Self::Appearance,
    ];

    pub fn title(self) -> &'static str {
        match self {
            Self::Home => "Settings",
            Self::Providers => "Providers",
            Self::Agents => "Agents",
            Self::Projects => "Projects",
            Self::Tools => "Tools",
            Self::Servers => "MCP servers",
            Self::Plugins => "Registered plugins",
            Self::Clients => "Clients",
            Self::Appearance => "Appearance",
        }
    }

    fn path(self) -> &'static str {
        match self {
            Self::Home | Self::Appearance => "",
            Self::Providers => "/provider",
            Self::Agents => "/agents",
            Self::Projects => "/projects",
            Self::Tools => "/tools",
            Self::Servers => "/mcp",
            Self::Plugins => "/plugins",
            Self::Clients => "/clients",
        }
    }
}

#[derive(Clone, Copy, PartialEq)]
pub(super) enum Operation {
    List,
    Save,
    Start,
    Poll,
    Cancel,
}

#[derive(Default)]
pub struct Settings {
    pub light: bool,
    pub visible: bool,
    pub page: Page,
    pub rows: Vec<Value>,
    pub selected: Option<Value>,
    pub key: TextEdit,
    pub name: TextEdit,
    pub identifier: TextEdit,
    pub instructions: TextEdit,
    pub tools: TextEdit,
    pub schema: TextEdit,
    pub picker: Option<Page>,
    pub query: TextEdit,
    pub confirm: bool,
    pub error: String,
    pub notice: String,
    pub attempt: Option<Value>,
    pending: Option<Operation>,
    generation: u64,
}

impl Settings {
    pub(super) fn refreshable(&self) -> bool {
        self.visible
            && self.selected.is_none()
            && !self.locked()
            && matches!(self.pending, None | Some(Operation::List))
            && !matches!(self.page, Page::Home | Page::Appearance)
    }

    pub fn loading(&self) -> bool {
        self.pending.is_some()
    }
    pub fn locked(&self) -> bool {
        self.attempt.is_some()
            || matches!(
                self.pending,
                Some(Operation::Save | Operation::Start | Operation::Cancel)
            )
    }
    pub fn close(&mut self) {
        *self = Self {
            generation: self.generation + 1,
            ..Self::default()
        };
    }
    pub fn select(&mut self, row: Value) {
        if self.locked() {
            return;
        }
        self.key = TextEdit::new("").secure();
        self.name = TextEdit::new(string(&row, "name"));
        self.identifier = TextEdit::new(string(
            &row,
            if self.page == Page::Projects {
                "path"
            } else {
                "model_ref"
            },
        ));
        self.instructions = TextEdit::new(string(&row, "instructions"));
        self.schema = TextEdit::new(if row["output_schema"].is_object() {
            serde_json::to_string_pretty(&row["output_schema"]).unwrap_or_default()
        } else {
            String::new()
        });
        self.tools = TextEdit::new(
            crate::client::items(&row["tools"])
                .iter()
                .filter_map(Value::as_str)
                .collect::<Vec<_>>()
                .join(", "),
        );
        self.confirm = false;
        self.error.clear();
        self.notice.clear();
        self.selected = Some(row);
    }
    fn id(&self) -> &str {
        self.selected.as_ref().map_or("", |v| string(v, "id"))
    }
    pub fn tool_names(&self) -> Vec<&str> {
        self.tools
            .text
            .split(',')
            .map(str::trim)
            .filter(|v| !v.is_empty())
            .collect()
    }

    pub fn toggle_tool(&mut self, tool: &str) {
        let mut names = self.tool_names();
        if names.contains(&tool) {
            names.retain(|name| *name != tool);
        } else {
            names.push(tool);
        }
        self.tools = TextEdit::new(names.join(", "));
    }

    fn agent_body(&self) -> Result<Value> {
        let mut body = json!({"name":self.name.text.trim(),"instructions":self.instructions.text,"model_ref":self.identifier.text.trim(),"tools":self.tool_names()});
        if !self.schema.text.trim().is_empty() {
            let schema: serde_json::Map<String, Value> = serde_json::from_str(&self.schema.text)
                .context("Output schema must be a JSON object.")?;
            body["output_schema"] = Value::Object(schema);
        } else if self
            .selected
            .as_ref()
            .is_some_and(|v| v["output_schema"].is_object())
        {
            body["output_schema"] = json!({});
        }
        if let Some(original) = self.selected.as_ref().filter(|_| !self.id().is_empty()) {
            let mut initial = Settings::default();
            initial.select(original.clone());
            let fields = body.as_object_mut().context("Invalid agent data")?;
            for (key, unchanged) in [
                ("name", self.name.text == initial.name.text),
                (
                    "instructions",
                    self.instructions.text == initial.instructions.text,
                ),
                ("model_ref", self.identifier.text == initial.identifier.text),
                ("tools", self.tool_names() == initial.tool_names()),
                ("output_schema", self.schema.text == initial.schema.text),
            ] {
                if unchanged {
                    fields.remove(key);
                }
            }
        }
        Ok(body)
    }
}

pub(crate) fn segment(id: &str) -> bool {
    !matches!(id, "" | "." | "..")
        && !id.contains(['/', '\\', '%', '?', '#'])
        && !id.chars().any(char::is_control)
}

impl State {
    pub fn settings_page(&mut self, page: Page) {
        if self.settings.locked() || self.busy {
            return;
        }
        self.drawer = false;
        self.menu = None;
        self.settings.close();
        #[cfg(target_arch = "wasm32")]
        {
            self.requested_item = None;
        }
        self.settings.visible = true;
        self.settings.page = page;
        if page == Page::Appearance {
            self.settings.light = self.preferences.light;
            self.settings.name = TextEdit::new(self.preferences.name.clone());
        } else if page != Page::Home {
            self.refresh_settings();
        }
    }

    pub(super) fn refresh_settings(&mut self) {
        let page = self.settings.page;
        let path = if page == Page::Projects {
            self.api.as_ref().map_or(page.path(), Daemon::projects_path)
        } else {
            page.path()
        };
        self.settings.pending = None;
        self.settings_request(Operation::List, Method::GET, path.into(), None);
    }

    fn settings_request(
        &mut self,
        op: Operation,
        method: Method,
        path: String,
        body: Option<Value>,
    ) {
        let Some(api) = self.api.clone() else {
            self.settings.error = "Connect to the local daemon first.".into();
            return;
        };
        let page = self.settings.page;
        let directory = if op == Operation::List && matches!(page, Page::Providers | Page::Tools) {
            self.directory()
        } else {
            String::new()
        };
        let settings = &mut self.settings;
        if settings.loading()
            && !(op == Operation::Cancel && settings.pending == Some(Operation::Poll))
        {
            return;
        }
        settings.generation += 1;
        settings.pending = Some(op);
        settings.error.clear();
        settings.notice.clear();
        let generation = settings.generation;
        let sender = self.sender.clone();
        if page == Page::Projects && op == Operation::List {
            self.project_generation += 1;
            let revision = self.project_generation;
            runtime::spawn(async move {
                sender.send(Update::Projects(revision, generation, api.get(&path).await));
            });
            return;
        }
        runtime::spawn(async move {
            if op == Operation::Poll {
                runtime::sleep(Duration::from_secs(1)).await;
            }
            let result = if page == Page::Agents && op == Operation::List {
                api.stored_agents().await
            } else if op == Operation::Cancel {
                async {
                    api.json(method, &path, None, "").await?;
                    api.get(&path).await
                }
                .await
            } else {
                api.json(method, &path, body, &directory).await
            };
            sender.send(Update::Settings(generation, op, result));
        });
    }

    pub fn save_settings(&mut self) {
        let f = &mut self.settings;
        if f.loading() || f.attempt.is_some() {
            return;
        }
        let (method, path, body) = match f.page {
            Page::Appearance => {
                let preferences = Preferences {
                    name: f.name.text.trim().into(),
                    light: f.light,
                };
                match preferences.save() {
                    Ok(()) => {
                        self.preferences = preferences;
                        f.notice = "Preferences saved.".into();
                        f.error.clear();
                    }
                    Err(e) => {
                        f.error = e.to_string();
                        f.notice.clear();
                    }
                }
                return;
            }
            Page::Projects if !f.name.text.trim().is_empty() => {
                let path = f.identifier.text.trim();
                if !session::valid_directory(path) {
                    f.error = "Use an absolute path or a path starting with ~/.".into();
                    return;
                }
                let body = json!({"name":f.name.text.trim(),"path":path});
                let base = self.api.as_ref().map_or("/projects", Daemon::projects_path);
                if f.id().is_empty() {
                    (Method::POST, base.into(), body)
                } else if segment(f.id()) {
                    (Method::PUT, format!("{base}/{}", f.id()), body)
                } else {
                    return;
                }
            }
            Page::Providers if !f.key.text.trim().is_empty() && segment(f.id()) => {
                let body =
                    json!({"providers":{(f.id()):{"type":"api_key","key":f.key.text.trim()}}});
                f.key = TextEdit::new("").secure();
                (Method::PUT, "/provider/auth".into(), body)
            }
            Page::Clients
                if !f.name.text.trim().is_empty() && !f.identifier.text.trim().is_empty() =>
            {
                (
                    Method::POST,
                    "/clients".into(),
                    json!({"id":f.identifier.text.trim(),"name":f.name.text.trim()}),
                )
            }
            Page::Agents if !f.name.text.trim().is_empty() => {
                let body = match f.agent_body() {
                    Ok(body) => body,
                    Err(e) => {
                        f.error = e.to_string();
                        return;
                    }
                };
                if f.id().is_empty() {
                    (Method::POST, "/agents".into(), body)
                } else if body == json!({}) {
                    self.settings_page(Page::Agents);
                    return;
                } else if segment(f.id()) {
                    (Method::PUT, format!("/agents/{}", f.id()), body)
                } else {
                    f.error = "Invalid agent ID".into();
                    return;
                }
            }
            _ => {
                f.error = "Fill in the required fields.".into();
                return;
            }
        };
        self.settings_request(Operation::Save, method, path, Some(body));
    }

    pub fn remove_setting(&mut self) {
        let f = &mut self.settings;
        if !f.confirm || f.locked() || !segment(f.id()) {
            return;
        }
        let path = match f.page {
            Page::Providers => format!("/provider/auth/{}", f.id()),
            Page::Agents => format!("/agents/{}", f.id()),
            Page::Projects => format!(
                "{}/{}",
                self.api.as_ref().map_or("/projects", Daemon::projects_path),
                f.id()
            ),
            _ => return,
        };
        self.settings_request(Operation::Save, Method::DELETE, path, None);
    }

    pub fn server_connection(&mut self, name: &str, connected: bool) {
        if !segment(name) {
            self.settings.error = "Invalid server name".into();
            return;
        }
        let action = if connected { "disconnect" } else { "connect" };
        self.settings_request(
            Operation::Save,
            Method::POST,
            format!("/mcp/{name}/{action}"),
            None,
        );
    }

    pub fn sign_in(&mut self, method: &str) {
        let id = self.settings.id();
        if !segment(id) || self.settings.locked() {
            return;
        }
        self.settings_request(
            Operation::Start,
            Method::POST,
            format!("/provider/{id}/oauth/authorize"),
            Some(json!({"method":method})),
        );
    }

    pub fn check_sign_in(&mut self, cancel: bool) {
        let Some(attempt) = &self.settings.attempt else {
            return;
        };
        let id = string(attempt, "id");
        if !segment(id) {
            self.settings.attempt = None;
            self.settings.error = "Invalid sign-in attempt".into();
            return;
        }
        let path = format!("/provider/{}/oauth/{id}", self.settings.id());
        let (op, method) = if cancel {
            (Operation::Cancel, Method::DELETE)
        } else {
            (Operation::Poll, Method::GET)
        };
        self.settings_request(op, method, path, None);
    }

    pub(super) fn update_projects(&mut self, projects: Vec<Item>) {
        for (id, project) in self.back.iter_mut().chain(&mut self.forward) {
            if id.is_empty()
                && self.catalog.projects.iter().any(|p| p.id == *project)
                && !projects.iter().any(|p| p.id == *project)
            {
                project.clear();
            }
        }
        let removed = self.catalog.projects.iter().any(|p| p.id == self.project)
            && !projects.iter().any(|p| p.id == self.project);
        self.catalog.projects = projects;
        if self
            .filter
            .as_ref()
            .is_some_and(|id| !id.is_empty() && !self.catalog.projects.iter().any(|p| p.id == *id))
        {
            self.filter = None;
        }
        if self.id.is_empty() && removed {
            self.change_project(String::new());
        } else if self.id.is_empty() {
            self.reload_scope();
        } else {
            self.refresh();
        }
    }

    pub(super) fn settings_result(
        &mut self,
        g: u64,
        op: Operation,
        result: Result<Value>,
        tx: &mut Tx,
    ) {
        let f = &mut self.settings;
        if g != f.generation {
            return;
        }
        f.pending = None;
        let page = f.page;
        let value = match result {
            Ok(v) => v,
            Err(e) => {
                f.error = if page == Page::Providers && op == Operation::Save {
                    "Could not update provider credentials. Check the provider and try again."
                        .into()
                } else {
                    e.to_string()
                };
                return;
            }
        };
        match op {
            Operation::List => {
                let data = match page {
                    Page::Tools => &value["tools"],
                    Page::Servers => &value["servers"],
                    Page::Plugins => &value["plugins"],
                    _ => &value,
                };
                f.rows = crate::client::items(data).to_vec();
                #[cfg(target_arch = "wasm32")]
                if let Some(id) = self.requested_item.take()
                    && let Some(item) = f.rows.iter().find(|row| row["id"] == id).cloned()
                {
                    f.select(item);
                }
            }
            Operation::Start | Operation::Poll if value["status"] == "pending" => {
                if op == Operation::Start && value["method"] == "browser" {
                    let url = string(&value, "url");
                    if url.starts_with("https://") {
                        let _ = tx.open_url(url);
                    }
                }
                f.attempt = Some(value);
                self.check_sign_in(false);
            }
            Operation::Start | Operation::Poll | Operation::Cancel
                if value["status"] != "completed" && value["status"] != "cancelled" =>
            {
                f.attempt = None;
                f.error = value["error"]
                    .as_str()
                    .unwrap_or("Sign-in did not complete.")
                    .into();
            }
            _ => {
                f.attempt = None;
                self.settings_page(page);
                self.settings.notice = match (op, string(&value, "status")) {
                    (Operation::Cancel, "completed") => "Sign-in completed before cancellation.",
                    (Operation::Cancel | Operation::Poll | Operation::Start, "cancelled") => {
                        "Sign-in cancelled."
                    }
                    _ => "Changes saved.",
                }
                .into();
                if page == Page::Projects {
                    self.recent();
                } else if page != Page::Clients {
                    self.reload_scope();
                }
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn editing_agent_retains_schema_and_unlisted_tools() -> Result<()> {
        let mut form = Settings::default();
        form.select(json!({"id":"a","name":"Research","model_ref":"p/m#fast","tools":["external","read"],"output_schema":{"type":"object"},"options":{"test":true}}));
        form.toggle_tool("read");
        form.toggle_tool("write");
        let body = form.agent_body()?;
        assert_eq!(body, json!({"tools":["external","write"]}));
        form.schema = TextEdit::new("[]");
        assert!(form.agent_body().is_err());
        form.schema.clear();
        assert_eq!(form.agent_body()?["output_schema"], json!({}));
        Ok(())
    }

    #[test]
    fn closing_settings_discards_secrets_and_ignores_late_results() {
        let mut state = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        state.input = TextEdit::new("unsent");
        state.settings_page(Page::Providers);
        state.settings.select(json!({"id":"test"}));
        assert!(state.settings.key.is_secure());
        state.settings.key = TextEdit::new("sample").secure();
        let old = state.settings.generation;
        state.show(None, &mut tx);
        state.settings_result(old, Operation::List, Ok(json!([{"id":"late"}])), &mut tx);
        assert!(state.settings.key.text.is_empty());
        assert!(state.settings.rows.is_empty());
        assert_eq!(state.input.text, "unsent");
    }

    #[test]
    fn project_refresh_outlives_settings() -> Result<()> {
        let mut s = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        s.settings_page(Page::Projects);
        let g = s.settings.generation;
        s.filter = Some("removed".into());
        s.settings_page(Page::Home);
        s.apply(Update::Projects(0, g, Ok(json!([{"id":"other"}]))), &mut tx)?;
        assert!(s.filter.is_none());
        assert_eq!(s.catalog.projects[0].id, "other");
        assert!(s.settings.rows.is_empty());
        Ok(())
    }

    #[test]
    fn completed_authorization_wins_cancellation_race() {
        let mut s = State::with_drafts(Drafts::new());
        s.settings_page(Page::Providers);
        s.settings.attempt = Some(json!({"id":"attempt"}));
        s.settings_result(
            s.settings.generation,
            Operation::Cancel,
            Ok(json!({"status":"completed"})),
            &mut Tx::default(),
        );
        assert!(s.settings.notice.contains("completed"));
        assert!(!s.settings.locked());
        assert_eq!(s.scope_generation, 1);
    }

    #[test]
    fn sign_in_protects_against_navigation_and_stale_completion() {
        let mut state = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        state.settings_page(Page::Providers);
        state.settings.attempt = Some(json!({"id":"attempt"}));
        state.open("other".into(), &mut tx);
        assert!(state.id.is_empty());
        let generation = state.settings.generation;
        state.settings_result(
            generation,
            Operation::Cancel,
            Ok(json!({"status":"cancelled"})),
            &mut tx,
        );
        assert_eq!(state.settings.notice, "Sign-in cancelled.");
        assert!(!state.settings.locked());
        state.settings_page(Page::Home);
        state.settings_result(
            generation,
            Operation::Poll,
            Ok(json!({"status":"completed"})),
            &mut tx,
        );
        assert!(state.settings.page == Page::Home);
        assert!(state.settings.notice.is_empty());
    }
}
