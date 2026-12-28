use anyhow::{Context, Result, bail, ensure};
use eventsource_stream::Eventsource;
use futures_util::StreamExt;
use reqwest::{Client, Method, Url};
use serde::Deserialize;
use serde_json::{Value, json};
use std::time::Duration;
#[cfg(not(target_arch = "wasm32"))]
use std::{env, fs, path::PathBuf};

#[cfg(not(target_arch = "wasm32"))]
pub fn directory(var: &str, fallback: &str) -> Result<PathBuf> {
    let root = match env::var_os(var).filter(|v| !v.is_empty()) {
        Some(path) => PathBuf::from(path),
        None => PathBuf::from(
            env::var_os("HOME")
                .or_else(|| env::var_os("USERPROFILE"))
                .context("Home directory unavailable")?,
        )
        .join(fallback),
    };
    Ok(root.join("wingman"))
}

#[derive(Clone)]
pub struct Daemon {
    pub version: String,
    http: Client,
    url: Url,
    #[cfg(not(target_arch = "wasm32"))]
    user: String,
    #[cfg(not(target_arch = "wasm32"))]
    password: String,
    legacy: bool,
}

#[derive(Deserialize, Default, Clone)]
#[serde(default)]
pub struct Item {
    pub id: String,
    #[serde(alias = "workspace_id")]
    pub project_id: String,
    pub work_dir: String,
    pub path: String,
    pub name: String,
    pub title: String,
    pub run_status: String,
    pub pending_input: bool,
    pub model_ref: String,
    pub updated_at: String,
    pub tools: Vec<String>,
}

#[derive(Default)]
pub struct Catalog {
    pub sessions: Vec<Item>,
    pub projects: Vec<Item>,
    pub scope: Scope,
}

#[derive(Default)]
pub struct Scope {
    pub agents: Vec<Item>,
    pub models: Vec<String>,
    pub tools: Vec<String>,
    pub directory_tools: Vec<String>,
}

#[derive(Default)]
pub struct Snapshot {
    pub detail: Value,
    pub permission: Option<Value>,
    pub question: Option<Value>,
    pub run: Option<String>,
    pub runs: Vec<Run>,
}

#[derive(Deserialize, Default)]
#[serde(default)]
pub struct Run {
    pub id: String,
    pub message: String,
    pub action: String,
    pub agent: Value,
    pub status: String,
    pub request_id: String,
    pub sequence: u64,
    pub error_message: String,
}

impl Snapshot {
    pub fn failure(&self, tracked: &str) -> Option<String> {
        let run = if tracked.is_empty() {
            self.runs.iter().max_by_key(|run| run.sequence)
        } else {
            self.runs.iter().find(|run| run.id == tracked)
        }?;
        (run.status == "failed").then(|| {
            if run.error_message.is_empty() {
                "Run failed".into()
            } else {
                run.error_message.clone()
            }
        })
    }
}

fn active_run(runs: &[Run]) -> Option<String> {
    runs.iter()
        .filter_map(|run| {
            let priority = match run.status.as_str() {
                "running" | "awaiting_input" | "awaiting_completion" => 0,
                "queued" => 1,
                _ => return None,
            };
            Some(((priority, run.sequence), &run.id))
        })
        .min_by_key(|(key, _)| *key)
        .map(|(_, id)| id.clone())
}

#[cfg(not(target_arch = "wasm32"))]
fn credential(raw: &str, key: &str) -> Result<String> {
    let value = raw
        .lines()
        .filter_map(|l| l.split_once('='))
        .find(|(k, _)| *k == key)
        .map(|(_, v)| v)
        .filter(|v| v.len() > 2)
        .context("Missing Wingman service credentials")?;
    if let Some(inner) = value.strip_prefix('\'').and_then(|v| v.strip_suffix('\'')) {
        return Ok(inner.replace("'\\''", "'"));
    }
    let inner = value
        .strip_prefix('"')
        .and_then(|v| v.strip_suffix('"'))
        .context("Invalid service credential format")?;
    let mut chars = inner.chars();
    let mut decoded = String::new();
    while let Some(ch) = chars.next() {
        decoded.push(if ch == '\\' {
            chars.next().context("Invalid credential escape")?
        } else {
            ch
        });
    }
    Ok(decoded)
}

