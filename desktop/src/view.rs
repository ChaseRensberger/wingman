use crate::client::{items, string};
use crate::state::{Menu, State};
use rune::{
    Color, Cx, El, Icon, Key, KeyEvent, ScrollSpec, TextEdit, TextStyle, Tx, col, el, icon, row,
    text, text_input,
};
use serde_json::{Value, json};
mod session;
mod settings;
use crate::state::session::{Panel, command_name};
use crate::state::settings::Page;

const BG: u32 = 0x191919;
const PANEL: u32 = 0x202020;
const CARD: u32 = 0x2d2d2d;
const EDGE: u32 = 0x414141;
const INK: u32 = 0xeeeeec;
const MUTED: u32 = 0xaaa9a6;
const ACCENT: u32 = 0xadc7ff;

const fn glyph(name: &'static str, body: &'static str) -> Icon {
    Icon {
        name,
        view: 24.,
        body,
    }
}
static PLUS: Icon = glyph(
    "new",
    r#"<path fill="currentColor" d="M11 4h2v7h7v2h-7v7h-2v-7H4v-2h7Z"/>"#,
);
static SEARCH: Icon = glyph(
    "search",
    r#"<path d="M16 16l5 5M18 10.5a7.5 7.5 0 1 1-15 0a7.5 7.5 0 1 1 15 0" stroke="currentColor" stroke-width="1.8" fill="none"/>"#,
);
static TOGGLE: Icon = glyph(
    "sidebar",
    r#"<path d="M4 4h16q1 0 1 1v14q0 1-1 1H4q-1 0-1-1V5q0-1 1-1M9 4v16" fill="none" stroke="currentColor" stroke-width="1.7"/>"#,
);
static SEND: Icon = glyph(
    "send",
    r#"<path d="M12 20V4M5 11l7-7 7 7" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>"#,
);
static DOWN: Icon = glyph(
    "down",
    r#"<path d="M5 9l7 7 7-7" fill="none" stroke="currentColor" stroke-width="2"/>"#,
);
static WING: Icon = glyph(
    "wing",
    r#"<path d="M1 6h3q1.3 0 2 1.4L8 11h2q1.3 0 2 1.4l3.4 6.5H8.6q-1.4 0-2.1-1.4L.4 6.9Q0 6 1 6ZM23 6h-3q-1.3 0-2 1.4l-4.1 7.3 2.2 4.1q1-.4 1.5-1.3L23.6 7Q24 6 23 6Z" fill="currentColor"/>"#,
);
static COMMAND: Icon = glyph(
    "command",
    r#"<path d="m5 6 6 6-6 6m8 0h6" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"/>"#,
);
static FOLDER: Icon = glyph(
    "folder",
    r#"<path d="M3 6q0-2 2-2h5l2 3h7q2 0 2 2v9q0 2-2 2H5q-2 0-2-2Z" fill="none" stroke="currentColor" stroke-width="1.6"/>"#,
);

thread_local! {
    static LIGHT:std::cell::Cell<bool>=const{std::cell::Cell::new(false)};
}

fn c(rgb: u32) -> Color {
    Color::srgb(if LIGHT.get() {
        match rgb {
            BG => 0xfaf9f6,
            PANEL => 0xf1f0ec,
            CARD => 0xeae9e4,
            EDGE => 0xd9d8d2,
            INK => 0x242420,
            MUTED => 0x62625c,
            ACCENT => 0x215c98,
            0x90cead | 0xaff0c4 => 0x176440,
            0xffad99 | 0xffb5a7 => 0x952d22,
            0xffbe75 => 0x8a4b0f,
            0x223049 => 0xe0ebfa,
            0x20382b => 0xd9f1df,
            0x412824 => 0xffe5df,
            other => other,
        }
    } else {
        rgb
    })
}
fn label(value: impl Into<String>, size: f32, color: u32) -> El {
    text(value.into())
        .font(TextStyle::new(size, 450.))
        .color(c(color))
}
fn button(title: &str, action: impl Fn(&mut State, &mut Tx) + 'static) -> El {
    row()
        .role("button")
        .label(title.to_owned())
        .focusable(true)
        .h(32.)
        .px(9.)
        .gap(7.)
        .center_y()
        .radius(8.)
        .hover(c(INK).alpha(0.07))
        .on_press(action)
}
fn action(title: &str, f: impl Fn(&mut State, &mut Tx) + 'static) -> El {
    button(title, f)
        .fill(c(EDGE))
        .child(label(title.to_owned(), 13., INK))
}
fn toggle(narrow: bool) -> El {
    button("Toggle sidebar", move |s, _| {
        if narrow {
            s.drawer = !s.drawer
        } else {
            s.sidebar = !s.sidebar
        }
    })
    .key("toggle")
    .child(icon(&TOGGLE, 18.).color(c(MUTED)))
}

