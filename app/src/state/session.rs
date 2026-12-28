use super::*;
use crate::client::items;
use reqwest::Method;

pub(super) fn valid_directory(path: &str) -> bool {
    path.is_empty()
        || path == "~"
        || path.starts_with("~/")
        || path.starts_with("~\\")
        || std::path::Path::new(path).is_absolute()
}

#[derive(Default, Clone, Copy, PartialEq, Eq)]
pub enum Panel {
    #[default]
    Overview,
    Calls,
    Input,
    Changes,
    Messages,
    Edit,
    Tools,
}

#[derive(Default)]
pub struct Inspector {
    pub visible: bool,
    pub panel: Panel,
    pub generation: u64,
    pub loading: bool,
    pub(super) dirty: bool,
    pub error: String,
    pub data: Value,
    pub title: TextEdit,
    pub directory: TextEdit,
    original: Value,
    pub confirm: bool,
}

impl Inspector {
    pub fn close(&mut self) {
        *self = Self {
            generation: self.generation + 1,
            ..Self::default()
        };
    }
    pub(super) fn receive(&mut self, result: Result<Value>) {
        self.loading = false;
        self.error.clear();
        match result {
            Ok(value) => self.data = value,
            Err(e) => self.error = e.to_string(),
        }
    }
}

impl State {
    pub fn inspect(&mut self, panel: Panel, call: &str) {
        if self.busy || self.settings.locked() {
            return;
        }
        let Some(current) = &self.current else {
            return;
        };
        self.menu = None;
        self.drawer = false;
        self.settings.close();
        let f = &mut self.inspector;
        f.close();
        f.visible = true;
        f.panel = panel;
        match panel {
            Panel::Edit => {
                f.title = TextEdit::new(string(&current.detail, "title"));
                f.directory = TextEdit::new(string(&current.detail, "work_dir"));
                f.original = json!({"title":current.detail["title"],"work_dir":current.detail["work_dir"],"version":current.detail["version"]});
            }
            Panel::Input if settings::segment(call) => {
                self.load_inspection(&format!("model-calls/{call}/input"))
            }
            _ => self.refresh_inspector(),
        }
    }

    pub(super) fn refresh_inspector(&mut self) {
        if !self.inspector.visible {
            return;
        }
        let path = match self.inspector.panel {
            Panel::Calls => "model-calls",
            Panel::Tools => "tool-uses",
            _ => return,
        };
        self.load_inspection(path);
    }

    fn load_inspection(&mut self, path: &str) {
        let f = &mut self.inspector;
        if f.loading {
            f.dirty = true;
            return;
        }
        f.dirty = false;
        let Some(api) = self.api.clone() else {
            return;
        };
        let url = format!("/sessions/{}/{path}", self.id);
        let generation = f.generation;
        let sender = self.sender.clone();
        f.loading = true;
        runtime::spawn(async move {
            sender.send(Update::Inspection(generation, api.get(&url).await));
        });
    }

    pub fn edit_session(&mut self, delete: bool) {
        let Some(api) = self.api.clone() else {
            return;
        };
        let f = &mut self.inspector;
        if self.busy || f.panel != Panel::Edit || (delete && !f.confirm) {
            return;
        }
        let title = f.title.text.trim().to_owned();
        let directory = f.directory.text.trim().to_owned();
        let rename = title != string(&f.original, "title");
        let relocate = directory != string(&f.original, "work_dir");
        if !delete && relocate && !valid_directory(&directory) {
            f.error = "Use an absolute path or a path starting with ~/.".into();
            return;
        }
        let mut version = f.original["version"].as_i64().unwrap_or_default();
        let id = self.id.clone();
        let sender = self.sender.clone();
        self.busy = true;
        f.error.clear();
        runtime::spawn(async move {
            let result = async {
                anyhow::ensure!(
                    version > 0,
                    "Session version unavailable. Refresh the session."
                );
                if delete {
                    return api.delete_session(&id, version).await;
                }
                if rename {
                    let result = api
                        .post(
                            &format!("/sessions/{id}/rename"),
                            json!({"title":title,"expected_version":version}),
                        )
                        .await?;
                    version = result["version"]
                        .as_i64()
                        .context("Missing updated session version")?;
                }
                if relocate {
                    api.post(
                        &format!("/sessions/{id}/move"),
                        json!({"working_directory":directory,"expected_version":version}),
                    )
                    .await?;
                }
                Ok(Value::Null)
            }
            .await;
            sender.send(Update::Edited(delete, result));
        });
    }

