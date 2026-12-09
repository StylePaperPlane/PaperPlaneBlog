use std::sync::Arc;

use axum::{
    body::Body,
    extract::{Multipart, Path, State},
    http::{HeaderMap, HeaderValue, StatusCode, header},
    response::{IntoResponse, Response},
};
use serde::Deserialize;

use crate::{
    auth::CoreAdminAuth,
    catalog::{CatalogService, PlaylistService},
    ingest::{MusicPublisher, PublishRequest},
    persistence::{MediaRepository, TrackPatch},
    playback::PlaybackService,
    storage::LocalObjectStorage,
};

use super::{ApiError, rate_limit::RequestLimits, response};

pub struct AppState {
    pub catalog: CatalogService,
    pub playlists: PlaylistService,
    pub playback: PlaybackService,
    pub publisher: MusicPublisher,
    pub repository: MediaRepository,
    pub storage: LocalObjectStorage,
    pub admin_auth: CoreAdminAuth,
    pub secure_cookies: bool,
    pub limits: RequestLimits,
    pub proxy_policy: super::client_context::ProxyPolicy,
    pub verifier: crate::playback::ChallengeVerifier,
}

pub async fn health() -> Response {
    response::json(serde_json::json!({"status":"ok"}))
}

pub async fn openapi() -> Response {
    let mut response = Response::new(Body::from(
        super::contract::document().to_json().unwrap_or_default(),
    ));
    response.headers_mut().insert(
        header::CONTENT_TYPE,
        HeaderValue::from_static("application/json"),
    );
    response
        .headers_mut()
        .insert(header::CACHE_CONTROL, HeaderValue::from_static("no-store"));
    response
}

#[utoipa::path(get,path="/v2/admin/tracks",responses((status=200,body=super::response::Data<Vec<crate::persistence::Track>>)))]
pub async fn admin_tracks(
    State(state): State<Arc<AppState>>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    authorize(&state, &headers).await?;
    Ok(response::json(state.catalog.admin_tracks().await?))
}

#[derive(serde::Serialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct UploadTrack {
    #[schema(value_type=String,format=Binary)]
    pub archive: Vec<u8>,
    pub title: String,
    pub artist: String,
    pub sort_order: Option<i32>,
    pub enabled: Option<bool>,
}

#[utoipa::path(post,path="/v2/admin/tracks",request_body(content=UploadTrack,content_type="multipart/form-data"),responses((status=201,body=super::response::Data<crate::persistence::Track>)))]
pub async fn upload_track(
    State(state): State<Arc<AppState>>,
    headers: HeaderMap,
    mut multipart: Multipart,
) -> Result<Response, ApiError> {
    authorize(&state, &headers).await?;
    let authorization = headers
        .get(header::AUTHORIZATION)
        .and_then(|value| value.to_str().ok())
        .ok_or_else(|| ApiError::unauthorized("缺少管理员令牌"))?;
    let _permit = state
        .limits
        .acquire_upload(authorization)
        .ok_or_else(|| ApiError::too_many_requests("当前管理员已有音乐上传任务"))?;
    let upload_ticket = state.publisher.reserve_upload()?;
    let mut archive = None;
    let mut title = None;
    let mut artist = None;
    let mut sort_order = 0;
    let mut enabled = true;
    while let Some(field) = multipart
        .next_field()
        .await
        .map_err(|error| ApiError::bad_request(error.to_string()))?
    {
        let name = field.name().unwrap_or_default().to_owned();
        match name.as_str() {
            "file" | "archive" => {
                archive = Some(
                    field
                        .bytes()
                        .await
                        .map_err(|error| ApiError::bad_request(error.to_string()))?
                        .to_vec(),
                )
            }
            "title" => {
                title = Some(
                    field
                        .text()
                        .await
                        .map_err(|error| ApiError::bad_request(error.to_string()))?,
                )
            }
            "artist" => {
                artist = Some(
                    field
                        .text()
                        .await
                        .map_err(|error| ApiError::bad_request(error.to_string()))?,
                )
            }
            "sortOrder" | "sort" => {
                sort_order = field
                    .text()
                    .await
                    .map_err(|error| ApiError::bad_request(error.to_string()))?
                    .parse()
                    .map_err(|_| ApiError::bad_request("排序值无效"))?
            }
            "enabled" => {
                enabled = field
                    .text()
                    .await
                    .map_err(|error| ApiError::bad_request(error.to_string()))?
                    .parse()
                    .map_err(|_| ApiError::bad_request("启用状态无效"))?
            }
            _ => {}
        }
    }
    let track = state
        .publisher
        .publish_reserved(
            PublishRequest {
                archive: archive.ok_or_else(|| ApiError::bad_request("缺少 ZIP 文件"))?,
                music_key: None,
                title: title.ok_or_else(|| ApiError::bad_request("缺少歌曲标题"))?,
                artist: artist.ok_or_else(|| ApiError::bad_request("缺少歌手"))?,
                sort_order,
                enabled,
            },
            upload_ticket,
        )
        .await?;
    Ok((StatusCode::CREATED, response::json(track)).into_response())
}

