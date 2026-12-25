//! Stands between the edge and the cells, and sends each request to the cell of its workspace. See README.md.

mod app;
mod config;
mod log;
mod proxy;
mod registry;
mod state;
#[cfg(test)]
mod tests;

// The allocator of musl is slow.
#[global_allocator]
static MEMORY: mimalloc::MiMalloc = mimalloc::MiMalloc;

#[tokio::main]
async fn main() {
    if let Err(error) = app::run().await {
        log::error("nextgen-gateway", &error);
        std::process::exit(1);
    }
}