#[cfg(not(target_arch = "wasm32"))]
fn local_url(value: &str) -> Result<Url> {
    let url = Url::parse(value)?;
    ensure!(
        matches!(url.scheme(), "http" | "https")
            && matches!(url.host_str(), Some("localhost" | "127.0.0.1" | "[::1]"))
            && url.username().is_empty()
            && url.password().is_none(),
        "Expected a local Wingman daemon"
    );
    Ok(url)
}

pub fn string<'a>(v: &'a Value, key: &str) -> &'a str {
    v[key].as_str().unwrap_or_default()
}

pub fn items(v: &Value) -> &[Value] {
    v.as_array().map(Vec::as_slice).unwrap_or_default()
}

impl Daemon {
    #[cfg(target_arch = "wasm32")]
    pub async fn discover() -> Result<Self> {
        let origin = web_sys::window()
            .and_then(|w| w.location().origin().ok())
            .context("Missing browser origin")?;
        let mut api = Self {
            version: String::new(),
            legacy: false,
            url: Url::parse(&origin)?,
            http: Client::new(),
        };
        let ready = api.get("/ready").await?;
        ensure!(ready["ready"] == true, "Wingman is starting");
        api.version = string(&ready, "version").into();
        Ok(api)
    }

    #[cfg(not(target_arch = "wasm32"))]
    pub async fn discover() -> Result<Self> {
        let registration = fs::read_to_string(
            directory("XDG_STATE_HOME", ".local/state")?.join("registration.json"),
        )
        .context("Start the Wingman service to connect")?;
        let reg: Value = serde_json::from_str(&registration)?;
        let raw = fs::read_to_string(directory("XDG_CONFIG_HOME", ".config")?.join("service.env"))
            .context("Cannot read Wingman service credentials")?;
        let api = Self {
            version: string(&reg, "version").into(),
            legacy: false,
            user: credential(&raw, "WINGMAN_USERNAME")?,
            password: credential(&raw, "WINGMAN_PASSWORD")?,
            url: local_url(string(&reg, "url"))?,
            http: Client::builder()
                .no_proxy()
                .redirect(reqwest::redirect::Policy::none())
                .connect_timeout(Duration::from_secs(3))
                .build()?,
        };
        let ready = api.get("/ready").await?;
        ensure!(
            ready["ready"] == true
                && !string(&reg, "instance_id").is_empty()
                && ready["instance_id"] == reg["instance_id"]
                && ready["version"] == reg["version"],
            "Wingman daemon registration changed"
        );
        Ok(api)
    }

    fn request(&self, method: Method, path: &str) -> reqwest::RequestBuilder {
        let mut url = self.url.clone();
        url.set_path(path);
        url.set_query(None);
        let request = self.http.request(method, url);
        #[cfg(not(target_arch = "wasm32"))]
        let request = request.basic_auth(&self.user, Some(&self.password));
        request
    }

    pub(crate) async fn json(
        &self,
        method: Method,
        path: &str,
        body: Option<Value>,
        directory: &str,
    ) -> Result<Value> {
        let mut request = self.request(method, path).timeout(Duration::from_secs(20));
        if !directory.is_empty() {
            request = request.query(&[("working_directory", directory)]);
        }
        if let Some(v) = body {
            request = request.json(&v);
        }
        Self::response(request).await
    }

    async fn response(request: reqwest::RequestBuilder) -> Result<Value> {
        let response = request.send().await?;
        let response_path = response.url().path().to_owned();
        let status = response.status();
        let data: Value = response.json().await.context("Invalid daemon response")?;
        if !status.is_success() {
            let detail = data["error"]["message"]
                .as_str()
                .or(data["detail"].as_str())
                .or(data["error"].as_str())
                .unwrap_or("Request failed");
            bail!("{}: {status}: {detail}", response_path);
        }
        Ok(data)
    }

    pub async fn get(&self, path: &str) -> Result<Value> {
        self.json(Method::GET, path, None, "").await
    }

    pub async fn stored_agents(&self) -> Result<Value> {
        Self::response(
            self.request(Method::GET, "/agents")
                .query(&[("stored", true)])
                .timeout(Duration::from_secs(20)),
        )
        .await
    }

