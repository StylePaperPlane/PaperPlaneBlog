use super::{AudioFormat, mp4::AudioIndex};
use crate::{crypto::AssetKey, storage::LocalObjectStorage};
use aes_gcm::{
    Aes256Gcm, KeyInit,
    aead::{Aead, Payload},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use hkdf::Hkdf;
use rand::Rng;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use std::io::{Read, Seek, SeekFrom};
use uuid::Uuid;
pub const MAX_SEGMENT_MS: u64 = 6_000;
pub const MAX_SEGMENT_BYTES: usize = 8 * 1024 * 1024;
#[derive(Debug, Clone, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct MediaSegment {
    pub index: u32,
    pub start_ms: u64,
    pub end_ms: u64,
    pub decode_start_ms: f64,
    pub byte_offset: u64,
    pub byte_length: u64,
    pub cipher_path: String,
    pub sha256: String,
    pub nonce: String,
}
#[derive(Debug, Clone, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct MediaManifest {
    pub protocol: String,
    pub asset_id: Uuid,
    pub asset_version: Uuid,
    pub audio_format: AudioFormat,
    pub container: String,
    pub duration_ms: u64,
    pub plaintext_size: u64,
    pub sample_rate: u32,
    pub sample_count: u64,
    pub priming_samples: u64,
    pub padding_samples: u64,
    pub init_path: String,
    pub init_sha256: String,
    pub init_size: u64,
    pub segments: Vec<MediaSegment>,
}
pub fn derive_segment_key(root: &AssetKey, asset: Uuid, version: Uuid, index: u32) -> AssetKey {
    let mut info = b"PPM2 segment key\0".to_vec();
    info.extend_from_slice(version.as_bytes());
    info.extend_from_slice(&index.to_be_bytes());
    let mut key = [0; 32];
    Hkdf::<Sha256>::new(Some(asset.as_bytes()), root.expose())
        .expand(&info, &mut key)
        .expect("fixed HKDF output");
    AssetKey::from_bytes(key)
}
pub fn segment_aad(asset: Uuid, version: Uuid, segment: &MediaSegment) -> Vec<u8> {
    let mut aad = b"PPM2".to_vec();
    aad.extend_from_slice(asset.as_bytes());
    aad.extend_from_slice(version.as_bytes());
    aad.extend_from_slice(&segment.index.to_be_bytes());
    for value in [
        segment.byte_offset,
        segment.byte_length,
        segment.start_ms,
        segment.end_ms,
    ] {
        aad.extend_from_slice(&value.to_be_bytes());
    }
    aad
}
pub fn encrypt_indexed(
    audio: &mut (impl Read + Seek),
    index: AudioIndex,
    format: AudioFormat,
    asset: Uuid,
    root: &AssetKey,
    storage: &LocalObjectStorage,
) -> anyhow::Result<MediaManifest> {
    audio.seek(SeekFrom::Start(0))?;
    let mut bytes = vec![0; index.init_length];
    audio.read_exact(&mut bytes)?;
    let init = storage.publish_bytes("assets", "init", &bytes)?;
    let size = audio.seek(SeekFrom::End(0))?;
    let template = MediaManifest {
        protocol: "PPM2".into(),
        asset_id: asset,
        asset_version: Uuid::new_v4(),
        audio_format: format,
        container: "fmp4".into(),
        duration_ms: index.duration_ms,
        plaintext_size: size,
        sample_rate: index.sample_rate,
        sample_count: index.sample_count,
        priming_samples: index.priming_samples,
        padding_samples: index.padding_samples,
        init_path: init.relative_path,
        init_sha256: init.sha256,
        init_size: index.init_length as u64,
        segments: index.segments,
    };
    reencrypt(audio, template, asset, root, storage)
}
pub fn reencrypt(
    audio: &mut (impl Read + Seek),
    mut manifest: MediaManifest,
    asset: Uuid,
    root: &AssetKey,
    storage: &LocalObjectStorage,
) -> anyhow::Result<MediaManifest> {
    let size = audio.seek(SeekFrom::End(0))?;
    manifest.asset_id = asset;
    manifest.asset_version = Uuid::new_v4();
    anyhow::ensure!(
        manifest.protocol == "PPM2"
            && manifest.container == "fmp4"
            && !manifest.segments.is_empty()
            && size == manifest.plaintext_size,
        "invalid media manifest"
    );
    for segment in &mut manifest.segments {
        let (offset, len) = (segment.byte_offset, segment.byte_length);
        anyhow::ensure!(
            len > 0
                && len <= MAX_SEGMENT_BYTES as u64
                && offset.checked_add(len).is_some_and(|end| end <= size)
                && segment.end_ms > segment.start_ms
                && segment.end_ms - segment.start_ms <= MAX_SEGMENT_MS,
            "invalid segment range"
        );
        audio.seek(SeekFrom::Start(offset))?;
        let mut plaintext = zeroize::Zeroizing::new(vec![0; len as usize]);
        audio.read_exact(&mut plaintext)?;
        let mut nonce = [0; 12];
        rand::rng().fill_bytes(&mut nonce);
        let key = derive_segment_key(root, asset, manifest.asset_version, segment.index);
        let cipher = Aes256Gcm::new_from_slice(key.expose()).expect("key length");
        let ciphertext = cipher
            .encrypt(
                (&nonce).into(),
                Payload {
                    msg: &plaintext,
                    aad: &segment_aad(asset, manifest.asset_version, segment),
                },
            )
            .map_err(|_| anyhow::anyhow!("segment encryption failed"))?;
        let object = storage.publish_bytes("assets", "pp2", &ciphertext)?;
        segment.cipher_path = object.relative_path;
        segment.sha256 = object.sha256;
        segment.nonce = URL_SAFE_NO_PAD.encode(nonce);
    }
    Ok(manifest)
}
pub fn sha256_hex(bytes: &[u8]) -> String {
    Sha256::digest(bytes)
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect()
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn independent_keys_and_aad_bind_asset_version_and_order() {
        let directory = tempfile::tempdir().unwrap();
        let storage = LocalObjectStorage::new(directory.path()).unwrap();
        let root = AssetKey::generate();
        let asset = Uuid::new_v4();
        let segment = MediaSegment {
            index: 0,
            start_ms: 0,
            end_ms: 6000,
            decode_start_ms: 0.0,
            byte_offset: 8,
            byte_length: 10,
            cipher_path: String::new(),
            sha256: String::new(),
            nonce: String::new(),
        };
        let manifest = encrypt_indexed(
            &mut std::io::Cursor::new([42; 18]),
            AudioIndex {
                init_length: 8,
                sample_rate: 44100,
                sample_count: 264600,
                priming_samples: 0,
                padding_samples: 0,
                duration_ms: 6000,
                segments: vec![segment],
            },
            AudioFormat::Mp3,
            asset,
            &root,
            &storage,
        )
        .unwrap();
        let segment = &manifest.segments[0];
        let key = derive_segment_key(&root, asset, manifest.asset_version, 0);
        let cipher = Aes256Gcm::new_from_slice(key.expose()).unwrap();
        let nonce: [u8; 12] = URL_SAFE_NO_PAD
            .decode(&segment.nonce)
            .unwrap()
            .try_into()
            .unwrap();
        let mut bytes = std::fs::read(directory.path().join(&segment.cipher_path)).unwrap();
        let aad = segment_aad(asset, manifest.asset_version, segment);
        assert_eq!(
            cipher
                .decrypt(
                    (&nonce).into(),
                    Payload {
                        msg: &bytes,
                        aad: &aad
                    }
                )
                .unwrap(),
            vec![42; 10]
        );
        for (a, v) in [
            (Uuid::new_v4(), manifest.asset_version),
            (asset, Uuid::new_v4()),
        ] {
            assert!(
                cipher
                    .decrypt(
                        (&nonce).into(),
                        Payload {
                            msg: &bytes,
                            aad: &segment_aad(a, v, segment)
                        }
                    )
                    .is_err()
            );
        }
        let mut wrong = segment.clone();
        wrong.index += 1;
        assert!(
            cipher
                .decrypt(
                    (&nonce).into(),
                    Payload {
                        msg: &bytes,
                        aad: &segment_aad(asset, manifest.asset_version, &wrong)
                    }
                )
                .is_err()
        );
        bytes[0] ^= 1;
        assert!(
            cipher
                .decrypt(
                    (&nonce).into(),
                    Payload {
                        msg: &bytes,
                        aad: &aad
                    }
                )
                .is_err()
        );
        assert_ne!(
            derive_segment_key(&root, asset, manifest.asset_version, 1).expose(),
            key.expose()
        );
    }
}
