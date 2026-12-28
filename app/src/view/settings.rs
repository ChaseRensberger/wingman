use super::*;
use crate::state::settings::Settings;

pub(super) fn back(s: &mut State, tx: &mut Tx) {
    if s.settings.locked() {
        return;
    }
    if s.settings.picker.take().is_some() {
        return;
    }
    if s.settings.selected.is_some() {
        s.settings_page(s.settings.page);
    } else if s.settings.page == Page::Home {
        s.show(None, tx);
    } else {
        s.settings_page(Page::Home);
    }
}

pub(super) fn header(s: &State, header: El) -> El {
    let f = &s.settings;
    let target = if f.selected.is_some() {
        f.page.title()
    } else if f.page == Page::Home {
        "Chat"
    } else {
        "Settings"
    };
    let mut bar = header
        .child(
            chrome::icon_button(target, &chrome::BACK, back)
                .key("settings-back")
                .disabled(f.locked()),
        )
        .child(label(target, 14., INK).shrink().min_w(0.).truncate())
        .child(el().grow(1.));
    if !matches!(f.page, Page::Home | Page::Appearance) && f.selected.is_none() {
        bar = bar.child(
            button("Refresh", |s, _| s.settings_page(s.settings.page))
                .disabled(f.loading())
                .child(label("Refresh", 13., MUTED)),
        );
    }
    if f.selected.is_some() && matches!(f.page, Page::Agents | Page::Clients | Page::Projects) {
        return bar.child(
            action(
                if f.page == Page::Projects {
                    "Save project"
                } else if f.page == Page::Agents {
                    "Save agent"
                } else {
                    "Register client"
                },
                |s, _| s.save_settings(),
            )
            .key("settings-save")
            .disabled(f.loading()),
        );
    }
    bar.child(
        chrome::icon_button("Close", &chrome::CLOSE, |s, tx| s.show(None, tx))
            .key("settings-done")
            .disabled(f.locked()),
    )
}

fn hint(value: impl Into<String>) -> El {
    label(value, 13., MUTED).w_full().wrap().selectable(true)
}

fn item(title: &str, description: &str) -> El {
    col()
        .grow(1.)
        .shrink()
        .min_w(0.)
        .gap(4.)
        .child(
            text(title.to_owned())
                .font(TextStyle::new(15., 560.))
                .color(c(INK))
                .w_full()
                .wrap(),
        )
        .child(label(description.to_owned(), 13., MUTED).w_full().wrap())
}

fn card() -> El {
    row()
        .w_full()
        .center_y()
        .padding(14.)
        .gap(12.)
        .fill(c(CARD))
        .border(1., c(EDGE).alpha(0.55))
        .radius(10.)
}

fn link(title: &str, description: &str, click: impl Fn(&mut State, &mut Tx) + 'static) -> El {
    card()
        .role("button")
        .label(title.to_owned())
        .focusable(true)
        .on_press(click)
        .hover(c(INK).alpha(0.07))
        .child(item(title, description))
        .child(icon(&chrome::NEXT, 15.).color(c(MUTED)))
}

fn description(page: Page) -> &'static str {
    match page {
        Page::Providers => "Connect accounts and manage saved credentials.",
        Page::Agents => "Set instructions, models and tools for each agent.",
        Page::Projects => "Manage saved working directories.",
        Page::Tools => "Inspect available tools and their sources.",
        Page::Servers => "Connect or disconnect servers for the whole daemon.",
        Page::Plugins => "See which bundled plugins are enabled.",
        Page::Clients => {
            "Register applications to organize sessions and projects. Client IDs do not control access."
        }
        Page::Home => "",
        Page::Appearance => "Choose a theme and personalize your greeting.",
    }
}

