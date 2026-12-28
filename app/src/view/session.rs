use super::*;

fn mono(value: String, color: u32) -> El {
    text(value)
        .font(TextStyle::new(12.5, 400.).mono())
        .color(c(color))
        .w_full()
        .wrap()
        .selectable(true)
}

fn hint(value: impl Into<String>) -> El {
    label(value, 13., MUTED).w_full().wrap().selectable(true)
}

fn copy(title: &str, value: String) -> El {
    button(title, move |_, tx| tx.copy(value.clone())).child(label(title.to_owned(), 13., ACCENT))
}

fn raw(value: &Value) -> El {
    let json = serde_json::to_string_pretty(value).unwrap_or_default();
    col()
        .w_full()
        .gap(6.)
        .child(copy("Copy JSON", json.clone()))
        .child(mono(json, INK).padding(10.).radius(8.).fill(c(BG)))
}

pub(super) fn toggle(key: String, title: String, open: bool) -> El {
    let id = key.clone();
    button(&title, move |s, _| {
        if !s.expanded.remove(&key) {
            s.expanded.insert(key.clone());
        }
    })
    .key(id)
    .h(26.)
    .px(2.)
    .child(label(title, 13., MUTED).shrink().truncate())
    .child(icon(if open { &DOWN } else { &chrome::NEXT }, 13.).color(c(MUTED)))
}

pub(super) fn reasoning(s: &State, key: String, value: &str) -> El {
    let open = s.expanded.contains(&key);
    let title = if key == "thinking" {
        "Thinking…".to_owned()
    } else {
        format!(
            "Reasoning  ·  {}",
            value
                .lines()
                .next()
                .unwrap_or_default()
                .trim_matches('*')
                .chars()
                .take(86)
                .collect::<String>()
        )
    };
    let mut block = col().w_full().child(toggle(key.clone(), title, open));
    if open {
        let body = if value.starts_with("**") {
            value.split_once('\n').map_or(value, |(_, body)| body)
        } else {
            value
        };
        block = block.child(
            markdown(body, format!("body-{key}"), key == "thinking")
                .px(12.)
                .py(6.),
        );
    }
    block
}

pub(super) fn tool_title(part: &Value) -> String {
    let input = &part["input"];
    let target = [
        "filePath",
        "path",
        "file_path",
        "command",
        "pattern",
        "query",
        "url",
    ]
    .into_iter()
    .map(|k| string(input, k))
    .find(|v| !v.is_empty())
    .unwrap_or_default();
    let files = items(&part["metadata"]["files"]);
    let target = if files.is_empty() {
        target.chars().take(90).collect()
    } else if files.len() == 1 {
        string(&files[0], "relativePath").to_owned()
    } else {
        format!("{} files", files.len())
    };
    let name = string(part, "name");
    let verb = match name {
        "apply_patch" | "edit" | "write" if part["state"] == "completed" => "Edited",
        "read" => "Read",
        "bash" | "shell" if part["state"] == "completed" => "Ran",
        "grep" | "search" => "Search",
        "" => "Tool",
        other => other,
    };
    let status = if failed(part) {
        " · Failed"
    } else if part["state"] == "running" {
        "…"
    } else {
        ""
    };
    format!("{verb} {target}{status}")
}

pub(super) fn failed(part: &Value) -> bool {
    part["state"] == "failed" || part["is_error"] == true || !string(part, "error").is_empty()
}

fn count(v: &Value, key: &str) -> u64 {
    v[key].as_u64().unwrap_or_default()
}

pub(super) fn diff(file: &Value) -> El {
    let path = string(file, "relativePath");
    let patch = string(file, "patch");
    let mut block = col().w_full().fill(c(BG)).radius(8.).padding(8.).child(
        row()
            .w_full()
            .center_y()
            .gap(6.)
            .pb(8.)
            .child(
                label(path.to_owned(), 13., INK)
                    .grow(1.)
                    .shrink()
                    .wrap()
                    .selectable(true),
            )
            .child(label(
                format!("+{}", count(file, "additions")),
                12.,
                0x90cead,
            ))
            .child(label(
                format!("−{}", count(file, "deletions")),
                12.,
                0xffad99,
            )),
    );
    let mut hunk = false;
    for line in patch.lines() {
        let (fg, bg) = if line.starts_with("@@") {
            hunk = true;
            (ACCENT, 0x223049)
        } else if hunk && line.starts_with('+') {
            (0xaff0c4, 0x20382b)
        } else if hunk && line.starts_with('-') {
            (0xffb5a7, 0x412824)
        } else {
            (MUTED, BG)
        };
        block = block.child(mono(line.into(), fg).fill(c(bg)).px(4.).py(2.));
    }
    block.child(copy("Copy patch", patch.to_owned()))
}

