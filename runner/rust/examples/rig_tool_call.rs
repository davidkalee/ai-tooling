//! Checks that a model on Bedrock can call a tool through Rig.
//!
//! Needs AWS credentials with Bedrock access. From `runner/rust/`:
//!
//!     AWS_REGION=us-east-1 cargo run --example rig_tool_call
//!
//! Set `MODEL_ID` to try another Bedrock model.

use std::convert::Infallible;
use std::time::{SystemTime, UNIX_EPOCH};

use rig_agent::agent::AgentBuilder;
use rig_agent::tool::{Tool, ToolContext};
use rig_bedrock::client::BedrockRuntime;
use serde::Deserialize;
use serde_json::{Value, json};

const DEFAULT_MODEL: &str = "us.anthropic.claude-sonnet-5-5";

/// Returns a value the model can't guess, so a right answer proves it called
/// the tool.
struct BuildNumber(String);

#[derive(Deserialize)]
struct NoArgs {}

impl Tool for BuildNumber {
    const NAME: &'static str = "build_number";
    type Error = Infallible;
    type Args = NoArgs;
    type Output = String;

    fn description(&self) -> String {
        "Get the current build number".to_owned()
    }

    fn parameters(&self) -> Value {
        json!({ "type": "object", "properties": {} })
    }

    async fn call(&self, _: &mut ToolContext, _: NoArgs) -> Result<String, Infallible> {
        println!("tool called");
        Ok(self.0.clone())
    }
}

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let model = std::env::var("MODEL_ID").unwrap_or_else(|_| DEFAULT_MODEL.to_owned());
    let secret = SystemTime::now()
        .duration_since(UNIX_EPOCH)?
        .subsec_nanos()
        .to_string();
    println!("model: {model}");

    let answer = AgentBuilder::new(BedrockRuntime::from_env().completion(model))
        .preamble("Answer using the tools you are given. Write numbers as plain digits.")
        .max_tokens(1024)
        .tool(BuildNumber(secret.clone()))
        .build()
        .prompt("What is the current build number?")
        .max_turns(3)
        .await?
        .output();

    println!("answer: {answer}");
    anyhow::ensure!(
        answer.contains(&secret),
        "the answer doesn't contain the tool's result, {secret}"
    );
    println!("PASS: the model called the tool and used its result");
    Ok(())
}