pub(super) fn body(s: &State, width: f32) -> El {
    let f = &s.settings;
    let page = f.page;
    let title = match &f.selected {
        Some(v) if v.is_null() => {
            if page == Page::Projects {
                "New project"
            } else if page == Page::Agents {
                "New agent"
            } else {
                "Register client"
            }
        }
        Some(v) => v["name"].as_str().unwrap_or(string(v, "id")),
        None => page.title(),
    };
    let mut list = col()
        .key(format!(
            "settings-{}-{}",
            page.title(),
            if f.selected.is_some() {
                "detail"
            } else {
                "list"
            }
        ))
        .w(width)
        .grow(1.)
        .shrink()
        .min_h(0.)
        .scroll(ScrollSpec::default())
        .gap(10.)
        .pt(28.)
        .pb(24.)
        .child(
            text(title.to_owned())
                .font(TextStyle::new(24., 620.))
                .color(c(INK))
                .w_full()
                .wrap()
                .pb(10.),
        );
    if page == Page::Home {
        for p in Page::ALL {
            list = list.child(
                link(p.title(), description(p), move |s, _| s.settings_page(p))
                    .key(format!("settings-{}", p.title())),
            );
        }
        if let Some(api) = &s.api {
            list = list.child(hint(format!("Wingman daemon  ·  {}", api.version)));
        }
        return list;
    }
    if !f.error.is_empty() {
        list = list.child(
            label(f.error.clone(), 14., 0xffbe75)
                .key("settings-error")
                .w_full()
                .wrap()
                .selectable(true),
        );
    }
    if !f.notice.is_empty() {
        list = list.child(label(f.notice.clone(), 14., 0x90cead).key("settings-notice"));
    }
    if page == Page::Appearance {
        return list
            .child(hint("Display name"))
            .child(
                field("Your name", "display-name", &f.name)
                    .on_edit(|s: &mut State| &mut s.settings.name),
            )
            .child(hint("Theme"))
            .child(
                row()
                    .gap(10.)
                    .child(
                        action(if f.light { "Dark" } else { "✓ Dark" }, |s, _| {
                            s.settings.light = false
                        })
                        .key("dark"),
                    )
                    .child(
                        action(if f.light { "✓ Light" } else { "Light" }, |s, _| {
                            s.settings.light = true
                        })
                        .key("light"),
                    ),
            )
            .child(action("Save preferences", |s, _| s.save_settings()).key("settings-save"));
    }
    if let Some(selected) = &f.selected {
        return if page == Page::Providers {
            provider(list, f, selected)
        } else {
            editor(list, f)
        };
    }
    list = list.child(hint(description(page)));
    if matches!(page, Page::Providers | Page::Tools) && !s.directory().is_empty() {
        list = list.child(hint(format!("Directory: {}", s.directory())));
    }
    if matches!(page, Page::Agents | Page::Clients | Page::Projects) {
        list = list.child(
            action(
                if page == Page::Projects {
                    "New project"
                } else if page == Page::Agents {
                    "New agent"
                } else {
                    "Register client"
                },
                |s, _| s.settings.select(Value::Null),
            )
            .key("settings-new")
            .disabled(f.loading()),
        );
    }
    if f.loading() {
        return list.child(hint("Loading…"));
    }
    if f.rows.is_empty() && f.error.is_empty() {
        return list.child(hint("No entries found."));
    }
    for v in &f.rows {
        let id = string(v, "id");
        let name = v["name"].as_str().unwrap_or(id);
        let entry = match page {
            Page::Providers | Page::Agents => {
                let detail = if page == Page::Providers {
                    if v["route"]["auth_enabled"] == false || v["auth"]["source"] == "disabled" {
                        "Authentication disabled"
                    } else if v["auth"]["source"] == "env" {
                        "Environment variable"
                    } else if v["auth"]["configured"] == true {
                        "Configured"
                    } else {
                        "Not connected"
                    }
                } else {
                    v["model_ref"].as_str().unwrap_or("Choose a model in chat")
                };
                let row = v.clone();
                link(name, detail, move |s, _| s.settings.select(row.clone()))
                    .key(format!("manage-{id}"))
            }
            Page::Tools => {
                let source = string(v, "source");
                let scope = if v["directory_scoped"] == true {
                    " · Requires directory"
                } else {
                    ""
                };
                card().child(item(
                    name,
                    &format!("{source}{scope}\n{}", string(v, "description")),
                ))
            }
            Page::Servers => {
                let connected = v["status"] == "connected";
                let server = name.to_owned();
                card().child(item(name, string(v, "status"))).child(
                    action(
                        if connected { "Disconnect" } else { "Connect" },
                        move |s, _| s.server_connection(&server, connected),
                    )
                    .key(format!("mcp-{name}")),
                )
            }
            Page::Plugins => card().child(item(
                id,
                if v["enabled"] == true {
                    "Enabled"
                } else {
                    "Disabled"
                },
            )),
            Page::Clients => card().child(item(name, id)),
            Page::Projects => {
                let row = v.clone();
                link(name, string(v, "path"), move |s, _| {
                    s.settings.select(row.clone())
                })
                .key(format!("manage-{id}"))
            }
            Page::Home | Page::Appearance => unreachable!(),
        };
        list = list.child(entry);
    }
    list
}