    pub fn projects_path(&self) -> &'static str {
        if self.legacy {
            "/workspaces"
        } else {
            "/projects"
        }
    }

    pub async fn delete_session(&self, id: &str, version: i64) -> Result<Value> {
        Self::response(
            self.request(Method::DELETE, &format!("/sessions/{id}"))
                .query(&[("expected_version", version)])
                .timeout(Duration::from_secs(20)),
        )
        .await
    }

    pub async fn post(&self, path: &str, body: Value) -> Result<Value> {
        self.json(Method::POST, path, (!body.is_null()).then_some(body), "")
            .await
    }

    pub async fn sessions(&self) -> Result<Vec<Item>> {
        let mut sessions: Vec<Item> = serde_json::from_value(self.get("/sessions").await?)?;
        sessions.sort_by(|a, b| b.updated_at.cmp(&a.updated_at));
        Ok(sessions)
    }

    pub async fn catalog(&mut self) -> Result<Catalog> {
        let response = self
            .request(Method::GET, "/projects")
            .timeout(Duration::from_secs(10))
            .send()
            .await?;
        ensure!(
            response.status() != reqwest::StatusCode::NOT_IMPLEMENTED,
            "The app needs persistent sessions. Start Wingman without --ephemeral."
        );
        self.legacy = response.status() == reqwest::StatusCode::NOT_FOUND;
        let projects = if self.legacy {
            self.get("/workspaces").await?
        } else {
            response.error_for_status()?.json().await?
        };
        Ok(Catalog {
            sessions: self.sessions().await?,
            projects: serde_json::from_value(projects)?,
            scope: Scope::default(),
        })
    }

    pub async fn scope(&self, directory: &str) -> Result<Scope> {
        let (agents, tools) = tokio::try_join!(
            self.json(Method::GET, "/agents", None, directory),
            self.json(Method::GET, "/tools", None, directory)
        )?;
        Ok(Scope {
            agents: serde_json::from_value(agents)?,
            tools: items(&tools["tools"])
                .iter()
                .map(|v| string(v, "name").to_owned())
                .collect(),
            directory_tools: items(&tools["tools"])
                .iter()
                .filter(|v| v["directory_scoped"] == true)
                .map(|v| string(v, "name").to_owned())
                .collect(),
            models: vec![],
        })
    }

    pub async fn models(&self, directory: &str) -> Result<Vec<String>> {
        let mut models = vec![];
        for provider in items(&self.json(Method::GET, "/provider", None, directory).await?) {
            if provider["auth"]["configured"] != true
                && provider["route"]["auth_enabled"] != false
                && provider["auth"]["source"] != "disabled"
            {
                continue;
            }
            let id = string(provider, "id");
            if let Ok(Value::Object(map)) = self
                .json(
                    Method::GET,
                    &format!("/provider/{id}/models"),
                    None,
                    directory,
                )
                .await
            {
                for model in map.values() {
                    models.push(format!("{id}/{}", string(model, "id")));
                }
            }
        }
        models.sort();
        Ok(models)
    }

    pub async fn snapshot(&self, id: &str) -> Result<Snapshot> {
        let base = format!("/sessions/{id}");
        let permissions = format!("{base}/permission-requests");
        let questions = format!("{base}/questions");
        let runs = format!("{base}/runs");
        let (detail, p, q, r) = tokio::try_join!(
            self.get(&base),
            self.get(&permissions),
            self.get(&questions),
            self.get(&runs)
        )?;
        let pending = |v: &Value| {
            items(v)
                .iter()
                .find(|item| item["status"] == "pending")
                .cloned()
        };
        let mut runs: Vec<Run> = serde_json::from_value::<Option<_>>(r)?.unwrap_or_default();
        runs.sort_by_key(|run| run.sequence);
        Ok(Snapshot {
            detail,
            permission: pending(&p),
            question: pending(&q),
            run: active_run(&runs),
            runs,
        })
    }

    pub async fn create(&self, project: &str, text: &str) -> Result<String> {
        let mut body = json!({"title":text.lines().next().unwrap_or_default().chars().take(70).collect::<String>()});
        if !project.is_empty() {
            let key = if std::path::Path::new(project).is_absolute() {
                "working_directory"
            } else if self.legacy {
                "workspace_id"
            } else {
                "project_id"
            };
            body[key] = json!(project);
        }
        let result = self.post("/sessions", body).await?;
        Ok(result["id"]
            .as_str()
            .context("Missing session ID")?
            .to_owned())
    }

    pub async fn changes(&self, mut emit: impl FnMut(Value)) -> Result<()> {
        let request = self
            .request(Method::GET, "/events")
            .header("Accept", "text/event-stream")
            .send();
        let response = tokio::select! {
            result = request => result?.error_for_status()?,
            _ = crate::runtime::sleep(Duration::from_secs(20)) => bail!("Client stream timed out"),
        };
        let chunks =
            futures_util::stream::unfold(response.bytes_stream(), |mut stream| async move {
                tokio::select! {
                    chunk = stream.next() => chunk.map(|data| (data, stream)),
                    _ = crate::runtime::sleep(Duration::from_secs(45)) => None,
                }
            });
        let mut events = Box::pin(chunks.eventsource());
        while let Some(frame) = events.next().await {
            emit(serde_json::from_str(&frame?.data)?);
        }
        bail!("Client stream disconnected")
    }

    pub async fn stream(
        &self,
        id: &str,
        cursor: &mut u64,
        mut emit: impl FnMut(Value),
    ) -> Result<()> {
        let response = self
            .request(Method::GET, &format!("/sessions/{id}/events"))
            .query(&[("after", *cursor)])
            .header("Accept", "text/event-stream")
            .send()
            .await?
            .error_for_status()?;
        let mut events = response.bytes_stream().eventsource();
        while let Some(frame) = events.next().await {
            let event: Value = serde_json::from_str(&frame?.data)?;
            if event["type"] == "session.events.resync_required" {
                *cursor = 0;
                bail!("Resynchronizing session");
            }
            if let Some(seq) = event["cursor"]["seq"].as_u64() {
                *cursor = (*cursor).max(seq);
            }
            emit(event);
        }
        bail!("Session stream disconnected")
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn credentials_stay_local() {
        assert!(local_url("https://other.example").is_err());
        assert!(local_url("http://localhost@other.example").is_err());
        assert!(local_url("http://127.0.0.1:2424").is_ok());
        assert_eq!(
            credential("WINGMAN_PASSWORD=\"abc==\"\n", "WINGMAN_PASSWORD").unwrap(),
            "abc=="
        );
        assert_eq!(
            credential("WINGMAN_USERNAME='wingman'\n", "WINGMAN_USERNAME").unwrap(),
            "wingman"
        );
        assert_eq!(
            credential(r#"PASSWORD="it's a \$""#, "PASSWORD").unwrap(),
            "it's a $"
        );
    }

    #[tokio::test]
    async fn resume_uses_last_durable_cursor_and_resets_on_gap() -> Result<()> {
        use std::io::{BufRead, BufReader, Write};
        use std::net::TcpListener;
        let listener = TcpListener::bind("127.0.0.1:0")?;
        let api = Daemon {
            version: "test".into(),
            http: Client::builder()
                .no_proxy()
                .timeout(Duration::from_secs(3))
                .build()?,
            url: local_url(&format!("http://{}", listener.local_addr()?))?,
            user: "test".into(),
            password: "test".into(),
            legacy: false,
        };
        let server = std::thread::spawn(move || {
            for (after, event) in [
                (
                    0,
                    json!({"type":"session.events.synchronized","cursor":{"seq":42}}),
                ),
                (42, json!({"type":"session.events.resync_required"})),
            ] {
                let (mut stream, _) = listener.accept().unwrap();
                let mut lines = BufReader::new(&stream).lines();
                let request = lines.next().unwrap().unwrap();
                assert_eq!(
                    request,
                    format!("GET /sessions/demo/events?after={after} HTTP/1.1")
                );
                for line in lines {
                    if line.unwrap().is_empty() {
                        break;
                    }
                }
                write!(stream,"HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nConnection: close\r\n\r\ndata: {event}\n\n").unwrap();
            }
        });
        let mut cursor = 0;
        let mut events = vec![];
        for expected in [42, 0] {
            let result = api
                .stream("demo", &mut cursor, |event| events.push(event))
                .await;
            assert!(result.is_err());
            assert_eq!(cursor, expected);
        }
        server.join().unwrap();
        assert_eq!(events.len(), 1);
        assert_eq!(events[0]["type"], "session.events.synchronized");
        Ok(())
    }

    #[tokio::test]
    #[ignore = "requires a running local Wingman service"]
    async fn local_catalog() -> Result<()> {
        let mut api = Daemon::discover().await?;
        api.catalog().await?;
        api.scope("").await?;
        api.models("").await?;
        Ok(())
    }

    #[test]
    fn active_run_has_priority_over_queued_runs() {
        let runs = vec![
            Run {
                id: "waiting".into(),
                status: "queued".into(),
                sequence: 2,
                ..Run::default()
            },
            Run {
                id: "active".into(),
                status: "running".into(),
                sequence: 1,
                ..Run::default()
            },
        ];
        assert_eq!(active_run(&runs).as_deref(), Some("active"));
    }
}
