use crate::client::{items, string};
use crate::state::{Menu, State};
use rune::{
    Color, Cx, El, Icon, Key, KeyEvent, ScrollSpec, TextEdit, TextStyle, Tx, col, el, icon, row,
    text, text_input,
};
use serde_json::{Value, json};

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

fn c(rgb: u32) -> Color {
    Color::srgb(rgb)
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
        .hover(Color::WHITE.alpha(0.07))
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
            button("New session", |s, tx| s.open(String::new(), tx))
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
        .child(list)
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
        Menu::Sessions => "Search sessions",
        Menu::Projects => "Search projects or enter an absolute folder path",
        Menu::Agents => "Choose agent",
        Menu::Models => "Choose model",
    };
    let mut options: Vec<(&str, &str)> = match kind {
        Menu::Sessions => s
            .catalog
            .sessions
            .iter()
            .map(|v| (v.id.as_str(), v.title.as_str()))
            .collect(),
        Menu::Projects => s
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
    if kind == Menu::Projects {
        options.insert(0, ("", "No project"));
    }
    if kind == Menu::Models
        && s.agents()
            .any(|v| v.id == s.agent && !v.model_ref.is_empty())
    {
        options.insert(0, ("", "Agent default"));
    }
    let query = s.search.text.to_lowercase();
    options.retain(|(id, name)| {
        name.to_lowercase().contains(&query) || id.to_lowercase().contains(&query)
    });
    if kind == Menu::Projects && std::path::Path::new(&s.search.text).is_absolute() {
        options.insert(0, (&s.search.text, &s.search.text));
    }
    let first = options.first().map(|(id, _)| id.to_string());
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
    for (id, name) in options {
        let title = if name.is_empty() { id } else { name };
        let identifier = id.to_owned();
        list = list.child(
            button(title, move |s, tx| choose(s, kind, identifier.clone(), tx))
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
        button("Stop run", move |s, _| {
            s.reply(format!("runs/{id}/abort"), Value::Null)
        })
        .key("stop")
        .radius(16.)
        .fill(c(INK))
        .child(el().size(13., 13.).radius(3.).fill(c(BG)))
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
    col()
        .key("composer")
        .w(width)
        .gap(4.)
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

fn keys(s: &mut State, ev: &KeyEvent, tx: &mut Tx) -> bool {
    if ev.is_command('k') {
        s.show(Some(Menu::Sessions), tx);
    } else if ev.is_command('n') {
        s.open(String::new(), tx);
    } else if ev.is_command('b') {
        s.sidebar = !s.sidebar;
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
            row()
                .gap(8.)
                .child(
                    action("Allow once", move |s, _| {
                        s.reply(path.clone(), json!({"response":"once"}))
                    })
                    .key("allow"),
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
    if !part["input"].is_null() {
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
    if details.is_empty() {
        part.to_string()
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
                    "tool" | "tool_call" | "tool_result" => {
                        let key = format!("tool-{i}-{j}");
                        let expanded = s.expanded.contains(&key);
                        let title = format!(
                            "{}  {}  {}",
                            if expanded { "−" } else { "+" },
                            string(part, "name"),
                            string(part, "state")
                        );
                        let item_key = key.clone();
                        list = list.child(
                            button(&title, move |s, _| {
                                if !s.expanded.remove(&key) {
                                    s.expanded.insert(key.clone());
                                }
                            })
                            .key(item_key)
                            .child(label(title, 13., MUTED).truncate()),
                        );
                        if expanded {
                            list = list.child(
                                text(tool_details(part))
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
        }
    } else {
        list = list.child(label("Loading session…", 14., MUTED));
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
    let (w, h) = cx.window_size();
    let narrow = w < 768.;
    let side = if narrow { s.drawer } else { s.sidebar };
    let mut root = row().w_full().h_full().fill(c(BG)).on_key_preview(keys);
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
    if let Some(session) = &s.current {
        header = header
            .child(
                label(string(&session.detail, "title").to_owned(), 14., INK)
                    .grow(1.)
                    .shrink()
                    .truncate(),
            )
            .child(
                button("New session", |s, tx| s.open(String::new(), tx))
                    .child(icon(&PLUS, 18.).color(c(MUTED))),
            );
    }
    main = main.child(header);
    if let Some(kind) = s.menu {
        return root.child(main.child(col().grow(1.).center().child(menu(s, kind, width, h))));
    }
    let home = s.id.is_empty();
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
                    text("Wingman")
                        .font(TextStyle::new(32., 580.))
                        .color(c(INK)),
                ),
        );
    } else {
        main = main.child(transcript(s, width));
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
    if home {
        main = main.child(el().key("after").grow(1.25));
    }
    root.child(main)
}