fn field(title: &'static str, key: &'static str, value: &TextEdit) -> El {
    text_input(value, TextStyle::new(14., 400.))
        .key(key)
        .label(title)
        .placeholder(title, c(MUTED))
        .color(c(INK))
        .w_full()
        .min_h(42.)
        .padding(10.)
        .radius(8.)
        .border(1., c(EDGE))
        .focus_within_ring(1., -1., c(ACCENT))
        .fill(c(CARD))
}

fn remove(list: El, f: &Settings, title: &'static str) -> El {
    if f.confirm {
        list.child(hint("This change affects every client using this daemon."))
            .child(
                row()
                    .gap(8.)
                    .child(action("Cancel", |s, _| s.settings.confirm = false))
                    .child(
                        action("Confirm removal", |s, _| s.remove_setting())
                            .key("settings-remove-confirm")
                            .disabled(f.loading()),
                    ),
            )
    } else {
        list.child(
            button(title, |s, _| s.settings.confirm = true)
                .key("settings-remove")
                .disabled(f.loading())
                .child(label(title, 14., 0xffad99)),
        )
    }
}

fn provider(mut list: El, f: &Settings, v: &Value) -> El {
    let supports = |kind: &str| items(&v["auth_types"]).iter().any(|t| t["type"] == kind);
    let auth = &v["auth"];
    list = list.child(hint(format!(
        "Credential source: {} {}",
        string(auth, "source"),
        string(auth, "env")
    )));
    if let Some(attempt) = &f.attempt {
        list = list.child(hint(string(attempt, "instructions").to_owned()));
        let url = string(attempt, "url").to_owned();
        if url.starts_with("https://") {
            list =
                list.child(hint(url.clone()))
                    .child(action("Open sign-in page", move |_, tx| {
                        let _ = tx.open_url(&url);
                    }));
        }
        if !f.loading() {
            list = list
                .child(action("Check again", |s, _| s.check_sign_in(false)))
                .child(action("Leave sign-in pending", |s, _| {
                    s.settings.attempt = None
                }));
        }
        return list
            .child(action("Cancel sign-in", |s, _| s.check_sign_in(true)).key("oauth-cancel"));
    }
    if auth["source"] == "stored" {
        list = list.child(hint(
            "Connecting again replaces the saved credential for all clients.",
        ));
    }
    if supports("oauth") {
        list = list
            .child(label("ChatGPT subscription", 16., INK).pt(10.))
            .child(
                row()
                    .gap(8.)
                    .child(
                        action("Browser sign-in", |s, _| s.sign_in("browser"))
                            .disabled(f.loading()),
                    )
                    .child(
                        action("Device code", |s, _| s.sign_in("device"))
                            .key("oauth-device")
                            .disabled(f.loading()),
                    ),
            );
    }
    if supports("api_key") {
        list = list
            .child(label("API key", 16., INK).pt(10.))
            .child(
                field("Paste API key", "api-key", &f.key)
                    .secure()
                    .disabled(f.loading())
                    .on_edit(|s: &mut State| &mut s.settings.key),
            )
            .child(
                action("Save API key", |s, _| s.save_settings())
                    .key("settings-save")
                    .disabled(f.loading() || f.key.text.trim().is_empty()),
            );
    }
    if auth["source"] == "stored" {
        list = remove(list, f, "Remove saved credentials");
    }
    list
}

fn browse(kind: Page) -> El {
    let title = if kind == Page::Tools {
        "Choose tools"
    } else {
        "Choose model"
    };
    button(title, move |s, tx| {
        s.settings.picker = Some(kind);
        s.settings.query.clear();
        tx.focus("settings-query", false);
    })
    .key(title)
    .child(label(title, 13., ACCENT))
}

