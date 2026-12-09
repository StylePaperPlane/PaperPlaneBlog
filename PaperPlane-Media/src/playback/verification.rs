use super::PlaybackError;
use futures_util::StreamExt;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use uuid::Uuid;

#[derive(Debug, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct VerifyChallenge {
    pub challenge_id: Uuid,
    pub token: String,
}
#[derive(Clone)]
pub struct ChallengeVerifier {
    client: reqwest::Client,
    secret: String,
    hostname: String,
}
#[derive(Deserialize)]
struct SiteVerification {
    success: bool,
    hostname: Option<String>,
    action: Option<String>,
    cdata: Option<String>,
    #[serde(default, rename = "error-codes")]
    errors: Vec<String>,
}
impl ChallengeVerifier {
    pub fn new(secret: String, hostname: String) -> anyhow::Result<Self> {
        Ok(Self {
            client: reqwest::Client::builder()
                .timeout(std::time::Duration::from_secs(5))
                .build()?,
            secret,
            hostname,
        })
    }
    pub async fn verify(&self, request: &VerifyChallenge) -> Result<(), PlaybackError> {
        if request.token.is_empty() || request.token.len() > 2048 {
            return Err(PlaybackError::InvalidChallenge);
        }
        if self.secret.is_empty() || self.hostname.is_empty() {
            return Err(PlaybackError::VerificationUnavailable);
        }
        #[derive(Serialize)]
        struct Request<'a> {
            secret: &'a str,
            response: &'a str,
            idempotency_key: Uuid,
        }
        let response = self
            .client
            .post("https://challenges.cloudflare.com/turnstile/v0/siteverify")
            .json(&Request {
                secret: &self.secret,
                response: &request.token,
                idempotency_key: Uuid::from_slice(
                    &Sha256::digest(format!("{}:{}", request.challenge_id, request.token))[..16],
                )
                .expect("hash length"),
            })
            .send()
            .await
            .map_err(|_| PlaybackError::VerificationUnavailable)?;
        if !response.status().is_success()
            || response.content_length().is_some_and(|size| size > 16_384)
        {
            return Err(PlaybackError::VerificationUnavailable);
        }
        let mut stream = response.bytes_stream();
        let mut bytes = Vec::new();
        while let Some(chunk) = stream.next().await {
            let chunk = chunk.map_err(|_| PlaybackError::VerificationUnavailable)?;
            if bytes.len() + chunk.len() > 16_384 {
                return Err(PlaybackError::VerificationUnavailable);
            }
            bytes.extend_from_slice(&chunk);
        }
        let verified: SiteVerification =
            serde_json::from_slice(&bytes).map_err(|_| PlaybackError::VerificationUnavailable)?;
        if verified.errors.iter().any(|e| {
            matches!(
                e.as_str(),
                "internal-error" | "invalid-input-secret" | "missing-input-secret"
            )
        }) {
            return Err(PlaybackError::VerificationUnavailable);
        }
        if verified.accepts(&self.hostname, request.challenge_id) {
            Ok(())
        } else {
            Err(PlaybackError::InvalidChallenge)
        }
    }
}

impl SiteVerification {
    fn accepts(&self, hostname: &str, id: Uuid) -> bool {
        self.success
            && self.hostname.as_deref() == Some(hostname)
            && self.action.as_deref() == Some("media_playback")
            && self.cdata.as_deref() == Some(&id.to_string())
    }
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn provider_claims_bind_hostname_action_and_challenge() {
        let id = Uuid::new_v4();
        let mut value = SiteVerification {
            success: true,
            hostname: Some("blog.example".into()),
            action: Some("media_playback".into()),
            cdata: Some(id.to_string()),
            errors: vec![],
        };
        assert!(value.accepts("blog.example", id));
        assert!(!value.accepts("other.example", id));
        assert!(!value.accepts("blog.example", Uuid::new_v4()));
        value.action = Some("admin_login".into());
        assert!(!value.accepts("blog.example", id));
        value.action = Some("media_playback".into());
        value.success = false;
        assert!(!value.accepts("blog.example", id));
    }
}
