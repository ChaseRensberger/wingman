#[cfg(not(target_arch = "wasm32"))]
use anyhow::Result;
use serde::{Deserialize, Serialize};
use std::collections::HashMap;
#[cfg(not(target_arch = "wasm32"))]
use tokio::sync::oneshot;

#[derive(Clone, Default, Deserialize, Serialize, PartialEq, Eq)]
#[serde(default)]
pub struct Draft {
    pub text: String,
    pub agent: String,
    pub model: String,
    pub request_id: Option<String>,
}

impl Draft {
    pub fn update(&mut self, text: &str, agent: &str, model: &str) {
        if self.text != text || self.agent != agent || self.model != model {
            self.request_id = None;
            text.clone_into(&mut self.text);
            agent.clone_into(&mut self.agent);
            model.clone_into(&mut self.model);
        }
    }

    pub fn request(&mut self) -> String {
        self.request_id
            .get_or_insert_with(|| uuid::Uuid::new_v4().to_string())
            .clone()
    }
}

pub type Drafts = HashMap<String, Draft>;

pub fn key(id: &str, project: &str) -> String {
    if id.is_empty() && !project.is_empty() {
        format!("new:{project}")
    } else {
        id.to_owned()
    }
}

#[cfg(target_arch = "wasm32")]
pub(crate) use crate::web::drafts::*;
#[cfg(not(target_arch = "wasm32"))]
pub(crate) use native::*;

#[cfg(not(target_arch = "wasm32"))]
mod native {
    use super::*;
    use crate::client::directory;
    use anyhow::Context;
    use std::{
        fs,
        path::{Path, PathBuf},
        sync::mpsc,
        thread,
        time::Duration,
    };

    pub fn path() -> Result<PathBuf> {
        Ok(directory("XDG_STATE_HOME", ".local/state")?.join("desktop-drafts.json"))
    }

    pub fn load(path: &Path) -> Result<Drafts> {
        let bytes = match fs::read(path) {
            Ok(bytes) => bytes,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(Drafts::new()),
            Err(e) => return Err(e.into()),
        };
        let records: HashMap<String, serde_json::Value> = serde_json::from_slice(&bytes)?;
        records
            .into_iter()
            .map(|(key, value)| {
                let draft = match value {
                    serde_json::Value::String(text) => Draft {
                        text,
                        ..Draft::default()
                    },
                    value => serde_json::from_value(value)?,
                };
                Ok((key, draft))
            })
            .collect()
    }

    pub(crate) fn write(path: &Path, data: &impl Serialize) -> Result<()> {
        fs::create_dir_all(path.parent().context("Missing drafts directory")?)?;
        let temp = path.with_extension(format!("{}.tmp", uuid::Uuid::new_v4()));
        let mut options = fs::OpenOptions::new();
        #[cfg(unix)]
        std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
        let mut file = options.create_new(true).write(true).open(&temp)?;
        serde_json::to_writer(&mut file, data)?;
        drop(file);
        fs::rename(temp, path)?;
        Ok(())
    }

    enum Command {
        Edit(String, Option<Draft>),
        Flush(Option<oneshot::Sender<Result<()>>>),
        Stop,
    }

    pub struct Writer {
        queue: mpsc::Sender<Command>,
        worker: Option<thread::JoinHandle<()>>,
    }

    impl Writer {
        pub fn start(
            path: PathBuf,
            mut drafts: Drafts,
            report: impl Fn(bool) + Send + 'static,
        ) -> Self {
            let (queue, rx) = mpsc::channel();
            let worker = thread::spawn(move || {
                let mut dirty = false;
                let mut failed = false;
                loop {
                    let command = if dirty {
                        rx.recv_timeout(Duration::from_millis(250))
                            .unwrap_or(Command::Flush(None))
                    } else {
                        rx.recv().unwrap_or(Command::Stop)
                    };
                    let ack = match command {
                        Command::Edit(key, draft) => {
                            if let Some(draft) = draft {
                                drafts.insert(key, draft);
                            } else {
                                drafts.remove(&key);
                            }
                            dirty = true;
                            continue;
                        }
                        Command::Flush(ack) => ack,
                        Command::Stop => {
                            if dirty || failed {
                                let _ = write(&path, &drafts);
                            }
                            break;
                        }
                    };
                    let result = if dirty || failed {
                        write(&path, &drafts)
                    } else {
                        Ok(())
                    };
                    dirty = false;
                    if failed != result.is_err() {
                        failed = result.is_err();
                        report(failed);
                    }
                    if let Some(ack) = ack {
                        let _ = ack.send(result);
                    }
                }
            });
            Self {
                queue,
                worker: Some(worker),
            }
        }

        pub fn edit(&self, key: String, draft: Option<Draft>) {
            let _ = self.queue.send(Command::Edit(key, draft));
        }

        pub fn remove_if_unchanged(&self, key: String, _: &Draft) {
            self.edit(key, None);
        }

        pub fn flush(&self) {
            let _ = self.queue.send(Command::Flush(None));
        }

        pub fn checkpoint(&self) -> oneshot::Receiver<Result<()>> {
            let (tx, rx) = oneshot::channel();
            let _ = self.queue.send(Command::Flush(Some(tx)));
            rx
        }
    }

    impl Drop for Writer {
        fn drop(&mut self) {
            let _ = self.queue.send(Command::Stop);
            if let Some(worker) = self.worker.take() {
                let _ = worker.join();
            }
        }
    }
}

#[cfg(all(test, not(target_arch = "wasm32")))]
mod tests {
    use super::*;
    use std::fs;

    #[tokio::test]
    async fn retry_survives_restart_and_changes_identity_only_for_different_input() -> Result<()> {
        let path = std::env::temp_dir().join(format!("wingman-{}.json", uuid::Uuid::new_v4()));
        let writer = Writer::start(path.clone(), Drafts::new(), |_| {});
        let mut draft = Draft::default();
        draft.update("refactor", "build", "local/model");
        let request = draft.request();
        writer.edit("session".into(), Some(draft));
        writer.checkpoint().await??;
        let mut restored = load(&path)?.remove("session").unwrap();
        restored.update("refactor", "build", "local/model");
        assert_eq!(restored.request(), request);
        for (text, agent, model) in [
            ("test", "build", "local/model"),
            ("refactor", "plan", "local/model"),
            ("refactor", "build", "other/model"),
        ] {
            let mut changed = restored.clone();
            changed.update(text, agent, model);
            assert_ne!(changed.request(), request);
        }
        restored.update("last edit", "build", "local/model");
        writer.edit("session".into(), Some(restored));
        drop(writer);
        assert_eq!(load(&path)?["session"].text, "last edit");
        fs::remove_file(path)?;
        Ok(())
    }
}