fn sidebar(s: &State, narrow: bool) -> El {
    let mut list = col()
        .key("recents")
        .w_full()
        .grow(1.)
        .shrink()
        .min_h(0.)
        .scroll(ScrollSpec::default())
        .gap(2.);
    for attention in [true, false] {
        let mut group = s
            .catalog
            .sessions
            .iter()
            .filter(|v| s.filter.as_ref().is_none_or(|id| *id == v.project_id))
            .filter(|v| (v.run_status == "awaiting_input") == attention)
            .peekable();
        if group.peek().is_none() {
            continue;
        }
        list = list.child(
            label(
                if attention {
                    "Needs attention"
                } else {
                    "Recent"
                },
                12.,
                MUTED,
            )
            .pt(18.)
            .pb(6.)
            .px(10.),
        );
        for session in group {
            let id = session.id.clone();
            let title = if session.title.is_empty() {
                "Untitled"
            } else {
                &session.title
            };
            let mut entry = button(title, move |s, tx| s.open(id.clone(), tx))
                .key(format!("session-{}", session.id))
                .w_full();
            if s.id == session.id {
                entry = entry.fill(c(EDGE));
            }
            if !session.run_status.is_empty() {
                entry = entry.child(el().size(6., 6.).radius(3.).fill(c(if attention {
                    0xffbe75
                } else {
                    ACCENT
                })));
            }
            list = list.child(entry.child(label(title.to_owned(), 13.5, INK).shrink().truncate()));
        }
    }
    let connected = s.api.is_some() && !s.reconnecting;
    col()
        .w(if narrow { 300. } else { 254. })
        .h_full()
        .fill(c(PANEL))
        .padding(10.)
        .gap(3.)
        .child(
            row()
                .w_full()
                .center_y()
                .h(42.)
                .gap(5.)
                .child(toggle(narrow))
                .child(
                    text("Wingman")
                        .font(TextStyle::new(17., 650.))
                        .color(c(INK)),
                ),
        )
        .child(
            button("New session", State::new_session)
                .key("new")
                .w_full()
                .child(icon(&PLUS, 18.).color(c(INK)))
                .child(label("New session", 14., INK)),
        )
        .child(
            button("Search", |s, tx| s.show(Some(Menu::Sessions), tx))
                .key("find")
                .w_full()
                .child(icon(&SEARCH, 18.).color(c(INK)))
                .child(label("Search", 14., INK)),
        )
        .child(
            button("Commands", |s, tx| s.show(Some(Menu::Commands), tx))
                .key("commands")
                .w_full()
                .child(icon(&COMMAND, 18.).color(c(INK)))
                .child(label("Commands", 14., INK))
                .child(el().grow(1.))
                .child(label("Ctrl P", 12., MUTED)),
        )
        .child(
            button("Filter by project", |s, tx| s.show(Some(Menu::Filter), tx))
                .key("filter")
                .w_full()
                .child(icon(&FOLDER, 18.).color(c(INK)))
                .child(
                    label(
                        match &s.filter {
                            None => "All projects",
                            Some(id) if id.is_empty() => "No project",
                            Some(id) => s
                                .catalog
                                .projects
                                .iter()
                                .find(|v| v.id == *id)
                                .map_or("All projects", |v| v.name.as_str()),
                        }
                        .to_owned(),
                        14.,
                        INK,
                    )
                    .grow(1.)
                    .shrink()
                    .truncate(),
                )
                .child(icon(&DOWN, 14.).color(c(MUTED))),
        )
        .child(list)
        .child(
            button("Settings", |s, _| s.settings_page(Page::Home))
                .key("settings")
                .w_full()
                .disabled(s.busy || s.settings.locked())
                .child(label("Settings", 14., INK)),
        )
        .child(
            row()
                .h(38.)
                .px(10.)
                .center_y()
                .gap(9.)
                .child(el().size(7., 7.).radius(4.).fill(c(if connected {
                    0x90cead
                } else {
                    MUTED
                })))
                .child(label(
                    if connected {
                        "Local daemon"
                    } else if s.reconnecting || s.busy {
                        "Connecting…"
                    } else {
                        "Offline"
                    },
                    12.,
                    MUTED,
                )),
        )
}