    pub(super) fn edited(&mut self, deleted: bool, result: Result<Value>, tx: &mut Tx) {
        self.busy = false;
        self.recent();
        if let Err(e) = result {
            self.inspector.error = format!("{e}. Reopen Edit to load the latest version.");
            self.inspector.confirm = false;
            self.refresh();
            return;
        }
        self.inspector.close();
        if deleted {
            self.catalog.sessions.retain(|s| s.id != self.id);
            self.input.clear();
            self.save();
            self.back.retain(|(id, _)| id != &self.id);
            self.forward.clear();
            let (previous, project) = self.back.pop().unwrap_or_default();
            self.project = project;
            self.load_session(previous, tx);
        } else {
            self.refresh();
        }
    }
}

pub(super) async fn commands(api: &Daemon, id: &str, directory: &str) -> Vec<Value> {
    load_commands(api, id, directory).await.unwrap_or_default()
}

pub(super) async fn load_commands(api: &Daemon, id: &str, directory: &str) -> Result<Vec<Value>> {
    let actions = api
        .json(Method::GET, "/actions", None, directory)
        .await
        .context("Could not load slash commands")?;
    let mut rows = items(&actions["actions"]).to_vec();
    if !id.is_empty() {
        let macros = api
            .get(&format!("/sessions/{id}/macros"))
            .await
            .context("Could not load session macros")?;
        rows.extend_from_slice(items(&macros));
    }
    Ok(rows)
}

pub fn command_name(row: &Value) -> &str {
    row["command"].as_str().unwrap_or(string(row, "id"))
}

pub(super) fn is_command(body: &Value) -> bool {
    string(body, "message")
        .trim_start()
        .strip_prefix('/')
        .and_then(|s| s.split_whitespace().next())
        .is_some_and(|name| !name.starts_with('/'))
}

