mod client;
mod drafts;
mod state;
mod view;
#[cfg(target_arch = "wasm32")]
#[path = "../web/mod.rs"]
mod web;

#[cfg(not(target_arch = "wasm32"))]
mod runtime {
    pub use tokio::{spawn, time::sleep};
    pub type Task = tokio::task::JoinHandle<()>;
}
#[cfg(target_arch = "wasm32")]
use web as runtime;

use rune::AppSpec;
use state::State;

#[cfg_attr(target_arch = "wasm32", wasm_bindgen::prelude::wasm_bindgen(start))]
pub fn run() {
    let app = rune::App::new(AppSpec {
        setup: Some(State::setup),
        poll: Some(State::poll),
        min_size: Some((400., 420.)),
        ..AppSpec::new("Wingman", (1160., 780.), State::new, view::view)
    })
    .on_visibility(State::visibility);
    #[cfg(not(target_arch = "wasm32"))]
    let app = app.titlebar(rune::Titlebar::new(view::BAR_HEIGHT).own_frame(true));
    #[cfg(target_arch = "wasm32")]
    let app = app.on_url_change(State::route);
    app.run();
}