#[utoipa::path(patch,path="/v2/admin/tracks/{id}",request_body=TrackPatch,params(("id" = i64, Path)),responses((status=200,body=super::response::Data<crate::persistence::Track>)))]
pub async fn patch_track(
    State(state): State<Arc<AppState>>,
    Path(id): Path<i64>,
    headers: HeaderMap,
    axum::Json(patch): axum::Json<TrackPatch>,
) -> Result<Response, ApiError> {
    authorize(&state, &headers).await?;
    if [&patch.title, &patch.artist].iter().any(|field| {
        field
            .as_ref()
            .is_some_and(|v| v.trim().is_empty() || v.chars().count() > 200)
    }) {
        return Err(ApiError::bad_request("invalid_metadata"));
    }
    let track = state
        .catalog
        .patch(id, patch)
        .await?
        .ok_or_else(|| ApiError::not_found("歌曲不存在"))?;
    Ok(response::json(track))
}

#[utoipa::path(post,path="/v2/admin/tracks/{id}/rekey",params(("id"=i64,Path)),responses((status=200,body=super::response::Data<crate::persistence::Track>)))]
pub async fn rekey_track(
    State(state): State<Arc<AppState>>,
    Path(id): Path<i64>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    authorize(&state, &headers).await?;
    Ok(response::json(state.publisher.rekey(id).await?))
}

#[derive(Deserialize, utoipa::ToSchema)]
pub struct DeleteTracks {
    ids: Vec<i64>,
}

#[utoipa::path(delete,path="/v2/admin/tracks",request_body=DeleteTracks,responses((status=200,body=super::response::Data<serde_json::Value>)))]
pub async fn delete_tracks(
    State(state): State<Arc<AppState>>,
    headers: HeaderMap,
    axum::Json(request): axum::Json<DeleteTracks>,
) -> Result<Response, ApiError> {
    authorize(&state, &headers).await?;
    if request.ids.is_empty() || request.ids.len() > 100 {
        return Err(ApiError::bad_request("至少选择一首歌曲"));
    }
    let objects = state.repository.delete_tracks(&request.ids).await?;
    for path in &objects {
        if let Err(error) = state.storage.delete_managed(path) {
            tracing::error!(object_path = %path, error = %error, "failed to remove unreferenced media object");
        }
    }
    Ok(response::json(
        serde_json::json!({"deleted": request.ids.len()}),
    ))
}

pub async fn get_asset(
    State(state): State<Arc<AppState>>,
    Path(name): Path<String>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    serve(&state, "assets", &name, &headers, false).await
}
pub async fn head_asset(
    State(state): State<Arc<AppState>>,
    Path(name): Path<String>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    serve(&state, "assets", &name, &headers, true).await
}
pub async fn get_cover(
    State(state): State<Arc<AppState>>,
    Path(name): Path<String>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    serve(&state, "covers", &name, &headers, false).await
}
pub async fn head_cover(
    State(state): State<Arc<AppState>>,
    Path(name): Path<String>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    serve(&state, "covers", &name, &headers, true).await
}
pub async fn get_lyric(
    State(state): State<Arc<AppState>>,
    Path(name): Path<String>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    serve(&state, "lyrics", &name, &headers, false).await
}
pub async fn head_lyric(
    State(state): State<Arc<AppState>>,
    Path(name): Path<String>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    serve(&state, "lyrics", &name, &headers, true).await
}

