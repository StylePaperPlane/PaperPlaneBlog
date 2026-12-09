use serde::{Deserialize, Serialize};
use sqlx::FromRow;
use time::OffsetDateTime;
use uuid::Uuid;

use crate::media_format::AudioFormat;

#[derive(Debug, Clone, FromRow, Serialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
#[schema(as=AdminTrack)]
pub struct Track {
    pub music_key: i64,
    pub asset_id: Uuid,
    pub title: String,
    pub artist: String,
    pub audio_format: AudioFormat,
    pub cover_path: Option<String>,
    pub lyric_path: Option<String>,
    pub sort_order: i32,
    pub enabled: bool,
    #[serde(with = "time::serde::rfc3339")]
    pub created_at: OffsetDateTime,
    #[serde(with = "time::serde::rfc3339")]
    pub updated_at: OffsetDateTime,
}

#[derive(Debug, Clone)]
pub struct NewTrack {
    pub music_key: Option<i64>,
    pub asset_id: Uuid,
    pub title: String,
    pub artist: String,
    pub audio_format: AudioFormat,
    pub cover_path: Option<String>,
    pub lyric_path: Option<String>,
    pub sort_order: i32,
    pub enabled: bool,
}

#[derive(Debug, Clone, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct TrackPatch {
    pub title: Option<String>,
    pub artist: Option<String>,
    pub sort_order: Option<i32>,
    pub enabled: Option<bool>,
}

#[derive(Debug, Clone, FromRow)]
pub struct AssetRecord {
    pub asset_id: Uuid,
    pub manifest_sha256: String,
    pub manifest: Option<serde_json::Value>,
    pub encrypted_key: Vec<u8>,
    pub key_nonce: Vec<u8>,
    pub master_key_version: i32,
}

pub struct NewAsset {
    pub asset_id: Uuid,
    pub manifest_sha256: String,
    pub manifest: serde_json::Value,
    pub encrypted_key: Vec<u8>,
    pub key_nonce: Vec<u8>,
    pub master_key_version: i32,
}

#[derive(Debug, Clone, FromRow, Serialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
#[schema(as=AdminPlaylist)]
pub struct PlaylistRecord {
    pub playlist_id: i64,
    pub name: String,
    pub track_ids: Vec<i64>,
    #[serde(with = "time::serde::rfc3339")]
    pub created_at: OffsetDateTime,
    #[serde(with = "time::serde::rfc3339")]
    pub updated_at: OffsetDateTime,
}
