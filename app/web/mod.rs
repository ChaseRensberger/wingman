use anyhow::{Context, Result};
use futures_util::future::{AbortHandle, Abortable};
use std::time::Duration;
pub mod drafts;
mod history;
pub type Task = AbortHandle;

pub fn spawn(future: impl Future<Output = ()> + 'static) -> Task {
    let (handle, registration) = AbortHandle::new_pair();
    wasm_bindgen_futures::spawn_local(async move {
        let _ = Abortable::new(future, registration).await;
    });
    handle
}

pub async fn sleep(duration: Duration) {
    gloo_timers::future::TimeoutFuture::new(duration.as_millis() as u32).await;
}

fn storage() -> Result<web_sys::Storage> {
    web_sys::window()
        .and_then(|w| w.local_storage().ok().flatten())
        .context("Browser storage unavailable")
}

pub fn read(key: &str) -> Result<Option<String>> {
    storage()?
        .get_item(key)
        .ok()
        .context("Cannot read browser storage")
}

pub fn write(key: &str, value: &str) -> Result<()> {
    storage()?
        .set_item(key, value)
        .ok()
        .context("Cannot save in browser storage")
}
