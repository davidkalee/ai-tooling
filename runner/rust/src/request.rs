//! What a caller may ask for.

use std::fmt;

use serde::{Deserialize, Serialize};

/// The body of `POST /invocations`.
#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Invocation {
    pub repo: Repo,
}

/// A GitHub repository, written `owner/name`.
///
/// The value ends up in a git command and a file path, so only the characters
/// GitHub itself allows get through.
#[derive(Clone, Debug, Deserialize, PartialEq, Eq, Serialize)]
#[serde(try_from = "String", into = "String")]
pub struct Repo {
    owner: String,
    name: String,
}

impl TryFrom<String> for Repo {
    type Error = &'static str;

    fn try_from(value: String) -> Result<Self, Self::Error> {
        const ERROR: &str = "repo must look like \"owner/name\"";

        let (owner, name) = value.split_once('/').ok_or(ERROR)?;
        let owner_ok = !owner.is_empty()
            && !owner.starts_with('-')
            && owner.chars().all(|c| c.is_ascii_alphanumeric() || c == '-');
        let name_ok = !matches!(name, "" | "." | "..")
            && !name.starts_with('-')
            && name
                .chars()
                .all(|c| c.is_ascii_alphanumeric() || matches!(c, '-' | '_' | '.'));

        if owner_ok && name_ok {
            Ok(Self {
                owner: owner.to_owned(),
                name: name.to_owned(),
            })
        } else {
            Err(ERROR)
        }
    }
}

impl From<Repo> for String {
    fn from(repo: Repo) -> Self {
        repo.to_string()
    }
}

impl fmt::Display for Repo {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}/{}", self.owner, self.name)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn accepts_github_names() {
        for value in ["octocat/hello-world", "a-b/c_d.rs", "o/.github"] {
            let repo = Repo::try_from(value.to_owned()).unwrap();
            assert_eq!(repo.to_string(), value);
        }
    }

    #[test]
    fn rejects_anything_else() {
        for value in [
            "",
            "name-only",
            "/name",
            "owner/",
            "owner/..",
            "owner/a/b",
            "owner/name;ls",
            "owner/na me",
            "--upload-pack=x/name",
            "owner/--name",
            "https://github.com/owner/name",
        ] {
            assert!(Repo::try_from(value.to_owned()).is_err(), "{value:?}");
        }
    }
}
