use super::{IngestError, MusicPublisher};
use crate::{
    crypto::{AssetKey, ProtectedKey},
    media_format::{MediaManifest, derive_segment_key, reencrypt, segment_aad, sha256_hex},
    persistence::NewAsset,
};
use aes_gcm::{
    Aes256Gcm, KeyInit,
    aead::{Aead, Payload},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use std::io::{Seek, Write};
use uuid::Uuid;

impl MusicPublisher {
    /// Generate a fresh root and ciphertext without re-encoding audio. Pointer
    /// replacement invalidates every prior lease in the publishing transaction.
    pub async fn rekey(&self, id: i64) -> Result<crate::persistence::Track, IngestError> {
        let _ticket = self.reserve_upload()?;
        let permit = self
            .executor
            .clone()
            .acquire_owned()
            .await
            .map_err(|_| IngestError::Busy)?;
        let track = self
            .repository
            .list_all()
            .await?
            .into_iter()
            .find(|t| t.music_key == id)
            .ok_or(IngestError::InvalidMetadata)?;
        let old = self
            .repository
            .find_asset(track.asset_id)
            .await?
            .ok_or(IngestError::InvalidAudio)?;
        let storage = self.storage.clone();
        let vault = self.vault.clone();
        let asset = tokio::task::spawn_blocking(move || -> Result<NewAsset, IngestError> {
            let _permit = permit;
            let manifest: MediaManifest =
                serde_json::from_value(old.manifest.ok_or(IngestError::InvalidAudio)?)
                    .map_err(|_| IngestError::InvalidAudio)?;
            if manifest.plaintext_size > 128 * 1024 * 1024 {
                return Err(IngestError::InvalidAudio);
            }
            let root = vault.reveal(
                old.asset_id,
                &ProtectedKey {
                    ciphertext: old.encrypted_key,
                    nonce: old
                        .key_nonce
                        .try_into()
                        .map_err(|_| IngestError::InvalidAudio)?,
                    version: old.master_key_version,
                },
            )?;
            let mut audio = tempfile::tempfile()?;
            let init = std::fs::read(storage.root().join(&manifest.init_path))?;
            if sha256_hex(&init) != manifest.init_sha256 {
                return Err(IngestError::InvalidAudio);
            }
            audio.write_all(&init)?;
            for segment in &manifest.segments {
                let bytes = std::fs::read(storage.root().join(&segment.cipher_path))?;
                if sha256_hex(&bytes) != segment.sha256 {
                    return Err(IngestError::InvalidAudio);
                }
                let key =
                    derive_segment_key(&root, old.asset_id, manifest.asset_version, segment.index);
                let cipher = Aes256Gcm::new_from_slice(key.expose()).expect("key length");
                let nonce: [u8; 12] = URL_SAFE_NO_PAD
                    .decode(&segment.nonce)
                    .map_err(|_| IngestError::InvalidAudio)?
                    .try_into()
                    .map_err(|_| IngestError::InvalidAudio)?;
                let plaintext = zeroize::Zeroizing::new(
                    cipher
                        .decrypt(
                            (&nonce).into(),
                            Payload {
                                msg: &bytes,
                                aad: &segment_aad(old.asset_id, manifest.asset_version, segment),
                            },
                        )
                        .map_err(|_| IngestError::InvalidAudio)?,
                );
                if audio.stream_position()? != segment.byte_offset
                    || plaintext.len() as u64 != segment.byte_length
                {
                    return Err(IngestError::InvalidAudio);
                }
                audio.write_all(&plaintext)?;
            }
            let asset_id = Uuid::new_v4();
            let key = AssetKey::generate();
            let manifest = reencrypt(&mut audio, manifest, asset_id, &key, &storage)
                .map_err(|_| IngestError::InvalidAudio)?;
            let bytes = serde_json::to_vec(&manifest).map_err(|_| IngestError::InvalidAudio)?;
            let object = storage.publish_bytes("assets", "json", &bytes)?;
            let protected = vault.protect(asset_id, &key)?;
            Ok(NewAsset {
                asset_id,
                manifest_sha256: object.sha256,
                manifest: serde_json::to_value(manifest).map_err(|_| IngestError::InvalidAudio)?,
                encrypted_key: protected.ciphertext,
                key_nonce: protected.nonce.to_vec(),
                master_key_version: protected.version,
            })
        })
        .await
        .map_err(|_| IngestError::Worker)??;
        Ok(self
            .repository
            .replace_asset(id, track.asset_id, &asset)
            .await?)
    }
}