pub(super) fn queue(s: &State, width: f32) -> Option<El> {
    let current = s.current.as_ref()?;
    let queued: Vec<_> = current
        .runs
        .iter()
        .filter(|r| r.status == "queued")
        .collect();
    if queued.is_empty() {
        return None;
    }
    let mut list = col()
        .key("queued")
        .w(width)
        .max_h(116.)
        .scroll(ScrollSpec::default())
        .gap(3.)
        .pb(6.);
    for run in queued {
        let id = run.id.clone();
        let message = if run.message.is_empty() {
            &run.action
        } else {
            &run.message
        };
        let model = string(&run.agent, "model_ref");
        let agent = string(&run.agent, "name");
        list = list.child(
            row()
                .w_full()
                .center_y()
                .gap(6.)
                .fill(c(PANEL))
                .radius(8.)
                .px(10.)
                .child(
                    label(format!("Queued  ·  {agent}  {model}"), 12., ACCENT)
                        .max_w(width * 0.38)
                        .truncate(),
                )
                .child(
                    label(message.clone(), 13., INK)
                        .grow(1.)
                        .shrink()
                        .truncate(),
                )
                .child(
                    button("Cancel queued message", move |s, _| {
                        s.reply(format!("runs/{id}/abort"), Value::Null)
                    })
                    .key(format!("cancel-{}", run.id))
                    .disabled(s.busy)
                    .child(label("Cancel", 12., MUTED)),
                ),
        );
    }
    Some(list)
}

fn metric(name: &str, value: impl Into<String>) -> El {
    row()
        .w_full()
        .center_y()
        .gap(10.)
        .child(label(name.to_owned(), 13., MUTED).grow(1.))
        .child(label(value, 13., INK).shrink().wrap().selectable(true))
}

fn usage(call: &Value) -> El {
    let mut box_ = col()
        .w_full()
        .padding(12.)
        .radius(10.)
        .fill(c(CARD))
        .gap(8.);
    let context = count(call, "context_tokens");
    let window = count(call, "context_window");
    if window > 0 {
        let percent = context as f32 / window as f32 * 100.;
        box_ = box_
            .child(metric("Context", format!("{percent:.1}%")))
            .child(
                row()
                    .w_full()
                    .h(4.)
                    .radius(2.)
                    .fill(c(EDGE))
                    .child(
                        el().h_full()
                            .radius(2.)
                            .grow(percent.min(100.))
                            .fill(c(ACCENT)),
                    )
                    .child(el().grow((100. - percent).max(0.))),
            )
            .child(hint(format!("{context} of {window} tokens")));
    } else if context > 0 {
        box_ = box_.child(metric("Context", context.to_string()));
    }
    for (title, key) in [
        ("Input", "input_tokens"),
        ("Cached input", "cached_input_tokens"),
        ("Cache writes", "cache_write_tokens"),
        ("Output", "output_tokens"),
        ("Reasoning", "reasoning_tokens"),
        ("Total tokens", "total_tokens"),
    ] {
        if call[key].is_number() {
            box_ = box_.child(metric(title, count(call, key).to_string()));
        }
    }
    if let Some(cost) = call["cost"].as_f64() {
        box_ = box_.child(metric("Cost", format!("${cost:.5}")));
    }
    box_
}

fn overview(mut list: El, s: &State, detail: &Value) -> El {
    let call = &detail["latest_model_call"];
    if call.is_object() {
        list = list
            .child(label("Latest model call", 15., INK))
            .child(hint(string(call, "model_ref").to_owned()))
            .child(usage(call));
    }
    for (name, panel) in [
        ("Model calls", Panel::Calls),
        ("Tool activity", Panel::Tools),
        ("Review changes", Panel::Changes),
        ("Raw messages", Panel::Messages),
        ("Edit session", Panel::Edit),
    ] {
        list = list.child(
            button(name, move |s, _| s.inspect(panel, ""))
                .key(name)
                .w_full()
                .fill(c(CARD))
                .child(label(name, 14., INK).grow(1.))
                .child(icon(&chrome::NEXT, 14.).color(c(MUTED))),
        );
    }
    let entry = |title: &'static str, value: String| {
        row()
            .w_full()
            .gap(4.)
            .center_y()
            .child(
                label(value.clone(), 13., MUTED)
                    .shrink()
                    .grow(1.)
                    .truncate()
                    .help(value.clone()),
            )
            .child(chrome::icon_button(title, &chrome::COPY, move |_, tx| {
                tx.copy(value.clone())
            }))
    };
    list = list.child(entry("Copy session ID", s.id.clone()));
    if !s.directory().is_empty() {
        list = list.child(entry("Copy path", s.directory()));
    }
    for notice in items(&detail["notices"]) {
        let data = &notice["data"];
        let text = match string(notice, "type") {
            "session.model.switched" => format!("Model → {}", string(data, "model_ref")),
            "session.agent.switched" => format!("Agent → {}", string(data, "name")),
            _ => continue,
        };
        list = list.child(hint(text));
    }
    list
}