fn menu(s: &State, kind: Menu, width: f32, height: f32) -> El {
    let title = match kind {
        Menu::Filter => "Filter sessions by project",
        Menu::Commands => "Search commands and settings",
        Menu::Sessions => "Search sessions",
        Menu::Projects => "Search projects or enter an absolute folder path",
        Menu::Agents => "Choose agent",
        Menu::Models => "Choose model",
    };
    let query = s.search.text.to_lowercase();
    let mut options: Vec<(&str, &str)> = match kind {
        Menu::Commands => {
            let mut rows = vec![
                ("new", "New session"),
                ("find", "Search sessions"),
                ("agent", "Switch agent"),
                ("model", "Switch model"),
            ];
            if s.current.is_some() {
                rows.extend([
                    ("overview", "Inspect context"),
                    ("calls", "Inspect model calls"),
                    ("changes", "Review changes"),
                    ("json", "View raw messages"),
                    ("edit", "Edit or delete session"),
                    ("copy", "Copy session ID"),
                    ("path", "Copy working directory"),
                ]);
            } else {
                rows.push(("project", "Choose project"));
            }
            rows.extend(Page::ALL.iter().map(|p| (p.title(), p.title())));
            rows
        }
        Menu::Sessions => s
            .catalog
            .sessions
            .iter()
            .filter(|v| {
                query.is_empty()
                    || v.title.to_lowercase().contains(&query)
                    || v.id.to_lowercase().contains(&query)
                    || v.work_dir.to_lowercase().contains(&query)
                    || s.catalog
                        .projects
                        .iter()
                        .any(|p| p.id == v.project_id && p.name.to_lowercase().contains(&query))
            })
            .map(|v| (v.id.as_str(), v.title.as_str()))
            .collect(),
        Menu::Projects | Menu::Filter => s
            .catalog
            .projects
            .iter()
            .map(|v| (v.id.as_str(), v.name.as_str()))
            .collect(),
        Menu::Agents => s
            .agents()
            .map(|v| (v.id.as_str(), v.name.as_str()))
            .collect(),
        Menu::Models => s
            .catalog
            .scope
            .models
            .iter()
            .map(|v| (v.as_str(), v.as_str()))
            .collect(),
    };
    if kind == Menu::Projects || kind == Menu::Filter {
        options.insert(0, ("", "No project"));
    }
    if kind == Menu::Filter {
        options.insert(0, ("*", "All projects"));
    }
    if kind == Menu::Models
        && s.agents()
            .any(|v| v.id == s.agent && !v.model_ref.is_empty())
    {
        options.insert(0, ("", "Agent default"));
    }
    if kind != Menu::Sessions && !query.is_empty() {
        options.retain(|(id, name)| {
            name.to_lowercase().contains(&query) || id.to_lowercase().contains(&query)
        });
    }
    if kind == Menu::Projects && std::path::Path::new(&s.search.text).is_absolute() {
        options.insert(0, (&s.search.text, &s.search.text));
    }
    let selected = s.selection.min(options.len().saturating_sub(1));
    let first = options.get(selected).map(|(id, _)| id.to_string());
    let keys: Vec<_> = options
        .iter()
        .map(|(id, _)| format!("option-{id}"))
        .collect();
    let mut list = col()
        .key("results")
        .w_full()
        .shrink()
        .min_h(0.)
        .scroll(ScrollSpec::default());
    if options.is_empty() {
        list = list.child(
            label(
                if kind == Menu::Models && s.loading_models {
                    "Loading models…"
                } else if kind == Menu::Agents && s.loading_scope {
                    "Loading agents…"
                } else if kind == Menu::Models && s.catalog.scope.models.is_empty() {
                    "No models available. Check provider configuration."
                } else {
                    "No matches"
                },
                14.,
                MUTED,
            )
            .wrap()
            .padding(12.),
        );
    }
    if kind == Menu::Models && !s.loading_models && s.catalog.scope.models.is_empty() {
        list = list.child(action("Manage providers", |s, _| {
            s.settings_page(Page::Providers)
        }));
    }
    if kind == Menu::Projects || kind == Menu::Filter {
        list = list.child(
            button("Manage projects", |s, _| s.settings_page(Page::Projects))
                .key("manage-projects")
                .child(label("Manage projects", 14., ACCENT)),
        );
    }
    for (i, (id, name)) in options.into_iter().enumerate() {
        let title = if name.is_empty() { id } else { name };
        let identifier = id.to_owned();
        list = list.child(
            button(title, move |s, tx| choose(s, kind, identifier.clone(), tx))
                .key(format!("option-{id}"))
                .fill(c(if selected == i { EDGE } else { CARD }))
                .w_full()
                .child(label(title.to_owned(), 14., INK).shrink().truncate()),
        );
    }
    col()
        .w(width.min(530.))
        .max_h((height - 96.).max(160.))
        .radius(16.)
        .fill(c(CARD))
        .padding(12.)
        .gap(10.)
        .child(
            row()
                .w_full()
                .center_y()
                .child(
                    text_input(&s.search, TextStyle::new(15., 400.))
                        .key("search")
                        .label(title)
                        .placeholder(title, c(MUTED))
                        .color(c(INK))
                        .h(38.)
                        .px(8.)
                        .grow(1.)
                        .shrink()
                        .on_edit(|s: &mut State| &mut s.search)
                        .on_input_change(|s: &mut State, tx| {
                            s.selection = 0;
                            tx.scroll_to_y("results", 0.);
                        })
                        .on_key_preview(move |s: &mut State, ev: &KeyEvent, tx: &mut Tx| {
                            if keys.is_empty() {
                                return false;
                            }
                            s.selection = match ev.key {
                                Key::Down => (selected + 1) % keys.len(),
                                Key::Up => (selected + keys.len() - 1) % keys.len(),
                                _ => return false,
                            };
                            tx.scroll_into_view(keys[s.selection].clone());
                            true
                        })
                        .on_submit(move |s: &mut State, tx| {
                            if let Some(id) = &first {
                                choose(s, kind, id.clone(), tx)
                            }
                        }),
                )
                .child(button("Close", |s, tx| s.show(None, tx)).child(label("Esc", 12., MUTED))),
        )
        .child(list)
}

