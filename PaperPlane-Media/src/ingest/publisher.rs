use super::MusicArchive;
use crate::{
    crypto::{AssetKey, KeyVault},
    media_format::{Probe, encrypt_indexed, index_fragments},
    persistence::{MediaRepository, NewAsset, NewTrack, Track},
    storage::LocalObjectStorage,
};
use std::{path::Path, sync::Arc};
use tokio::{
    io::AsyncReadExt,
    process::Command,
    sync::{OwnedSemaphorePermit, Semaphore},
};
use uuid::Uuid;

#[derive(Clone)]
pub struct MusicPublisher {
    pub(super) repository: MediaRepository,
    pub(super) storage: LocalObjectStorage,
    pub(super) vault: KeyVault,
    pub(super) executor: Arc<Semaphore>,
    queue: Arc<Semaphore>,
}
pub struct PublishRequest {
    pub archive: Vec<u8>,
    pub music_key: Option<i64>,
    pub title: String,
    pub artist: String,
    pub sort_order: i32,
    pub enabled: bool,
}
impl MusicPublisher {
    pub fn new(repository: MediaRepository, storage: LocalObjectStorage, vault: KeyVault) -> Self {
        Self {
            repository,
            storage,
            vault,
            executor: Arc::new(Semaphore::new(1)),
            queue: Arc::new(Semaphore::new(3)),
        }
    }
    pub fn reserve_upload(&self) -> Result<OwnedSemaphorePermit, IngestError> {
        self.queue
            .clone()
            .try_acquire_owned()
            .map_err(|_| IngestError::Busy)
    }
    pub async fn publish(&self, request: PublishRequest) -> Result<Track, IngestError> {
        let ticket = self.reserve_upload()?;
        self.publish_reserved(request, ticket).await
    }
    pub async fn publish_reserved(
        &self,
        request: PublishRequest,
        _ticket: OwnedSemaphorePermit,
    ) -> Result<Track, IngestError> {
        if request.title.trim().is_empty()
            || request.title.chars().count() > 200
            || request.artist.trim().is_empty()
            || request.artist.chars().count() > 200
        {
            return Err(IngestError::InvalidMetadata);
        }
        let permit = self
            .executor
            .clone()
            .acquire_owned()
            .await
            .map_err(|_| IngestError::Busy)?;
        let (imported, permit) = tokio::task::spawn_blocking(move || {
            MusicArchive::read(request.archive).map(|imported| (imported, permit))
        })
        .await
        .map_err(|_| IngestError::Worker)??;
        let temp = tempfile::tempdir()?;
        let input = temp
            .path()
            .join(format!("input.{}", imported.audio_format.extension()));
        tokio::fs::write(&input, &imported.audio).await?;
        let source = probe_audio(&input).await?;
        // Preserve encoded MP3/FLAC frames in independently seekable fragments.
        let audio_path = temp.path().join("indexed.mp4");
        run_command(
            "ffmpeg",
            &[
                "-nostdin",
                "-v",
                "error",
                "-y",
                "-i",
                path_str(&input)?,
                "-map",
                "0:a:0",
                "-c:a",
                "copy",
                "-map_metadata",
                "-1",
                "-movflags",
                "+delay_moov+default_base_moof",
                "-frag_duration",
                "5800000",
                "-f",
                "mp4",
                "-strict",
                "-2",
                path_str(&audio_path)?,
            ],
            64 * 1024,
        )
        .await?;
        let size = tokio::fs::metadata(&audio_path).await?.len();
        if size > 128 * 1024 * 1024 {
            return Err(IngestError::InvalidAudio);
        }
        let target = probe_audio(&audio_path).await?;

        let storage = self.storage.clone();
        let vault = self.vault.clone();
        let asset_id = Uuid::new_v4();
        let (asset, track) = tokio::task::spawn_blocking(move || -> Result<_, IngestError> {
            // Own the executor permit even if the HTTP request is cancelled.
            let _permit = permit;
            let mut audio = std::fs::File::open(audio_path)?;
            let root = AssetKey::generate();
            let index = index_fragments(&mut audio, &source, &target)
                .map_err(|_| IngestError::InvalidAudio)?;
            let manifest = encrypt_indexed(
                &mut audio,
                index,
                imported.audio_format,
                asset_id,
                &root,
                &storage,
            )
            .map_err(|_| IngestError::InvalidAudio)?;
            let json = serde_json::to_vec(&manifest).map_err(|_| IngestError::InvalidAudio)?;
            let object = storage.publish_bytes("assets", "json", &json)?;
            let cover = imported
                .cover
                .as_ref()
                .map(|(ext, bytes)| storage.publish_bytes("covers", ext, bytes))
                .transpose()?;
            let lyric = imported
                .lyric
                .as_ref()
                .map(|bytes| storage.publish_bytes("lyrics", "lrc", bytes))
                .transpose()?;
            let protected = vault.protect(asset_id, &root)?;
            Ok((
                NewAsset {
                    asset_id,
                    manifest_sha256: object.sha256,
                    manifest: serde_json::from_slice(&json)
                        .map_err(|_| IngestError::InvalidAudio)?,
                    encrypted_key: protected.ciphertext,
                    key_nonce: protected.nonce.to_vec(),
                    master_key_version: protected.version,
                },
                NewTrack {
                    music_key: request.music_key,
                    asset_id,
                    title: request.title.trim().into(),
                    artist: request.artist.trim().into(),
                    audio_format: imported.audio_format,
                    cover_path: cover.map(|o| o.relative_path),
                    lyric_path: lyric.map(|o| o.relative_path),
                    sort_order: request.sort_order,
                    enabled: request.enabled,
                },
            ))
        })
        .await
        .map_err(|_| IngestError::Worker)??;
        // Immutable unreferenced ciphertext may survive a failed transaction;
        // no catalog pointer or root key is published until this commits.
        Ok(self.repository.publish(&asset, &track).await?)
    }
}
async fn probe_audio(path: &Path) -> Result<Probe, IngestError> {
    let bytes = run_command(
        "ffprobe",
        &[
            "-v",
            "error",
            "-select_streams",
            "a:0",
            "-show_packets",
            "-show_streams",
            "-show_data_hash",
            "sha256",
            "-show_entries",
            "packet=pos,size,duration_time,data_hash,side_data_list:stream=codec_name,sample_rate",
            "-of",
            "json",
            path_str(path)?,
        ],
        8 * 1024 * 1024,
    )
    .await?;
    serde_json::from_slice(&bytes).map_err(|_| IngestError::InvalidAudio)
}
fn path_str(path: &Path) -> Result<&str, IngestError> {
    path.to_str().ok_or(IngestError::InvalidAudio)
}
async fn run_command(program: &str, args: &[&str], limit: usize) -> Result<Vec<u8>, IngestError> {
    let mut child = Command::new(program)
        .args(args)
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::piped())
        .stderr(std::process::Stdio::null())
        .kill_on_drop(true)
        .spawn()?;
    let stdout = child.stdout.take().ok_or(IngestError::Worker)?;
    let task = async {
        let mut bytes = Vec::new();
        stdout
            .take(limit as u64 + 1)
            .read_to_end(&mut bytes)
            .await?;
        if bytes.len() > limit {
            return Err(IngestError::InvalidAudio);
        }
        if !child.wait().await?.success() {
            return Err(IngestError::InvalidAudio);
        }
        Ok(bytes)
    };
    tokio::time::timeout(std::time::Duration::from_secs(90), task)
        .await
        .map_err(|_| IngestError::Timeout)?
}
#[derive(Debug, thiserror::Error)]
pub enum IngestError {
    #[error("标题和歌手必须为 1 到 200 字")]
    InvalidMetadata,
    #[error("音频时间索引或分段校验失败")]
    InvalidAudio,
    #[error("上传队列已满，请稍后重试")]
    Busy,
    #[error("音频处理超时")]
    Timeout,
    #[error("媒体工作任务中断")]
    Worker,
    #[error(transparent)]
    Archive(#[from] super::ArchiveError),
    #[error(transparent)]
    KeyVault(#[from] crate::crypto::KeyVaultError),
    #[error(transparent)]
    Storage(#[from] crate::storage::StorageError),
    #[error(transparent)]
    Database(#[from] sqlx::Error),
    #[error(transparent)]
    Io(#[from] std::io::Error),
}
