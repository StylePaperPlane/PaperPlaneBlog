use crate::{
    crypto::{DeviceJwk, KeyVault, ProtectedKey},
    media_format::{MediaManifest, derive_segment_key},
    persistence::{
        MediaRepository,
        playback::{Operation, PlaybackRepository},
    },
    risk::{RiskDecision, RiskRules},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use hmac::{Hmac, Mac};
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use uuid::Uuid;

#[derive(Clone)]
pub struct PlaybackService {
    store: PlaybackRepository,
    vault: KeyVault,
    hmac_key: [u8; 32],
}
#[derive(Debug, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct CreateSession {
    pub fingerprint_sha256: String,
    pub fingerprint_version: u16,
    pub device_public_key: DeviceJwk,
}
#[derive(Debug, Serialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct SessionCreated {
    pub session_id: Uuid,
    pub expires_at: i64,
    pub decision: RiskDecision,
    #[serde(skip)]
    pub cookie_token: String,
}
#[derive(Debug, Clone, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct PlaybackLease {
    pub lease_id: Uuid,
    pub asset_id: Uuid,
    pub asset_version: Uuid,
    pub expires_at: i64,
    pub server_time: i64,
    pub anchor_ms: u64,
    pub manifest: MediaManifest,
}
#[derive(Debug, Serialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct WrappedSegmentKey {
    pub index: u32,
    pub wrapped_key: String,
}
#[derive(Debug, Serialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct SegmentKeyGrant {
    pub lease_id: Uuid,
    pub asset_version: Uuid,
    pub expires_at: i64,
    pub server_time: i64,
    pub keys: Vec<WrappedSegmentKey>,
}