fn choose(s: &mut State, kind: Menu, id: String, tx: &mut Tx) {
    match kind {
        Menu::Filter => {
            s.filter = (id != "*").then_some(id.clone());
            if s.id.is_empty() && id != "*" {
                s.change_project(id);
            }
        }
        Menu::Commands => {
            s.show(None, tx);
            match id.as_str() {
                "new" => s.new_session(tx),
                "find" => s.show(Some(Menu::Sessions), tx),
                "agent" => s.show(Some(Menu::Agents), tx),
                "model" => s.show(Some(Menu::Models), tx),
                "project" => s.show(Some(Menu::Projects), tx),
                "overview" => s.inspect(Panel::Overview, ""),
                "calls" => s.inspect(Panel::Calls, ""),
                "changes" => s.inspect(Panel::Changes, ""),
                "json" => s.inspect(Panel::Messages, ""),
                "edit" => s.inspect(Panel::Edit, ""),
                "copy" => tx.copy(s.id.clone()),
                "path" => tx.copy(s.directory()),
                _ => {
                    if let Some(page) = Page::ALL.into_iter().find(|p| p.title() == id) {
                        s.settings_page(page);
                    }
                }
            }
            return;
        }
        Menu::Sessions => s.open(id, tx),
        Menu::Projects => s.change_project(id),
        Menu::Agents if !s.busy => {
            s.select_agent(&id);
            s.save();
        }
        Menu::Models if !s.busy => {
            s.model = id;
            s.save();
        }
        _ => {}
    }
    s.show(None, tx);
}

fn picker(name: &str, kind: Menu) -> El {
    button(name, move |s, tx| s.show(Some(kind), tx))
        .shrink()
        .min_w(0.)
        .child(label(name.to_owned(), 13., INK).shrink().truncate())
        .child(icon(&DOWN, 12.).color(c(MUTED)))
}

fn composer(s: &State, width: f32) -> El {
    let project = s
        .catalog
        .projects
        .iter()
        .find(|v| v.id == s.project)
        .map(|v| v.name.as_str())
        .unwrap_or(if s.project.is_empty() {
            "Project"
        } else {
            &s.project
        });
    let agent = s.agents().find(|a| a.id == s.agent);
    let model = if s.model.is_empty() {
        agent.map(|a| a.model_ref.as_str()).unwrap_or_default()
    } else {
        &s.model
    };
    let model = if model.is_empty() {
        "Model"
    } else {
        model.split_once('/').map_or(model, |(_, v)| v)
    };
    let run = s.current.as_ref().and_then(|v| v.run.clone());
    let submit = if let Some(id) = run {
        let mut actions = row().center_y().gap(8.);
        if !s.input.text.trim().is_empty() {
            actions = actions.child(
                action("Queue", State::send)
                    .key("queue")
                    .disabled(s.busy || s.loading_scope || agent.is_none()),
            );
        }
        actions.child(
            button("Stop run", move |s, _| {
                s.reply(format!("runs/{id}/abort"), Value::Null)
            })
            .key("stop")
            .radius(16.)
            .fill(c(INK))
            .child(el().size(13., 13.).radius(3.).fill(c(BG))),
        )
    } else {
        let enabled = !s.input.text.trim().is_empty()
            && !s.busy
            && !s.loading_scope
            && s.api.is_some()
            && agent.is_some();
        button("Send", State::send)
            .key("send")
            .radius(16.)
            .disabled(!enabled)
            .fill(c(if enabled { INK } else { EDGE }))
            .child(icon(&SEND, 16.).color(c(if enabled { BG } else { MUTED })))
    };
    let input = text_input(&s.input, TextStyle::new(15., 400.))
        .key("prompt")
        .label("Message")
        .placeholder(
            if s.id.is_empty() {
                "What would you like to work on?"
            } else if s.current.as_ref().is_some_and(|v| v.run.is_some()) {
                "Queue a follow-up…"
            } else {
                "Reply…"
            },
            c(MUTED),
        )
        .color(c(INK))
        .w_full()
        .min_h(46.)
        .max_h(132.)
        .wrap()
        .disabled(s.busy && s.api.is_some())
        .on_edit(|s: &mut State| &mut s.input)
        .on_input_change(|s: &mut State, _| s.save())
        .on_submit(State::send);
    let mut controls = row().w_full().center_y();
    if s.id.is_empty() {
        controls = controls.child(picker(project, Menu::Projects).key("project"));
    } else if !s.project.is_empty() {
        controls = controls.child(
            label(project.to_owned(), 13., MUTED)
                .key("location")
                .px(9.)
                .truncate()
                .shrink(),
        );
    }
    controls = controls
        .child(el().grow(1.))
        .child(
            picker(
                agent.map(|a| a.name.as_str()).unwrap_or("Agent"),
                Menu::Agents,
            )
            .key("agent"),
        )
        .child(picker(model, Menu::Models).key("model"));
    let mut composer = col().key("composer").w(width).gap(4.);
    if let Some(query) = s.input.text.strip_prefix('/')
        && !query.contains(char::is_whitespace)
    {
        for cmd in s
            .commands
            .iter()
            .filter(|v| command_name(v).starts_with(query))
            .take(4)
        {
            let name = format!("/{}", command_name(cmd));
            let prompt = format!("{name} ");
            composer = composer.child(
                button(&name, move |s, tx| {
                    s.input = TextEdit::new(prompt.clone());
                    s.save();
                    tx.focus("prompt", false);
                })
                .key(format!("slash-{name}"))
                .child(label(name, 14., ACCENT))
                .child(
                    label(string(cmd, "description").to_owned(), 13., MUTED)
                        .shrink()
                        .truncate(),
                ),
            );
        }
    }
    composer
        .child(
            col()
                .w_full()
                .radius(16.)
                .border(1., c(EDGE))
                .fill(c(CARD))
                .padding(14.)
                .gap(8.)
                .child(input)
                .child(
                    row()
                        .w_full()
                        .center_y()
                        .justify_between()
                        .child(label(
                            if s.busy && s.api.is_none() {
                                "Connecting…"
                            } else if s.busy {
                                "Sending…"
                            } else if s.current.as_ref().is_some_and(|v| v.run.is_some()) {
                                "Working…"
                            } else {
                                ""
                            },
                            12.,
                            MUTED,
                        ))
                        .child(submit),
                ),
        )
        .child(controls)
}

