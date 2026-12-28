use super::*;
use rune::{ChromeInsets, Cursor, Drag, Phase};

pub(super) static BACK: Icon = glyph(
    "back",
    r#"<path d="M15 5l-7 7 7 7" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" fill="none"/>"#,
);
pub(super) static NEXT: Icon = glyph(
    "next",
    r#"<path d="M9 5l7 7-7 7" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" fill="none"/>"#,
);
pub(super) static CLOSE: Icon = glyph(
    "dismiss",
    r#"<path d="M6 6l12 12M6 18L18 6" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/>"#,
);
pub(super) static COPY: Icon = glyph(
    "copy",
    r#"<path d="M8 8h12v13H8zM4 16V3h12" stroke="currentColor" stroke-width="1.6" fill="none" stroke-linejoin="round"/>"#,
);
pub(super) static SETTINGS: Icon = glyph(
    "settings",
    r#"<path d="M3 7h4m5 0h9M3 17h9m5 0h4" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/><circle cx="9" cy="7" r="2.5" fill="none" stroke="currentColor" stroke-width="1.7"/><circle cx="15" cy="17" r="2.5" fill="none" stroke="currentColor" stroke-width="1.7"/>"#,
);
static INSPECT: Icon = glyph(
    "inspect",
    r#"<rect x="3" y="4" width="18" height="16" rx="2" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M15 4v16" stroke="currentColor" stroke-width="1.7"/>"#,
);
static MORE: Icon = glyph(
    "more",
    r#"<g fill="currentColor"><circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/></g>"#,
);

pub(super) fn logo(size: f32) -> El {
    thread_local! {
        static LOGO:rune::Pixels={
            let img=rune::image::png_rgba8(include_bytes!("../../web/public/icon-192.png")).expect("Wingman icon");
            rune::Pixels::from_rgba(img.width(),img.height(),img.into_raw())
        };
    }
    LOGO.with(|pixels| el().size(size, size).pixels(pixels))
}

pub(super) fn icon_button(
    title: &'static str,
    glyph: &'static Icon,
    press: impl Fn(&mut State, &mut Tx) + 'static,
) -> El {
    button(title, press)
        .help(title)
        .px(7.)
        .child(icon(glyph, 18.).color(c(INK).alpha(0.84)))
}

pub(super) fn bar(s: &State, w: f32, insets: ChromeInsets, narrow: bool) -> El {
    let available = w - insets.leading - insets.trailing;
    let mut bar = row()
        .key("header")
        .w_full()
        .h(BAR_HEIGHT)
        .center_y()
        .pl(insets.leading + 8.)
        .pr(insets.trailing + 8.)
        .gap(2.)
        .fill(c(PANEL))
        .window_drag()
        .child(toggle(narrow));
    if s.settings.visible {
        return settings::header(s, bar);
    }
    if available > 390. {
        bar = bar
            .child(
                icon_button("Back", &BACK, |s, tx| s.navigate(false, tx))
                    .key("back")
                    .disabled(s.busy || s.back.is_empty())
                    .opacity(if s.back.is_empty() { 0.35 } else { 1. }),
            )
            .child(
                icon_button("Forward", &NEXT, |s, tx| s.navigate(true, tx))
                    .key("forward")
                    .disabled(s.busy || s.forward.is_empty())
                    .opacity(if s.forward.is_empty() { 0.35 } else { 1. }),
            );
    }
    let title = s
        .current
        .as_ref()
        .map(|v| string(&v.detail, "title"))
        .filter(|t| !t.is_empty())
        .unwrap_or(if s.id.is_empty() {
            "New session"
        } else {
            "Untitled"
        });
    bar = bar.child(
        text(title.to_owned())
            .font(TextStyle::new(14., 520.))
            .color(c(INK))
            .px(8.)
            .shrink()
            .min_w(0.)
            .truncate(),
    );
    if s.current.is_some() {
        bar = bar.child(
            icon_button("Session actions", &MORE, |s, tx| {
                s.show(Some(Menu::Session), tx)
            })
            .key("session-menu")
            .disabled(s.busy),
        );
    }
    bar = bar.child(el().grow(1.).min_w(12.));
    if available > 500. {
        bar = bar.child(
            icon_button("Commands  ·  Ctrl P", &COMMAND, |s, tx| {
                s.show(Some(Menu::Commands), tx)
            })
            .key("bar-commands"),
        );
    }
    if s.current.is_some() {
        bar = bar.child(
            icon_button("Session context  ·  Ctrl I", &INSPECT, |s, _| {
                if s.inspector.visible {
                    s.inspector.close();
                } else {
                    s.inspect(Panel::Overview, "");
                }
            })
            .key("inspect")
            .disabled(s.busy)
            .fill(c(INK).alpha(if s.inspector.visible { 0.1 } else { 0. })),
        );
    }
    bar.child(
        icon_button("New session  ·  Ctrl N", &PLUS, State::new_session)
            .key("bar-new")
            .disabled(s.busy),
    )
}

pub(super) fn divider(width: f32, max: f32) -> El {
    el().key("resize-panel")
        .w(6.)
        .h_full()
        .cursor(Cursor::ResizeEw)
        .hover(c(ACCENT).alpha(0.4))
        .on_drag(
            move |s: &mut State, d: &mut Drag, tx: &mut Tx| match d.phase {
                Phase::Down => d.data = width,
                Phase::Move => {
                    s.panel_width = (d.data - d.dx).clamp(320., max);
                    tx.instant();
                }
                Phase::Up => {
                    if d.cancelled() {
                        s.panel_width = d.data;
                    }
                }
            },
        )
}
