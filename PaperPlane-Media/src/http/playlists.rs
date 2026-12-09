use std::sync::Arc;

use axum::{
    Json,
    extract::{Path, State},
    http::{HeaderMap, StatusCode},
    response::{IntoResponse, Response},
};
use serde::Deserialize;

use super::{ApiError, handlers, handlers::AppState, response};

#[derive(Debug, Deserialize, utoipa::ToSchema)]
pub struct PlaylistNameRequest {
    name: String,
}

#[derive(Debug, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct ReplacePlaylistTracksRequest {
    track_ids: Vec<i64>,
}

#[utoipa::path(get,path="/v2/catalog",responses((status=200,body=super::response::Data<crate::catalog::PublicCatalog>)))]
pub async fn public_catalog(State(state): State<Arc<AppState>>) -> Result<Response, ApiError> {
    Ok(response::json(state.catalog.public_catalog().await?))
}

#[utoipa::path(get,path="/v2/admin/playlists",responses((status=200,body=super::response::Data<Vec<crate::persistence::PlaylistRecord>>)))]
pub async fn admin_playlists(
    State(state): State<Arc<AppState>>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    handlers::authorize(&state, &headers).await?;
    Ok(response::json(state.playlists.admin_playlists().await?))
}

#[utoipa::path(post,path="/v2/admin/playlists",request_body=PlaylistNameRequest,responses((status=201,body=super::response::Data<crate::persistence::PlaylistRecord>)))]
pub async fn create_playlist(
    State(state): State<Arc<AppState>>,
    headers: HeaderMap,
    Json(request): Json<PlaylistNameRequest>,
) -> Result<Response, ApiError> {
    handlers::authorize(&state, &headers).await?;
    let playlist = state.playlists.create(&request.name).await?;
    Ok((StatusCode::CREATED, response::json(playlist)).into_response())
}

#[utoipa::path(patch,path="/v2/admin/playlists/{playlist_id}",request_body=PlaylistNameRequest,params(("playlist_id" = i64, Path)),responses((status=200,body=super::response::Data<crate::persistence::PlaylistRecord>)))]
pub async fn rename_playlist(
    State(state): State<Arc<AppState>>,
    Path(playlist_id): Path<i64>,
    headers: HeaderMap,
    Json(request): Json<PlaylistNameRequest>,
) -> Result<Response, ApiError> {
    handlers::authorize(&state, &headers).await?;
    Ok(response::json(
        state.playlists.rename(playlist_id, &request.name).await?,
    ))
}

#[utoipa::path(put,path="/v2/admin/playlists/{playlist_id}/tracks",request_body=ReplacePlaylistTracksRequest,params(("playlist_id" = i64, Path)),responses((status=200,body=super::response::Data<crate::persistence::PlaylistRecord>)))]
pub async fn replace_playlist_tracks(
    State(state): State<Arc<AppState>>,
    Path(playlist_id): Path<i64>,
    headers: HeaderMap,
    Json(request): Json<ReplacePlaylistTracksRequest>,
) -> Result<Response, ApiError> {
    handlers::authorize(&state, &headers).await?;
    Ok(response::json(
        state
            .playlists
            .replace_tracks(playlist_id, request.track_ids)
            .await?,
    ))
}

#[utoipa::path(delete,path="/v2/admin/playlists/{playlist_id}",params(("playlist_id" = i64, Path)),responses((status=200,body=super::response::Data<serde_json::Value>)))]
pub async fn delete_playlist(
    State(state): State<Arc<AppState>>,
    Path(playlist_id): Path<i64>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    handlers::authorize(&state, &headers).await?;
    state.playlists.delete(playlist_id).await?;
    Ok(response::json(serde_json::json!({"deleted": true})))
}