fn keys(s: &mut State, ev: &KeyEvent, tx: &mut Tx, narrow: bool) -> bool {
    if ev.key == Key::Escape && s.drawer {
        s.drawer = false;
    } else if ev.key == Key::Escape && s.settings.visible {
        settings::back(s, tx);
    } else if ev.key == Key::Escape && s.menu.is_none() && s.inspector.visible && !s.busy {
        s.inspector.close();
    } else if ev.is_command('p') {
        s.show(Some(Menu::Commands), tx);
    } else if ev.is_command('i') && s.current.is_some() && !s.settings.visible && !s.busy {
        if s.inspector.visible {
            s.inspector.close();
        } else {
            s.inspect(Panel::Overview, "");
        }
    } else if ev.is_command(',') {
        s.settings_page(Page::Home);
    } else if ev.is_command('k') {
        s.show(Some(Menu::Sessions), tx);
    } else if ev.is_command('n') {
        s.new_session(tx);
    } else if ev.is_command('b') {
        if narrow {
            s.drawer = !s.drawer;
        } else {
            s.sidebar = !s.sidebar;
        }
    } else if ev.key == Key::Escape && (s.menu.is_some() || s.drawer) {
        s.show(None, tx);
    } else {
        return false;
    }
    true
}

fn permission(v: &Value, width: f32, height: f32) -> El {
    let path = format!("permission-requests/{}/reply", string(v, "id"));
    let deny = path.clone();
    let always = path.clone();
    let resources = items(&v["resources"])
        .iter()
        .filter_map(Value::as_str)
        .collect::<Vec<_>>()
        .join("\n");
    col()
        .key("permission")
        .w(width)
        .max_h(height * 0.42)
        .radius(14.)
        .fill(c(CARD))
        .padding(14.)
        .gap(10.)
        .mb(8.)
        .child(label(format!("Allow {}?", string(v, "action")), 15., INK).wrap())
        .child(
            col()
                .key("resources")
                .shrink()
                .min_h(0.)
                .scroll(ScrollSpec::default())
                .child(
                    text(resources)
                        .font(TextStyle::new(13., 400.).mono())
                        .color(c(INK))
                        .wrap()
                        .selectable(true),
                ),
        )
        .child(
            label(
                "Always allow remembers this action for this session, even after restart.",
                12.,
                MUTED,
            )
            .w_full()
            .wrap(),
        )
        .child(
            row()
                .gap(6.)
                .child(
                    action("Allow once", move |s, _| {
                        s.reply(path.clone(), json!({"response":"once"}))
                    })
                    .key("allow"),
                )
                .child(
                    action("Always allow", move |s, _| {
                        s.reply(always.clone(), json!({"response":"always"}))
                    })
                    .key("always"),
                )
                .child(action("Reject", move |s, _| {
                    s.reply(deny.clone(), json!({"response":"reject"}))
                })),
        )
}

