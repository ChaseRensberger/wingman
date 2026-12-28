use super::storage;
use crate::drafts::{Draft, Drafts};
use anyhow::{Context, Result};
use std::cell::Cell;
use tokio::sync::oneshot;

const PREFIX: &str = "wingman-draft:";

fn storage_key(key: &str) -> String {
    format!("{PREFIX}{}", if key.is_empty() { "new:" } else { key })
}

fn decode(id: &str, data: &str) -> Option<Draft> {
    let mut draft = serde_json::from_str::<Draft>(data).ok()?;
    if let Ok(value) = serde_json::from_str::<serde_json::Value>(data)
        && let Some(pending) = value.get("pending")
        && pending["sessionId"] == id
        && pending["message"] == draft.text
    {
        draft.request_id = pending["requestId"].as_str().map(str::to_owned);
        draft.agent = crate::client::string(pending, "agentId").to_owned();
        draft.model = crate::client::string(pending, "modelRef").to_owned();
    }
    Some(draft)
}

pub fn path() -> Result<web_sys::Storage> {
    storage()
}

pub fn load(store: &web_sys::Storage) -> Result<Drafts> {
    let mut drafts = Drafts::new();
    for i in 0..store.length().ok().context("Cannot read drafts")? {
        if let Some(key) = store.key(i).ok().flatten()
            && let Some(id) = key.strip_prefix(PREFIX)
            && let Some(data) = store.get_item(&key).ok().flatten()
        {
            let id = if id == "new:" { "" } else { id };
            if let Some(draft) = decode(id, &data) {
                drafts.insert(id.to_owned(), draft);
            }
        }
    }
    Ok(drafts)
}

pub struct Writer {
    store: web_sys::Storage,
    failed: Cell<bool>,
    report: Box<dyn Fn(bool)>,
}

impl Writer {
    pub fn start(store: web_sys::Storage, _: Drafts, report: impl Fn(bool) + 'static) -> Self {
        Self {
            store,
            failed: Cell::new(false),
            report: Box::new(report),
        }
    }
    pub fn edit(&self, key: String, draft: Option<Draft>) {
        let key = storage_key(&key);
        let failed = match draft {
            Some(value) => serde_json::to_string(&value)
                .ok()
                .and_then(|s| self.store.set_item(&key, &s).ok())
                .is_none(),
            None => self.store.remove_item(&key).is_err(),
        };
        if self.failed.replace(failed) != failed {
            (self.report)(failed);
        }
    }
    pub fn remove_if_unchanged(&self, key: String, previous: &Draft) {
        if let Ok(Some(data)) = self.store.get_item(&storage_key(&key))
            && decode(&key, &data).as_ref() == Some(previous)
        {
            self.edit(key, None);
        }
    }
    pub fn flush(&self) {}
    pub fn checkpoint(&self) -> oneshot::Receiver<Result<()>> {
        let (tx, rx) = oneshot::channel();
        let _ = tx.send(
            (!self.failed.get())
                .then_some(())
                .context("Unable to save the pending message in browser storage"),
        );
        rx
    }
}