async fn serve(
    state: &AppState,
    kind: &str,
    name: &str,
    headers: &HeaderMap,
    head_only: bool,
) -> Result<Response, ApiError> {
    if name.contains('/') || name.contains('\\') || name.contains("..") {
        return Err(ApiError::not_found("资源不存在"));
    }
    if kind == "assets" {
        let valid = name.split_once('.').is_some_and(|(hash, ext)| {
            hash.len() == 64
                && hash.bytes().all(|b| b.is_ascii_hexdigit())
                && matches!(ext, "json" | "pp2" | "init")
        });
        if !valid {
            return Err(ApiError::not_found("资源不存在"));
        }
    }
    let path = state.storage.root().join(kind).join(name);
    let file = tokio::fs::File::open(&path).await.map_err(|error| {
        if error.kind() == std::io::ErrorKind::NotFound {
            ApiError::not_found("资源不存在")
        } else {
            error.into()
        }
    })?;
    let total = file.metadata().await?.len();
    let range = headers
        .get(header::RANGE)
        .and_then(|value| value.to_str().ok())
        .map(|value| parse_range(value, total))
        .transpose()?;
    let (status, start, end) = range
        .map(|(start, end)| (StatusCode::PARTIAL_CONTENT, start, end))
        .unwrap_or((StatusCode::OK, 0, total.saturating_sub(1)));
    let body = if head_only || total == 0 {
        Body::empty()
    } else {
        use tokio::io::{AsyncReadExt, AsyncSeekExt};
        let mut file = file;
        file.seek(std::io::SeekFrom::Start(start)).await?;
        Body::from_stream(tokio_util::io::ReaderStream::new(
            file.take(end - start + 1),
        ))
    };
    let mut response = Response::builder()
        .status(status)
        .body(body)
        .map_err(|error| ApiError::internal(error.to_string()))?;
    let values = response.headers_mut();
    values.insert(
        header::CACHE_CONTROL,
        HeaderValue::from_static("public,max-age=31536000,immutable,no-transform"),
    );
    values.insert(header::ACCEPT_RANGES, HeaderValue::from_static("bytes"));
    values.insert(
        header::CONTENT_LENGTH,
        HeaderValue::from_str(&(if total == 0 { 0 } else { end - start + 1 }).to_string()).unwrap(),
    );
    if status == StatusCode::PARTIAL_CONTENT {
        values.insert(
            header::CONTENT_RANGE,
            HeaderValue::from_str(&format!("bytes {start}-{end}/{total}")).unwrap(),
        );
    }
    values.insert(
        header::ETAG,
        HeaderValue::from_str(&format!("\"{}\"", name.split('.').next().unwrap_or(name))).unwrap(),
    );
    values.insert(
        header::CONTENT_TYPE,
        HeaderValue::from_static(match kind {
            "assets" => "application/octet-stream",
            "lyrics" => "text/plain; charset=utf-8",
            _ => "image/*",
        }),
    );
    Ok(response)
}

fn parse_range(value: &str, total: u64) -> Result<(u64, u64), ApiError> {
    if !value.starts_with("bytes=") || value[6..].contains(',') || total == 0 {
        return Err(ApiError::range_not_satisfiable("仅支持单段字节 Range"));
    }
    let (start, end) = value[6..]
        .split_once('-')
        .ok_or_else(|| ApiError::range_not_satisfiable("Range 格式无效"))?;
    let start: u64 = start
        .parse()
        .map_err(|_| ApiError::range_not_satisfiable("Range 起点无效"))?;
    let end: u64 = if end.is_empty() {
        total - 1
    } else {
        end.parse()
            .map_err(|_| ApiError::range_not_satisfiable("Range 终点无效"))?
    };
    if start > end || end >= total {
        return Err(ApiError::range_not_satisfiable("Range 超出资源长度"));
    }
    Ok((start, end))
}

pub(super) async fn authorize(state: &AppState, headers: &HeaderMap) -> Result<(), ApiError> {
    let token = headers
        .get(header::AUTHORIZATION)
        .and_then(|value| value.to_str().ok())
        .ok_or_else(|| ApiError::unauthorized("缺少管理员令牌"))?;
    state.admin_auth.verify(token).await?;
    Ok(())
}

pub(super) fn cookie<'a>(headers: &'a HeaderMap, name: &str) -> Option<&'a str> {
    headers
        .get(header::COOKIE)?
        .to_str()
        .ok()?
        .split(';')
        .find_map(|part| {
            let (key, value) = part.trim().split_once('=')?;
            (key == name).then_some(value)
        })
}
