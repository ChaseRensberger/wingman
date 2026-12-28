use super::*;

impl State {
    pub fn visibility(&mut self, visible: bool, _: &mut Tx) {
        if visible {
            self.watch_changes();
        }
    }

    pub(super) fn watch_changes(&mut self) {
        let Some(mut api) = self.api.clone() else {
            return;
        };
        if let Some(previous) = self.changes.take() {
            previous.abort();
        }
        self.sync_generation += 1;
        let generation = self.sync_generation;
        let sender = self.sender.clone();
        self.changes = Some(runtime::spawn(async move {
            loop {
                let result = api
                    .changes(|event| sender.send(Update::Change(generation, event)))
                    .await;
                let legacy = result
                    .as_ref()
                    .err()
                    .and_then(|e| e.downcast_ref::<reqwest::Error>())
                    .is_some_and(|e| e.status() == Some(reqwest::StatusCode::NOT_FOUND));
                sender.send(Update::Interrupted(generation, legacy));
                runtime::sleep(Duration::from_secs(2)).await;
                if !legacy && let Ok(fresh) = Daemon::discover().await {
                    api = fresh;
                    sender.send(Update::Resumed(generation, api.clone()));
                }
            }
        }));
    }

    pub(super) fn retry_recent(&self, generation: u64) {
        let sender = self.sender.clone();
        runtime::spawn(async move {
            runtime::sleep(Duration::from_secs(3)).await;
            sender.send(Update::RetryRecent(generation));
        });
    }

    pub(super) fn change(&mut self, event: Value) {
        let kind = string(&event, "type");
        let ready = kind == "sync.ready";
        if ready {
            self.sync_offline = false;
        }
        let refresh_settings = self.settings.refreshable()
            && (ready
                || match self.settings.page {
                    settings::Page::Projects => kind.starts_with("project."),
                    settings::Page::Agents => kind == "agent.updated",
                    settings::Page::Providers => kind == "provider.updated",
                    settings::Page::Servers | settings::Page::Plugins | settings::Page::Tools => {
                        kind == "config.updated"
                    }
                    _ => false,
                });
        if refresh_settings {
            self.refresh_settings();
        }
        if ready || kind.starts_with("project.") {
            if !(refresh_settings && self.settings.page == settings::Page::Projects)
                && let Some(api) = self.api.clone()
            {
                self.project_generation += 1;
                let revision = self.project_generation;
                let sender = self.sender.clone();
                runtime::spawn(async move {
                    sender.send(Update::ProjectList(
                        revision,
                        api.get(api.projects_path()).await,
                    ));
                });
            }
            self.recent();
            if ready && self.current.is_some() {
                self.reload_scope();
            }
        } else if matches!(
            kind,
            "agent.updated" | "provider.updated" | "config.updated"
        ) {
            self.reload_scope();
        } else if kind.starts_with("session.")
            || kind.starts_with("permission.")
            || kind.starts_with("question.")
        {
            self.recent();
            if kind == "session.updated" && self.id == string(&event, "id") {
                self.refresh();
            }
        }
    }
}
