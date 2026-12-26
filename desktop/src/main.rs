mod client;
mod drafts;
mod state;
mod view;

use rune::AppSpec;
use state::State;

fn main() -> anyhow::Result<()> {
    let runtime = tokio::runtime::Builder::new_multi_thread()
        .worker_threads(2)
        .enable_all()
        .build()?;
    let _guard = runtime.enter();
    rune::run(AppSpec {
        setup: Some(State::setup),
        poll: Some(State::poll),
        min_size: Some((400., 420.)),
        ..AppSpec::new("Wingman", (1160., 780.), State::new, view::view)
    });
    Ok(())
}
