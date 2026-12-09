use super::{handlers, playback, playlists};
use utoipa::OpenApi;
#[derive(OpenApi)]
#[openapi(
    info(title = "PaperPlane Media API", version = "2.0.0"),
    paths(
        playback::create_session,
        playback::verify_challenge,
        playback::create_lease,
        playback::renew_lease,
        playback::seek_lease,
        playback::release_lease,
        playback::segment_keys,
        playback::risk_snapshot,
        playback::revoke_session,
        playback::set_device_block,
        playlists::public_catalog,
        playlists::admin_playlists,
        playlists::create_playlist,
        playlists::rename_playlist,
        playlists::replace_playlist_tracks,
        playlists::delete_playlist,
        handlers::admin_tracks,
        handlers::patch_track,
        handlers::rekey_track,
        handlers::delete_tracks,
        handlers::upload_track
    ),
    components(schemas(
        crate::media_format::MediaManifest,
        crate::media_format::MediaSegment,
        crate::risk::RiskDecision,
        crate::risk::RiskSnapshot
    ))
)]
pub struct MediaApi;
pub fn document() -> utoipa::openapi::OpenApi {
    MediaApi::openapi()
}
