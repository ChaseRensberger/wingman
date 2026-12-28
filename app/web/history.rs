use crate::state::{State, settings::Page};
use reqwest::Url;
use rune::Tx;

const PAGES: [(&str, Page); 9] = [
    ("settings", Page::Home),
    ("agents", Page::Agents),
    ("providers", Page::Providers),
    ("tools", Page::Tools),
    ("projects", Page::Projects),
    ("mcp", Page::Servers),
    ("plugins", Page::Plugins),
    ("clients", Page::Clients),
    ("appearance", Page::Appearance),
];

impl State {
    fn path(&self) -> String {
        let path = self.app_path();
        if self.browser_path.starts_with("/console/") {
            return path.replacen("/app/", "/console/", 1);
        }
        path
    }

    fn app_path(&self) -> String {
        if self.settings.visible {
            let page = PAGES
                .iter()
                .find(|(_, p)| *p == self.settings.page)
                .unwrap()
                .0;
            let id = self
                .requested_item
                .as_deref()
                .or_else(|| self.settings.selected.as_ref()?.get("id")?.as_str());
            if let Some(id) = id.filter(|v| crate::state::settings::segment(v)) {
                return format!("/app/{page}/{id}");
            }
            return format!("/app/{page}");
        }
        if !self.id.is_empty() {
            return format!("/app/sessions/{}", self.id);
        }
        if self.project.is_empty() {
            return "/app/".into();
        }
        let query = Url::parse_with_params(
            "https://localhost/app/sessions/new",
            [("project", &self.project)],
        )
        .unwrap();
        format!("{}?{}", query.path(), query.query().unwrap_or_default())
    }

    pub fn route(&mut self, href: &str, tx: &mut Tx) {
        if self.api.is_none() {
            return;
        }
        if self.busy || self.settings.locked() {
            let _ = tx.replace_url(&self.path());
            return;
        }
        let Ok(url) = Url::parse(href) else { return };
        let initial = self.browser_path.is_empty();
        self.browser_path = url.path().to_owned();
        let mut parts = url.path().trim_matches('/').split('/').skip(1);
        let section = parts.next().unwrap_or("");
        let id = parts
            .next()
            .filter(|id| crate::state::settings::segment(id))
            .unwrap_or("");
        if let Some((_, page)) = PAGES.iter().find(|(name, _)| *name == section) {
            if initial {
                self.load_session(String::new(), tx);
            }
            self.settings_page(*page);
            self.requested_item = (!id.is_empty()).then(|| id.to_owned());
        } else if section == "sessions" && !id.is_empty() && id != "new" {
            self.load_session(id.to_owned(), tx);
        } else {
            self.project = url
                .query_pairs()
                .find(|(k, _)| k == "project" || k == "workspace")
                .map(|(_, v)| v.into_owned())
                .unwrap_or_default();
            self.load_session(String::new(), tx);
        }
        self.browser_path = self.path();
        let _ = tx.replace_url(&self.browser_path);
    }

    pub fn sync_url(&mut self, tx: &mut Tx) {
        if self.browser_path.is_empty() || self.busy {
            return;
        }
        let path = self.path();
        if self.browser_path != path && tx.push_url(&path).is_ok() {
            self.browser_path = path;
        }
    }
}