fn question(s: &State, v: &Value, width: f32, height: f32) -> El {
    let path = format!("questions/{}/reply", string(v, "id"));
    let dismiss = path.clone();
    let mut form = col()
        .w_full()
        .key("questions")
        .gap(8.)
        .shrink()
        .min_h(0.)
        .scroll(ScrollSpec::default());
    for (i, q) in items(&v["questions"]).iter().enumerate() {
        form = form.child(label(string(q, "question").to_owned(), 15., INK).wrap());
        let multiple = q["multiple"] == true;
        for item in items(&q["options"]) {
            let name = string(item, "label").to_owned();
            let description = string(item, "description");
            let selected = s.answers[i].text.lines().any(|line| line == name);
            let title = if description.is_empty() {
                name.clone()
            } else {
                format!("{name} — {description}")
            };
            form = form.child(
                row()
                    .w_full()
                    .padding(8.)
                    .radius(6.)
                    .role("button")
                    .focusable(true)
                    .fill(c(if selected { EDGE } else { PANEL }))
                    .hover(Color::WHITE.alpha(0.07))
                    .child(label(title, 13., INK).wrap().shrink())
                    .on_press(move |s: &mut State| {
                        let mut values = if multiple {
                            s.answers[i].text.lines().map(str::to_owned).collect()
                        } else {
                            Vec::new()
                        };
                        if selected {
                            values.retain(|v| v != &name);
                        } else {
                            values.push(name.clone());
                        }
                        s.answers[i] = TextEdit::new(values.join("\n"));
                    }),
            );
        }
        form = form.child(
            text_input(&s.answers[i], TextStyle::new(14., 400.))
                .key(format!("answer-{i}"))
                .label("Answer")
                .w_full()
                .min_h(38.)
                .padding(8.)
                .radius(6.)
                .fill(c(BG))
                .color(c(INK))
                .placeholder("Type an answer", c(MUTED))
                .on_edit(move |s: &mut State| &mut s.answers[i]),
        );
    }
    let prompts = items(&v["questions"]).to_vec();
    col()
        .key("question")
        .w(width)
        .max_h(height * 0.46)
        .radius(14.)
        .fill(c(CARD))
        .padding(14.)
        .gap(10.)
        .mb(8.)
        .child(form)
        .child(
            row()
                .gap(8.)
                .child(
                    action("Answer", move |s, _| {
                        let answers: Vec<Vec<&str>> = s
                            .answers
                            .iter()
                            .zip(&prompts)
                            .map(|(v, q)| {
                                if q["multiple"] == true {
                                    v.text
                                        .lines()
                                        .filter(|line| !line.trim().is_empty())
                                        .collect()
                                } else {
                                    vec![v.text.trim()]
                                }
                            })
                            .collect();
                        s.reply(path.clone(), json!({"status":"answered","answers":answers}));
                    })
                    .key("answer")
                    .disabled(s.answers.iter().any(|v| v.text.trim().is_empty())),
                )
                .child(action("Dismiss", move |s, _| {
                    s.reply(dismiss.clone(), json!({"status":"dismissed"}))
                })),
        )
}

fn markdown(value: &str) -> El {
    use rune_markdown::{Event, Parser, Tag, TagEnd};
    let mut out = col().w_full().gap(10.);
    let mut buf = String::new();
    let mut style = TextStyle::new(15., 400.);
    let mut code = false;
    for event in Parser::new(value) {
        match event {
            Event::Start(Tag::Heading { .. }) => style = TextStyle::new(18., 625.),
            Event::Start(Tag::CodeBlock(_)) => {
                style = TextStyle::new(13., 400.).mono();
                code = true;
            }
            Event::Start(Tag::Item) => buf.push_str("•  "),
            Event::Text(t) | Event::Code(t) | Event::Html(t) | Event::InlineHtml(t) => {
                buf.push_str(&t)
            }
            Event::SoftBreak | Event::HardBreak => buf.push('\n'),
            Event::End(
                TagEnd::Paragraph | TagEnd::Heading(_) | TagEnd::Item | TagEnd::CodeBlock,
            ) => {
                if !buf.trim().is_empty() {
                    let mut block = text(buf.trim_end().to_owned())
                        .w_full()
                        .font(style)
                        .wrap()
                        .color(c(INK))
                        .selectable(true);
                    if code {
                        block = block.padding(14.).radius(10.).fill(c(PANEL));
                    }
                    out = out.child(block);
                }
                buf.clear();
                style = TextStyle::new(15., 400.);
                code = false;
            }
            _ => {}
        }
    }
    if !buf.is_empty() {
        out = out.child(label(buf, 15., INK).wrap().selectable(true));
    }
    out
}

fn tool_details(part: &Value) -> String {
    let mut details = String::new();
    if !part["input"].is_null() && items(&part["metadata"]["files"]).is_empty() {
        details.push_str(&serde_json::to_string_pretty(&part["input"]).unwrap_or_default());
        details.push('\n');
    }
    details.push_str(string(part, "output"));
    for output in items(&part["output"])
        .iter()
        .chain(items(&part["output_parts"]))
    {
        details.push_str(string(output, "text"));
    }
    let error = string(part, "error");
    if !error.is_empty() {
        if !details.is_empty() && !details.ends_with('\n') {
            details.push('\n');
        }
        details.push_str("Error: ");
        details.push_str(error);
    }
    if !part["structured"].is_null() && details.is_empty() {
        details = serde_json::to_string_pretty(&part["structured"]).unwrap_or_default();
    }
    if details.is_empty() && items(&part["metadata"]["files"]).is_empty() {
        serde_json::to_string_pretty(part).unwrap_or_default()
    } else {
        details
    }
}