fn edit(mut list: El, s: &State) -> El {
    let f = &s.inspector;
    let field = |title: &'static str, v: &TextEdit| {
        text_input(v, TextStyle::new(14., 400.))
            .key(title)
            .label(title)
            .w_full()
            .min_h(42.)
            .wrap()
            .padding(10.)
            .radius(8.)
            .fill(c(CARD))
            .color(c(INK))
    };
    list = list
        .child(hint("Title"))
        .child(field("session-title", &f.title).on_edit(|s: &mut State| &mut s.inspector.title))
        .child(hint("Working directory"))
        .child(
            field("session-directory", &f.directory)
                .on_edit(|s: &mut State| &mut s.inspector.directory),
        )
        .child(action("Save changes", |s, _| s.edit_session(false)).key("save-session"));
    if f.confirm {
        list = list
            .child(hint("Delete this session and its history permanently?"))
            .child(
                row()
                    .gap(8.)
                    .child(action("Cancel", |s, _| s.inspector.confirm = false))
                    .child(
                        action("Delete permanently", |s, _| s.edit_session(true))
                            .key("confirm-delete"),
                    ),
            );
    } else {
        list = list.child(
            button("Delete session", |s, _| s.inspector.confirm = true)
                .key("delete-session")
                .child(label("Delete session", 13., 0xffad99)),
        );
    }
    list.disabled(s.busy)
}

pub(super) fn panel(s: &State, width: f32) -> El {
    let f = &s.inspector;
    let Some(current) = &s.current else {
        return col();
    };
    let title = match f.panel {
        Panel::Overview => "Session context",
        Panel::Calls => "Model calls",
        Panel::Input => "Recorded input",
        Panel::Changes => "Changes",
        Panel::Messages => "Raw messages",
        Panel::Edit => "Edit session",
        Panel::Tools => "Tool activity",
    };
    let mut bar = row().w_full().center_y().gap(6.);
    if f.panel != Panel::Overview {
        bar = bar.child(
            button("Back", |s, _| {
                s.inspect(
                    if s.inspector.panel == Panel::Input {
                        Panel::Calls
                    } else {
                        Panel::Overview
                    },
                    "",
                )
            })
            .key("panel-back")
            .child(icon(&chrome::BACK, 16.).color(c(MUTED))),
        );
    }
    bar = bar.child(label(title, 16., INK).grow(1.)).child(
        chrome::icon_button("Close", &chrome::CLOSE, |s, _| s.inspector.close())
            .key("panel-close")
            .disabled(s.busy),
    );
    let mut list = col()
        .key(format!("panel-{}", f.generation))
        .w_full()
        .grow(1.)
        .min_h(0.)
        .shrink()
        .scroll(ScrollSpec::default())
        .gap(10.)
        .pb(20.);
    if !f.error.is_empty() {
        list = list.child(label(f.error.clone(), 13., 0xffad99).w_full().wrap());
    }
    if f.loading && f.data.is_null() {
        list = list.child(hint("Loading…"));
    } else {
        match f.panel {
            Panel::Overview => list = overview(list, s, &current.detail),
            Panel::Edit => list = edit(list, s),
            Panel::Messages => list = list.child(raw(&current.detail["history"])),
            Panel::Input => {
                list = list.child(if f.data["input"].is_null() {
                    hint("No recorded input.")
                } else {
                    raw(&f.data["input"])
                })
            }
            Panel::Changes => {
                let mut found = false;
                for message in items(&current.detail["history"]).iter().rev() {
                    for part in items(&message["content"]) {
                        for file in items(&part["metadata"]["files"]) {
                            found = true;
                            list = list.child(diff(file));
                        }
                    }
                }
                if !found {
                    list = list.child(hint("No file patches recorded in this session."));
                }
            }
            Panel::Calls | Panel::Tools => {
                let calls = f.panel == Panel::Calls;
                if items(&f.data).is_empty() && f.error.is_empty() {
                    list = list.child(hint("No activity recorded."));
                }
                for row in items(&f.data).iter().rev() {
                    let id = string(row, "id").to_owned();
                    let name = if calls {
                        string(row, "model_ref")
                    } else {
                        row["tool"].as_str().unwrap_or(string(row, "name"))
                    };
                    list = list.child(
                        label(format!("{name}  ·  {}", string(row, "status")), 14., INK)
                            .w_full()
                            .wrap(),
                    );
                    if calls {
                        list = list.child(usage(row)).child(
                            action("View input", move |s, _| s.inspect(Panel::Input, &id))
                                .key(format!("input-{}", string(row, "id"))),
                        );
                    }
                    let key = format!("record-{}", string(row, "id"));
                    let open = s.expanded.contains(&key);
                    list = list.child(toggle(key, "Details".into(), open));
                    if open {
                        list = list.child(raw(row));
                    }
                }
            }
        }
    }
    col()
        .w(width)
        .grow(1.)
        .shrink()
        .min_h(0.)
        .gap(12.)
        .child(bar)
        .child(list)
}
