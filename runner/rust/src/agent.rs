//! Runs a skill. A placeholder for now: cloning the repo, the agent loop, and
//! sending the email come next.

use crate::request::Repo;

pub async fn run(repo: Repo) {
    tracing::warn!(%repo, "agent not implemented yet; nothing was run");
}
