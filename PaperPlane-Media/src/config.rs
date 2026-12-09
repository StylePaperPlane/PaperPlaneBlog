use std::{net::SocketAddr, path::PathBuf};

use anyhow::{Context, Result};
use base64::{Engine, engine::general_purpose::STANDARD};

#[derive(Clone)]
pub struct Settings {
    pub bind: SocketAddr,
    pub database_url: String,
    pub migration_database_url: String,
    pub object_root: PathBuf,
    pub upload_root: PathBuf,
    pub public_base_url: String,
    pub allowed_origins: Vec<String>,
    pub master_key: [u8; 32],
    pub master_key_version: i32,
    pub session_hmac_key: [u8; 32],
    pub secure_cookies: bool,
    pub core_introspect_url: String,
    pub internal_service_token: String,
    pub trusted_proxy_peers: Vec<std::net::IpAddr>,
    pub turnstile_secret: String,
    pub turnstile_hostname: String,
    pub risk_rules: crate::risk::RiskRules,
}

impl Settings {
    pub fn from_env() -> Result<Self> {
        let environment = env("MEDIA_ENV", "development");
        anyhow::ensure!(
            matches!(environment.as_str(), "production" | "development"),
            "MEDIA_ENV must be production or development"
        );
        let master_key = decode_key("MEDIA_MASTER_KEY")?;
        let session_hmac_key = decode_key("MEDIA_SESSION_HMAC_KEY")?;
        let database_url = required("DATABASE_URL")?;
        let trusted_proxy_peers = env("MEDIA_TRUSTED_PROXY_PEERS", "")
            .split(',')
            .filter(|v| !v.trim().is_empty())
            .map(|v| v.trim().parse())
            .collect::<Result<Vec<_>, _>>()?;
        let turnstile_secret = env("MEDIA_TURNSTILE_SECRET", "");
        let turnstile_hostname = env("MEDIA_TURNSTILE_HOSTNAME", "");
        let risk_rules: crate::risk::RiskRules = serde_json::from_str(&env(
            "MEDIA_RISK_RULES",
            &serde_json::to_string(&crate::risk::RiskRules::default())?,
        ))?;
        risk_rules.validate()?;
        if environment == "production" {
            anyhow::ensure!(
                !trusted_proxy_peers.is_empty(),
                "production requires explicit Nginx peer addresses"
            );
            anyhow::ensure!(
                !turnstile_secret.is_empty()
                    && !turnstile_hostname.is_empty()
                    && !turnstile_secret.starts_with("1x")
                    && !turnstile_secret.starts_with("2x")
                    && !turnstile_secret.starts_with("3x"),
                "production requires real media Turnstile credentials"
            );
            anyhow::ensure!(
                master_key.iter().any(|b| *b != master_key[0])
                    && session_hmac_key.iter().any(|b| *b != session_hmac_key[0])
                    && master_key != session_hmac_key,
                "production encryption keys must be distinct random secrets"
            );
        }
        Ok(Self {
            bind: env("MEDIA_BIND", "127.0.0.1:8090")
                .parse()
                .context("MEDIA_BIND is invalid")?,
            migration_database_url: std::env::var("MIGRATION_DATABASE_URL")
                .unwrap_or_else(|_| database_url.clone()),
            database_url,
            trusted_proxy_peers,
            turnstile_secret,
            turnstile_hostname,
            risk_rules,
            object_root: env("MEDIA_OBJECT_ROOT", "data/objects").into(),
            upload_root: env("MEDIA_UPLOAD_ROOT", "data/tmp").into(),
            public_base_url: env("MEDIA_PUBLIC_BASE_URL", "http://localhost:8090"),
            allowed_origins: env(
                "MEDIA_ALLOWED_ORIGINS",
                "https://blog.paperplane.codes,http://localhost:5173,http://127.0.0.1:5173",
            )
            .split(',')
            .map(str::trim)
            .filter(|value| !value.is_empty())
            .map(ToOwned::to_owned)
            .collect(),
            master_key,
            master_key_version: env("MEDIA_MASTER_KEY_VERSION", "1")
                .parse()
                .context("MEDIA_MASTER_KEY_VERSION is invalid")?,
            session_hmac_key,
            secure_cookies: environment == "production",
            core_introspect_url: env(
                "CORE_INTROSPECT_URL",
                "http://paperplane_backend:8080/api/internal/auth/introspect",
            ),
            internal_service_token: required("PAPERPLANE_INTERNAL_SERVICE_TOKEN")?,
        })
    }
}

fn required(name: &str) -> Result<String> {
    std::env::var(name).with_context(|| format!("{name} is required"))
}

fn env(name: &str, default: &str) -> String {
    std::env::var(name).unwrap_or_else(|_| default.to_owned())
}

fn decode_key(name: &str) -> Result<[u8; 32]> {
    let encoded = required(name)?;
    let bytes = STANDARD
        .decode(encoded)
        .with_context(|| format!("{name} must be base64"))?;
    bytes
        .try_into()
        .map_err(|_| anyhow::anyhow!("{name} must decode to exactly 32 bytes"))
}