impl PlaybackService {
    pub fn new(
        repository: MediaRepository,
        vault: KeyVault,
        hmac_key: [u8; 32],
        rules: RiskRules,
    ) -> Self {
        Self {
            store: PlaybackRepository::new(repository.pool().clone(), rules),
            vault,
            hmac_key,
        }
    }
    pub fn store(&self) -> &PlaybackRepository {
        &self.store
    }
    pub async fn verify_challenge(
        &self,
        verifier: &super::ChallengeVerifier,
        token: &str,
        fingerprint: &str,
        request: &super::VerifyChallenge,
    ) -> Result<(), PlaybackError> {
        let (hash, fingerprint) = self.credentials(token, fingerprint)?;
        let result = match self
            .store
            .challenge_context(&hash, &fingerprint, request.challenge_id)
            .await
        {
            Ok(()) => verifier.verify(request).await,
            Err(PlaybackError::InvalidChallenge) => Err(PlaybackError::InvalidChallenge),
            Err(error) => return Err(error),
        };
        if matches!(result, Err(PlaybackError::VerificationUnavailable)) {
            return result;
        }
        self.store
            .record_verification_attempt(&hash, &fingerprint)
            .await?;
        result?;
        self.store
            .consume_challenge(&hash, &fingerprint, request.challenge_id)
            .await
    }
    pub fn hash(&self, value: &[u8]) -> Vec<u8> {
        let mut mac = Hmac::<Sha256>::new_from_slice(&self.hmac_key).expect("HMAC key");
        mac.update(value);
        mac.finalize().into_bytes().to_vec()
    }
    pub async fn create_session(
        &self,
        request: CreateSession,
        ip: &str,
    ) -> Result<SessionCreated, PlaybackError> {
        if request.fingerprint_version != 1 {
            return Err(PlaybackError::InvalidRequest);
        }
        let fingerprint = decode_fingerprint(&request.fingerprint_sha256)?;
        KeyVault::wrap_for_device(
            &request.device_public_key,
            &crate::crypto::AssetKey::from_bytes([0; 32]),
        )?;
        if request.device_public_key.e != "AQAB" {
            return Err(PlaybackError::InvalidRequest);
        }
        self.store
            .create_session(
                request.device_public_key,
                self.hash(&fingerprint),
                self.hash(ip.as_bytes()),
            )
            .await
    }
    pub async fn operate(
        &self,
        token: &str,
        fingerprint: &str,
        operation: Operation,
    ) -> Result<PlaybackLease, PlaybackError> {
        let (session_hash, fingerprint) = self.credentials(token, fingerprint)?;
        Ok(self
            .store
            .operate(&session_hash, &fingerprint, operation)
            .await?
            .lease)
    }
    pub async fn keys(
        &self,
        token: &str,
        fingerprint: &str,
        id: Uuid,
        start: u32,
        count: u32,
    ) -> Result<SegmentKeyGrant, PlaybackError> {
        let (session_hash, fingerprint) = self.credentials(token, fingerprint)?;
        let issued = self
            .store
            .operate(
                &session_hash,
                &fingerprint,
                Operation::Grant(id, start, count),
            )
            .await?;
        let root = self.vault.reveal(
            issued.lease.asset_id,
            &ProtectedKey {
                ciphertext: issued.encrypted_key,
                nonce: issued
                    .key_nonce
                    .try_into()
                    .map_err(|_| PlaybackError::CorruptAsset)?,
                version: issued.master_key_version,
            },
        )?;
        let jwk: DeviceJwk = serde_json::from_value(issued.public_jwk)?;
        let mut keys = Vec::new();
        for index in start..start + count {
            let key = derive_segment_key(
                &root,
                issued.lease.asset_id,
                issued.lease.asset_version,
                index,
            );
            keys.push(WrappedSegmentKey {
                index,
                wrapped_key: KeyVault::wrap_for_device(&jwk, &key)?,
            });
        }
        Ok(SegmentKeyGrant {
            lease_id: id,
            asset_version: issued.lease.asset_version,
            expires_at: issued.lease.expires_at,
            server_time: issued.lease.server_time,
            keys,
        })
    }
    pub fn credentials(
        &self,
        token: &str,
        fingerprint: &str,
    ) -> Result<(Vec<u8>, Vec<u8>), PlaybackError> {
        if token.len() != 43 {
            return Err(PlaybackError::InvalidSession);
        }
        let token = URL_SAFE_NO_PAD
            .decode(token)
            .map_err(|_| PlaybackError::InvalidSession)?;
        if token.len() != 32 {
            return Err(PlaybackError::InvalidSession);
        }
        Ok((
            Sha256::digest(token).to_vec(),
            self.hash(&decode_fingerprint(fingerprint)?),
        ))
    }
}
fn decode_fingerprint(value: &str) -> Result<[u8; 32], PlaybackError> {
    if value.len() != 64 || !value.is_ascii() {
        return Err(PlaybackError::InvalidRequest);
    }
    let mut bytes = [0; 32];
    for (i, pair) in value.as_bytes().chunks_exact(2).enumerate() {
        bytes[i] = u8::from_str_radix(
            std::str::from_utf8(pair).map_err(|_| PlaybackError::InvalidRequest)?,
            16,
        )
        .map_err(|_| PlaybackError::InvalidRequest)?;
    }
    Ok(bytes)
}
pub fn jwk_thumbprint(jwk: &DeviceJwk) -> Vec<u8> {
    Sha256::digest(format!(
        r#"{{"e":"{}","kty":"RSA","n":"{}"}}"#,
        jwk.e, jwk.n
    ))
    .to_vec()
}
#[derive(Debug, thiserror::Error)]
pub enum PlaybackError {
    #[error("请求格式无效")]
    InvalidRequest,
    #[error("播放会话无效或已撤销")]
    InvalidSession,
    #[error("播放租约失效、被接管或曲目已下架")]
    Revoked,
    #[error("媒体资产数据损坏")]
    CorruptAsset,
    #[error("播放受到风控限制")]
    Denied(RiskDecision),
    #[error("验证暂时不可用，请稍后重试")]
    VerificationUnavailable,
    #[error("验证无效、已消费或与当前会话不匹配")]
    InvalidChallenge,
    #[error(transparent)]
    Database(#[from] sqlx::Error),
    #[error(transparent)]
    Json(#[from] serde_json::Error),
    #[error(transparent)]
    KeyVault(#[from] crate::crypto::KeyVaultError),
}
