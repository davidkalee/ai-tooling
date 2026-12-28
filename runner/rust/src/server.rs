//! The two endpoints AgentCore Runtime calls: `POST /invocations` to start work
//! and `GET /ping` to ask how the container is doing.
//!
//! A synchronous AgentCore request times out after 15 minutes, so an invocation
//! replies as soon as the job starts. `/ping` then reports `HealthyBusy`, which
//! keeps the session alive until the job ends.

use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;

use axum::extract::State;
use axum::http::StatusCode;
use axum::routing::{get, post};
use axum::{Json, Router};
use serde_json::{Value, json};
use tokio::sync::Semaphore;

use crate::agent;
use crate::request::{Invocation, Repo};

type Job = Arc<dyn Fn(Repo) -> Pin<Box<dyn Future<Output = ()> + Send>> + Send + Sync>;

#[derive(Clone)]
struct App {
    /// One permit: AgentCore gives each session its own container, and a
    /// session runs one job at a time.
    slot: Arc<Semaphore>,
    job: Job,
}

pub fn router() -> Router {
    router_with(agent::run)
}

fn router_with<F, Fut>(job: F) -> Router
where
    F: Fn(Repo) -> Fut + Send + Sync + 'static,
    Fut: Future<Output = ()> + Send + 'static,
{
    let app = App {
        slot: Arc::new(Semaphore::new(1)),
        job: Arc::new(move |repo| Box::pin(job(repo))),
    };
    Router::new()
        .route("/ping", get(ping))
        .route("/invocations", post(invoke))
        .with_state(app)
}

async fn ping(State(app): State<App>) -> Json<Value> {
    let busy = app.slot.available_permits() == 0;
    Json(json!({ "status": if busy { "HealthyBusy" } else { "Healthy" } }))
}

async fn invoke(
    State(app): State<App>,
    Json(invocation): Json<Invocation>,
) -> (StatusCode, Json<Value>) {
    let Ok(permit) = app.slot.try_acquire_owned() else {
        return (
            StatusCode::CONFLICT,
            Json(json!({ "error": "a job is already running in this session" })),
        );
    };

    let repo = invocation.repo;
    tracing::info!(%repo, "job started");
    let job = (app.job)(repo.clone());
    tokio::spawn(async move {
        // Dropped when the job ends, even if it panics, which frees the slot.
        let _permit = permit;
        job.await;
        tracing::info!("job finished");
    });

    (
        StatusCode::OK,
        Json(json!({ "status": "started", "repo": repo })),
    )
}

#[cfg(test)]
mod tests {
    use std::time::Duration;

    use axum::body::{Body, to_bytes};
    use axum::http::Request;
    use tokio::sync::Notify;
    use tower::ServiceExt;

    use super::*;

    async fn send(router: &Router, request: Request<Body>) -> (StatusCode, Vec<u8>) {
        let response = router.clone().oneshot(request).await.unwrap();
        let status = response.status();
        let body = to_bytes(response.into_body(), usize::MAX).await.unwrap();
        (status, body.to_vec())
    }

    async fn ping_status(router: &Router) -> String {
        let request = Request::get("/ping").body(Body::empty()).unwrap();
        let (status, body) = send(router, request).await;
        assert_eq!(status, StatusCode::OK);
        let body: Value = serde_json::from_slice(&body).unwrap();
        body["status"].as_str().unwrap().to_owned()
    }

    async fn post(router: &Router, body: &str) -> StatusCode {
        let request = Request::post("/invocations")
            .header("content-type", "application/json")
            .body(Body::from(body.to_owned()))
            .unwrap();
        send(router, request).await.0
    }

    async fn wait_until_healthy(router: &Router) {
        tokio::time::timeout(Duration::from_secs(5), async {
            while ping_status(router).await != "Healthy" {
                tokio::task::yield_now().await;
            }
        })
        .await
        .expect("the job should have freed its slot");
    }

    #[tokio::test]
    async fn reports_busy_only_while_a_job_runs() {
        let finish = Arc::new(Notify::new());
        let router = router_with({
            let finish = finish.clone();
            move |_| {
                let finish = finish.clone();
                async move { finish.notified().await }
            }
        });
        let body = r#"{"repo": "octocat/hello-world"}"#;

        assert_eq!(ping_status(&router).await, "Healthy");
        assert_eq!(post(&router, body).await, StatusCode::OK);
        assert_eq!(ping_status(&router).await, "HealthyBusy");
        assert_eq!(post(&router, body).await, StatusCode::CONFLICT);

        finish.notify_one();
        wait_until_healthy(&router).await;
        assert_eq!(post(&router, body).await, StatusCode::OK);
    }

    #[tokio::test]
    async fn a_panicking_job_frees_the_slot() {
        let router = router_with(|_| async { panic!("job failed (expected in this test)") });

        assert_eq!(post(&router, r#"{"repo": "o/n"}"#).await, StatusCode::OK);
        wait_until_healthy(&router).await;
    }

    #[tokio::test]
    async fn rejects_bad_requests_without_starting_a_job() {
        let router = router_with(|_| async { panic!("must not run") });

        for body in [
            "not json",
            "{}",
            r#"{"repo": "../etc"}"#,
            r#"{"repo": "o/n", "extra": 1}"#,
        ] {
            assert!(post(&router, body).await.is_client_error(), "{body}");
        }
        assert_eq!(ping_status(&router).await, "Healthy");
    }
}