#[test]
fn failed_tools_show_input_output_and_reason() {
    let details = tool_details(
        &json!({"input":{"path":"app.rs"},"output":"partial","error":"Tool execution interrupted"}),
    );
    assert!(details.contains("app.rs"));
    assert!(details.contains("partial\nError: Tool execution interrupted"));
}

fn transcript(s: &State, width: f32) -> El {
    let mut list = col().w(width).gap(18.).py(18.);
    if let Some(snapshot) = &s.current {
        for (i, message) in items(&snapshot.detail["history"]).iter().enumerate() {
            let user = message["role"] == "user";
            for (j, part) in items(&message["content"]).iter().enumerate() {
                match string(part, "type") {
                    "text" if user => {
                        list = list.child(
                            row()
                                .key(format!("user-{i}-{j}"))
                                .w_full()
                                .justify_end()
                                .child(
                                    label(string(part, "text").to_owned(), 15., INK)
                                        .max_w(width * 0.85)
                                        .wrap()
                                        .selectable(true)
                                        .px(16.)
                                        .py(12.)
                                        .fill(c(CARD))
                                        .radius(12.),
                                ),
                        );
                    }
                    "text" => {
                        list = list
                            .child(markdown(string(part, "text")).key(format!("assistant-{i}-{j}")))
                    }
                    "reasoning" if !string(part, "reasoning").is_empty() => {
                        list = list.child(session::reasoning(
                            s,
                            format!("reason-{i}-{j}"),
                            string(part, "reasoning"),
                        ));
                    }
                    "tool" | "tool_call" | "tool_result" => {
                        let key = format!("tool-{i}-{j}");
                        let expanded = s.expanded.contains(&key);
                        let title = session::tool_title(part, expanded);
                        let item_key = key.clone();
                        list = list.child(
                            button(&title, move |s, _| {
                                if !s.expanded.remove(&key) {
                                    s.expanded.insert(key.clone());
                                }
                            })
                            .key(item_key)
                            .child(
                                label(
                                    title,
                                    13.,
                                    if part["is_error"] == true || !string(part, "error").is_empty()
                                    {
                                        0xffad99
                                    } else {
                                        MUTED
                                    },
                                )
                                .shrink()
                                .truncate(),
                            ),
                        );
                        if expanded {
                            for file in items(&part["metadata"]["files"]) {
                                list = list.child(session::diff(file));
                            }
                            let details = tool_details(part);
                            if details.is_empty() {
                                continue;
                            }
                            list = list.child(
                                text(details)
                                    .key(format!("details-{i}-{j}"))
                                    .w_full()
                                    .wrap()
                                    .selectable(true)
                                    .padding(12.)
                                    .radius(10.)
                                    .font(TextStyle::new(13., 400.).mono())
                                    .color(c(INK))
                                    .fill(c(PANEL)),
                            );
                        }
                    }
                    _ => {}
                }
            }
            if message["role"] == "assistant" {
                let response = items(&message["content"])
                    .iter()
                    .filter(|v| v["type"] == "text")
                    .map(|v| string(v, "text"))
                    .collect::<Vec<_>>()
                    .join("\n\n");
                if !response.is_empty() {
                    list = list.child(
                        button("Copy response", move |_, tx| tx.copy(response.clone()))
                            .key(format!("copy-{i}"))
                            .child(label("Copy response", 12., MUTED)),
                    );
                }
            }
        }
    } else {
        list = list.child(label("Loading session…", 14., MUTED));
    }
    if !s.reasoning.is_empty() {
        list = list.child(session::reasoning(s, "thinking".into(), &s.reasoning));
    }
    if !s.streaming.is_empty() {
        list = list.child(markdown(&s.streaming).key("streaming"));
    }
    col()
        .key(format!("transcript-{}", s.id))
        .grow(1.)
        .shrink()
        .min_h(0.)
        .w_full()
        .center_y()
        .scroll(ScrollSpec::stick_bottom())
        .child(list)
}

