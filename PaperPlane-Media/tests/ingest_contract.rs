use aes_gcm::{
    Aes256Gcm, KeyInit,
    aead::{Aead, Payload},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use paperplane_media::{
    crypto::{KeyVault, ProtectedKey},
    ingest::{MusicPublisher, PublishRequest},
    media_format::{MediaManifest, derive_segment_key, segment_aad, sha256_hex},
    persistence::MediaRepository,
    storage::LocalObjectStorage,
};
use sqlx::PgPool;
use std::{
    io::{Cursor, Write},
    path::Path,
    process::Command,
};
use zip::{ZipWriter, write::SimpleFileOptions};

fn archive(name: &str, bytes: &[u8]) -> Vec<u8> {
    let mut zip = ZipWriter::new(Cursor::new(Vec::new()));
    zip.start_file(name, SimpleFileOptions::default()).unwrap();
    zip.write_all(bytes).unwrap();
    zip.finish().unwrap().into_inner()
}
fn request(archive: Vec<u8>) -> PublishRequest {
    PublishRequest {
        archive,
        music_key: None,
        title: "fixture".into(),
        artist: "fixture".into(),
        sort_order: 0,
        enabled: true,
    }
}
fn decoded_hash(path: &Path, trim: Option<(u64, u64)>) -> Vec<u8> {
    let mut command = Command::new("ffmpeg");
    command.args(["-nostdin", "-v", "error", "-i"]).arg(path);
    if let Some((start, count)) = trim {
        command.args([
            "-af",
            &format!("atrim=start_sample={start}:end_sample={}", start + count),
        ]);
    }
    let result = command
        .args(["-c:a", "pcm_s32le", "-f", "hash", "-hash", "sha256", "-"])
        .output()
        .unwrap();
    assert!(result.status.success(), "fixture decode failed");
    result.stdout
}
async fn reconstruct(
    repo: &MediaRepository,
    vault: &KeyVault,
    root: &Path,
    asset: uuid::Uuid,
) -> (MediaManifest, Vec<u8>) {
    let record = repo.find_asset(asset).await.unwrap().unwrap();
    let manifest: MediaManifest = serde_json::from_value(record.manifest.unwrap()).unwrap();
    let key = vault
        .reveal(
            asset,
            &ProtectedKey {
                ciphertext: record.encrypted_key,
                nonce: record.key_nonce.try_into().unwrap(),
                version: record.master_key_version,
            },
        )
        .unwrap();
    let mut result = std::fs::read(root.join(&manifest.init_path)).unwrap();
    assert_eq!(sha256_hex(&result), manifest.init_sha256);
    for segment in &manifest.segments {
        assert!(segment.end_ms - segment.start_ms <= 6_000);
        assert_eq!(segment.byte_offset, result.len() as u64);
        let bytes = std::fs::read(root.join(&segment.cipher_path)).unwrap();
        assert_eq!(sha256_hex(&bytes), segment.sha256);
        let nonce: [u8; 12] = URL_SAFE_NO_PAD
            .decode(&segment.nonce)
            .unwrap()
            .try_into()
            .unwrap();
        let derived = derive_segment_key(&key, asset, manifest.asset_version, segment.index);
        let cipher = Aes256Gcm::new_from_slice(derived.expose()).unwrap();
        result.extend(
            cipher
                .decrypt(
                    (&nonce).into(),
                    Payload {
                        msg: &bytes,
                        aad: &segment_aad(asset, manifest.asset_version, segment),
                    },
                )
                .unwrap(),
        );
    }
    (manifest, result)
}
#[sqlx::test(migrations = "./migrations")]
async fn codecs_survive_segment_encryption_rekey_and_failed_ingest(pool: PgPool) {
    let temp = tempfile::tempdir().unwrap();
    let object_root = temp.path().join("objects");
    let repo = MediaRepository::new(pool);
    let vault = KeyVault::new([9; 32], 1);
    let publisher = MusicPublisher::new(
        repo.clone(),
        LocalObjectStorage::new(&object_root).unwrap(),
        vault.clone(),
    );
    for format in ["mp3", "flac"] {
        let input = temp.path().join(format!("input.{format}"));
        assert!(
            Command::new("ffmpeg")
                .args([
                    "-nostdin",
                    "-v",
                    "error",
                    "-f",
                    "lavfi",
                    "-i",
                    "sine=frequency=997:duration=13",
                    "-y"
                ])
                .arg(&input)
                .status()
                .unwrap()
                .success()
        );
        let original_hash = decoded_hash(&input, None);
        let track = publisher
            .publish(request(archive(
                &format!("audio.{format}"),
                &std::fs::read(&input).unwrap(),
            )))
            .await
            .unwrap();
        let (manifest, bytes) = reconstruct(&repo, &vault, &object_root, track.asset_id).await;
        let output = temp.path().join("output.mp4");
        std::fs::write(&output, &bytes).unwrap();
        assert_eq!(
            original_hash,
            decoded_hash(
                &output,
                Some((manifest.priming_samples, manifest.sample_count))
            )
        );
        let replaced = publisher.rekey(track.music_key).await.unwrap();
        assert_ne!(track.asset_id, replaced.asset_id);
        assert!(repo.find_asset(track.asset_id).await.unwrap().is_none());
        let (fresh, reencrypted) =
            reconstruct(&repo, &vault, &object_root, replaced.asset_id).await;
        assert_ne!(manifest.asset_version, fresh.asset_version);
        assert_ne!(
            manifest.segments[0].cipher_path,
            fresh.segments[0].cipher_path
        );
        assert_eq!(bytes, reencrypted);
    }
    assert!(
        publisher
            .publish(request(archive(
                "broken.mp3",
                b"ID3 truncated invalid audio"
            )))
            .await
            .is_err()
    );
    assert_eq!(repo.list_all().await.unwrap().len(), 2);
    let count: i64 = sqlx::query_scalar("SELECT count(*) FROM media.assets")
        .fetch_one(repo.pool())
        .await
        .unwrap();
    assert_eq!(count, 2, "failed ingest must not publish catalog or keys");
}