pub(super) fn invocation(mut body: Value, commands: &[Value]) -> Result<(String, Value)> {
    let text = string(&body, "message")
        .trim()
        .strip_prefix('/')
        .unwrap_or_default();
    let (name, args) = text.split_once(char::is_whitespace).unwrap_or((text, ""));
    let Some(cmd) = commands.iter().find(|v| command_name(v) == name) else {
        return Ok(("message".into(), body));
    };
    let id = string(cmd, "id");
    let args = args.trim().to_owned();
    body.as_object_mut()
        .context("Invalid message")?
        .remove("message");
    if cmd["command"].is_string() {
        let route = if id.contains('/') && !id.split('/').any(|part| !settings::segment(part)) {
            command_name(cmd)
        } else {
            id
        };
        anyhow::ensure!(settings::segment(route), "Invalid command ID");
        body["input"] = if args.is_empty() {
            json!({})
        } else {
            json!({"arguments":args})
        };
        Ok((format!("actions/{route}"), body))
    } else {
        body["macro_id"] = json!(id);
        body["arguments"] = json!(args);
        Ok(("macros".into(), body))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::client::Run;

    #[test]
    fn directories_accept_home_paths() {
        for path in ["~", "~/repo", r"~\repo", "/repo", ""] {
            assert!(valid_directory(path));
        }
        assert!(!valid_directory("~other/repo"));
    }

    #[test]
    fn commands_keep_admission_identity_and_actions_take_precedence() -> Result<()> {
        let commands = [
            json!({"id":"extension.review","command":"review"}),
            json!({"id":"review"}),
            json!({"id":"check"}),
            json!({"id":"review/security"}),
            json!({"id":"test/parity.capture","command":"capture"}),
        ];
        let body =
            json!({"request_id":"request","agent_id":"build","message":"/review   two\nlines"});
        let (route, value) = invocation(body, &commands)?;
        assert_eq!(route, "actions/extension.review");
        assert_eq!(
            value,
            json!({"request_id":"request","agent_id":"build","input":{"arguments":"two\nlines"}})
        );
        let (route, value) = invocation(json!({"message":"/check all"}), &commands)?;
        assert_eq!(route, "macros");
        assert_eq!(value, json!({"macro_id":"check","arguments":"all"}));
        let prompt = json!({"message":"/unknown task"});
        assert_eq!(
            invocation(prompt.clone(), &commands)?,
            ("message".into(), prompt)
        );
        let nested = json!({"message":"/review/security src","request_id":"keep"});
        assert!(is_command(&nested));
        let (route, body) = invocation(nested, &commands)?;
        assert_eq!(route, "macros");
        assert_eq!(
            body,
            json!({"macro_id":"review/security","arguments":"src","request_id":"keep"})
        );
        let path = json!({"message":"/tmp/file"});
        assert_eq!(
            invocation(path.clone(), &commands)?,
            ("message".into(), path)
        );
        assert_eq!(
            invocation(json!({"message":"/capture"}), &commands)?.0,
            "actions/capture"
        );
        assert!(
            invocation(
                json!({"message":"/go"}),
                &[json!({"command":"go","id":"../abort"})]
            )
            .is_err()
        );
        Ok(())
    }

    #[test]
    fn queued_admission_keeps_active_stream_and_abort_target() -> Result<()> {
        let mut s = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        s.open("first".into(), &mut tx);
        s.current = Some(Snapshot {
            run: Some("first".into()),
            runs: vec![Run {
                id: "first".into(),
                status: "running".into(),
                ..Run::default()
            }],
            ..Snapshot::default()
        });
        s.live = true;
        s.tracked_run = "first".into();
        s.event(
            json!({"type":"session.reasoning.delta","data":{"run_id":"first","delta":"checking"}}),
        );
        s.apply(
            Update::Sent(Ok(json!({"run_id":"next","status":"queued"}))),
            &mut tx,
        )?;
        s.event(json!({"type":"session.run.aborted","data":{"run_id":"next"}}));
        assert_eq!(s.reasoning, "checking");
        assert_eq!(s.current.as_ref().unwrap().run.as_deref(), Some("first"));
        s.refreshing = true;
        s.event(json!({"type":"session.run.started","data":{"run_id":"third"}}));
        assert!(s.reasoning.is_empty());
        s.event(json!({"type":"session.text.delta","data":{"run_id":"third","delta":"hello"}}));
        s.apply(
            Update::Snapshot(
                s.generation,
                Ok(Snapshot {
                    run: Some("first".into()),
                    ..Snapshot::default()
                }),
            ),
            &mut tx,
        )?;
        assert_eq!(s.tracked_run, "third");
        assert_eq!(s.streaming, "hello");
        Ok(())
    }

    #[test]
    fn inspector_coalesces_refreshes_until_response() -> Result<()> {
        let mut s = State::with_drafts(Drafts::new());
        s.current = Some(Snapshot::default());
        for panel in [Panel::Calls, Panel::Tools] {
            s.inspect(panel, "");
            s.inspector.loading = true;
            s.refresh_inspector();
            s.refresh_inspector();
            assert!(s.inspector.dirty);
            s.apply(
                Update::Inspection(s.inspector.generation, Ok(json!([]))),
                &mut Tx::default(),
            )?;
            assert!(!s.inspector.dirty);
        }
        Ok(())
    }

    #[test]
    fn inspector_discards_late_input_after_navigation() -> Result<()> {
        let mut s = State::with_drafts(Drafts::new());
        let mut tx = Tx::default();
        s.open("first".into(), &mut tx);
        s.current = Some(Snapshot::default());
        s.inspect(Panel::Input, "call");
        let generation = s.inspector.generation;
        s.open("second".into(), &mut tx);
        s.apply(
            Update::Inspection(generation, Ok(json!({"input":"first"}))),
            &mut tx,
        )?;
        assert!(s.inspector.data.is_null());
        assert!(!s.inspector.visible);
        Ok(())
    }
}