pub(super) fn choices(s: &State, kind: Page, w: f32, h: f32) -> El {
    let tools = kind == Page::Tools;
    let values = if tools {
        &s.catalog.scope.tools
    } else {
        &s.catalog.scope.models
    };
    let query = s.settings.query.text.to_lowercase();
    let selected = s.settings.tool_names();
    let mut popup = col()
        .key("settings-choices")
        .w((w - 32.).min(380.))
        .max_h((h - 100.).min(350.))
        .padding(8.)
        .gap(6.)
        .radius(12.)
        .fill(c(CARD))
        .border(1., c(EDGE))
        .shadow(6., 20., Color::srgb(0).alpha(0.22))
        .anchored_fit(
            if tools {
                "Choose tools"
            } else {
                "Choose model"
            },
            rune::Side::Bottom,
            rune::Align::Start,
            5.,
        )
        .modal_tx(true, back)
        .child(
            field(
                if tools { "Find tools" } else { "Find models" },
                "settings-query",
                &s.settings.query,
            )
            .on_edit(|s: &mut State| &mut s.settings.query),
        );
    let mut list = col()
        .w_full()
        .min_h(0.)
        .shrink()
        .scroll(ScrollSpec::default());
    let mut found = false;
    for value in values.iter().filter(|v| v.to_lowercase().contains(&query)) {
        found = true;
        let checked = if tools {
            selected.contains(&value.as_str())
        } else {
            s.settings.identifier.text == *value
        };
        let name = value.clone();
        list = list.child(
            button(value, move |s, _| {
                if tools {
                    s.settings.toggle_tool(&name);
                } else {
                    s.settings.identifier = TextEdit::new(name.clone());
                    s.settings.picker = None;
                }
            })
            .key(format!("choice-{value}"))
            .w_full()
            .child(
                label(
                    if checked {
                        format!("✓  {value}")
                    } else {
                        value.clone()
                    },
                    14.,
                    if checked { ACCENT } else { INK },
                )
                .shrink()
                .truncate(),
            ),
        );
    }
    if !found {
        list = list.child(hint(if !tools && s.loading_models {
            "Loading models…"
        } else {
            "No matches"
        }));
    }
    popup = popup.child(list);
    if tools {
        popup = popup.child(action("Done", back).key("apply-tools"));
    }
    popup
}

fn editor(mut list: El, f: &Settings) -> El {
    let agent = f.page == Page::Agents;
    list = list
        .child(label("Name", 14., INK))
        .child(
            field("Name", "settings-name", &f.name).on_edit(|s: &mut State| &mut s.settings.name),
        )
        .child(label(
            if f.page == Page::Projects {
                "Working directory"
            } else if agent {
                "Default model (optional)"
            } else {
                "Client ID"
            },
            14.,
            INK,
        ))
        .child(
            field(
                if f.page == Page::Projects {
                    "Absolute path or ~/project"
                } else if agent {
                    "provider/model"
                } else {
                    "Client ID"
                },
                "settings-id",
                &f.identifier,
            )
            .on_edit(|s: &mut State| &mut s.settings.identifier),
        );
    if agent {
        list = list
            .child(browse(Page::Providers))
            .child(label("Instructions", 14., INK))
            .child(
                field("Instructions", "instructions", &f.instructions)
                    .wrap()
                    .min_h(96.)
                    .on_edit(|s: &mut State| &mut s.settings.instructions),
            )
            .child(label("Tools", 14., INK))
            .child(
                field("Comma-separated tool names", "agent-tools", &f.tools)
                    .wrap()
                    .on_edit(|s: &mut State| &mut s.settings.tools),
            )
            .child(browse(Page::Tools))
            .child(label("Output schema (optional)", 14., INK))
            .child(
                field("JSON object", "agent-schema", &f.schema)
                    .wrap()
                    .on_edit(|s: &mut State| &mut s.settings.schema),
            );
    }
    if agent && f.selected.as_ref().is_some_and(|v| !v.is_null()) {
        list = remove(list, f, "Delete agent");
    }
    if f.page == Page::Projects && f.selected.as_ref().is_some_and(|v| !v.is_null()) {
        list = remove(list, f, "Delete project");
    }
    list.disabled(f.loading())
}