pub fn view(s: &State, cx: &mut Cx<State>) -> El {
    LIGHT.set(
        if s.settings.visible && s.settings.page == Page::Appearance {
            s.settings.light
        } else {
            s.preferences.light
        },
    );
    let (w, h) = cx.window_size();
    let narrow = w < 768.;
    let side = if narrow { s.drawer } else { s.sidebar };
    let mut root =
        row().w_full().h_full().fill(c(BG)).on_key_preview(
            move |s: &mut State, ev: &KeyEvent, tx: &mut Tx| keys(s, ev, tx, narrow),
        );
    if side {
        root = root.child(sidebar(s, narrow));
        if narrow {
            return root.child(
                el().grow(1.)
                    .h_full()
                    .on_press(|s: &mut State| s.drawer = false),
            );
        }
    }
    let width = (w - if side { 254. } else { 0. } - 36.).max(200.);
    let mut main = col()
        .key("main")
        .grow(1.)
        .shrink()
        .min_w(0.)
        .h_full()
        .center_y()
        .pb(14.);
    let mut header = row()
        .key("header")
        .w_full()
        .h(50.)
        .center_y()
        .px(12.)
        .gap(8.);
    if !side {
        header = header.child(toggle(narrow));
    }
    if s.settings.visible {
        return root.child(
            main.child(settings::header(s, header))
                .child(settings::body(s, width.min(700.))),
        );
    }
    if let Some(session) = &s.current {
        header = header
            .child(
                label(string(&session.detail, "title").to_owned(), 14., INK)
                    .grow(1.)
                    .shrink()
                    .truncate(),
            )
            .child(
                button("Inspect session", |s, _| {
                    if s.inspector.visible && !s.busy {
                        s.inspector.close();
                    } else {
                        s.inspect(Panel::Overview, "");
                    }
                })
                .key("inspect")
                .child(label(
                    "Inspect",
                    13.,
                    if s.inspector.visible { ACCENT } else { MUTED },
                )),
            )
            .child(
                button("Edit session", |s, _| s.inspect(Panel::Edit, ""))
                    .key("edit-session")
                    .child(label("•••", 14., MUTED)),
            )
            .child(
                button("New session", State::new_session).child(icon(&PLUS, 18.).color(c(MUTED))),
            );
    }
    main = main.child(header);
    if let Some(kind) = s.menu {
        return root.child(main.child(col().grow(1.).center().child(menu(s, kind, width, h))));
    }
    let home = s.id.is_empty();
    let panel = s.inspector.visible && !home;
    let split = panel && width >= 830.;
    if panel && !split {
        return root.child(main.child(session::panel(s, width)));
    }
    let width = if split { width - 388. } else { width };
    let width = width.min(if home { 656. } else { 760. });
    if home {
        main = main.child(el().key("before").grow(1.)).child(
            row()
                .key("brand")
                .center_y()
                .gap(10.)
                .pb(24.)
                .child(icon(&WING, 44.).color(c(0x408fcb)))
                .child(
                    text(if s.preferences.name.is_empty() {
                        "Wingman".to_owned()
                    } else {
                        format!("Hello, {}", s.preferences.name)
                    })
                    .max_w(width - 60.)
                    .truncate()
                    .font(TextStyle::new(32., 580.))
                    .color(c(INK)),
                ),
        );
    } else {
        main = main.child(transcript(s, width));
        if let Some(queue) = session::queue(s, width) {
            main = main.child(queue);
        }
        if let Some(session) = &s.current {
            if let Some(v) = &session.permission {
                main = main.child(permission(v, width, h));
            } else if let Some(v) = &session.question {
                main = main.child(question(s, v, width, h));
            }
        }
    }
    if s.draft_error {
        main = main.child(label("Could not save draft", 13., 0xffbe75));
    }
    if let Some(reason) = &s.run_error {
        main = main.child(
            label(reason.clone(), 13., 0xffbe75)
                .w(width)
                .wrap()
                .selectable(true)
                .pb(8.),
        );
        if s.input.text.is_empty() && s.failed_message().is_some() {
            main = main.child(
                action("Restore failed prompt", State::restore_failed).key("restore-failed"),
            );
        }
    }
    if !s.error.is_empty() || s.reconnecting {
        main = main.child(
            row()
                .w(width)
                .center_y()
                .pb(8.)
                .gap(8.)
                .child(
                    label(
                        if s.reconnecting {
                            "Reconnecting…".to_owned()
                        } else {
                            s.error.clone()
                        },
                        13.,
                        0xffbe75,
                    )
                    .grow(1.)
                    .shrink()
                    .wrap(),
                )
                .child(action("Reconnect", |s, _| s.connect())),
        );
    } else if s.api.is_some() && !s.loading_scope && s.agent.is_empty() {
        main = main.child(
            label(
                "Choose a project or configure an agent to start.",
                13.,
                MUTED,
            )
            .pb(8.),
        );
    }
    main = main.child(composer(s, width));
    if home && s.api.is_some() && !s.loading_models && s.catalog.scope.models.is_empty() {
        main = main.child(
            button("Connect a provider", |s, _| {
                s.settings_page(Page::Providers)
            })
            .key("connect-provider")
            .child(label("Connect a provider", 13., ACCENT)),
        );
    }
    if home {
        main = main.child(el().key("after").grow(1.25));
    }
    root = root.child(main);
    if split {
        root = root.child(
            col()
                .w(388.)
                .h_full()
                .center_y()
                .fill(c(PANEL))
                .py(14.)
                .child(session::panel(s, 356.)),
        );
    }
    root
}
