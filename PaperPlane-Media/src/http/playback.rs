use super::{
    ApiError, AppState,
    handlers::{authorize, cookie},
    response,
};
use crate::{
    persistence::playback::Operation,
    playback::{CreateSession, VerifyChallenge},
};
use axum::{
    Json,
    extract::{ConnectInfo, Path, State},
    http::{HeaderMap, HeaderValue, header},
    response::Response,
};
use serde::Deserialize;
use std::{net::SocketAddr, sync::Arc};
use uuid::Uuid;

#[utoipa::path(post,path="/v2/playback/sessions",request_body=CreateSession,responses((status=200,body=super::response::Data<crate::playback::SessionCreated>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn create_session(
    State(state): State<Arc<AppState>>,
    ConnectInfo(peer): ConnectInfo<SocketAddr>,
    headers: HeaderMap,
    Json(body): Json<CreateSession>,
) -> Result<Response, ApiError> {
    let ip = state.proxy_policy.client_ip(peer.ip(), &headers)?;
    let result = state.playback.create_session(body, &ip.to_string()).await?;
    let security = if state.secure_cookies {
        "Secure; SameSite=None"
    } else {
        "SameSite=Lax"
    };
    let cookie = format!(
        "ppm_session={}; Path=/v2/playback; Max-Age=43200; HttpOnly; {security}",
        result.cookie_token
    );
    let mut response = response::json(result);
    response.headers_mut().insert(
        header::SET_COOKIE,
        HeaderValue::from_str(&cookie).map_err(|_| ApiError::internal("cookie serialization"))?,
    );
    Ok(response)
}
#[utoipa::path(post,path="/v2/playback/challenges/verify",request_body=VerifyChallenge,responses((status=200,body=super::response::Data<crate::risk::RiskDecision>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn verify_challenge(
    State(state): State<Arc<AppState>>,
    headers: HeaderMap,
    Json(body): Json<VerifyChallenge>,
) -> Result<Response, ApiError> {
    let (token, fingerprint) = credentials(&headers)?;
    state
        .playback
        .verify_challenge(&state.verifier, token, fingerprint, &body)
        .await?;
    Ok(response::json(crate::risk::RiskDecision::allow()))
}
#[derive(Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct CreateLease {
    pub asset_id: Uuid,
}
#[derive(Deserialize, utoipa::ToSchema)]
#[serde(deny_unknown_fields)]
pub struct SeekLease {
    pub index: u32,
}
#[derive(Deserialize, utoipa::ToSchema)]
#[serde(deny_unknown_fields)]
pub struct SegmentKeys {
    pub start: u32,
    pub count: u32,
}
#[derive(Deserialize, utoipa::ToSchema)]
#[serde(deny_unknown_fields)]
pub struct DeviceBlock {
    pub blocked: bool,
}
#[utoipa::path(post,path="/v2/playback/leases",request_body=CreateLease,responses((status=200,body=super::response::Data<crate::playback::PlaybackLease>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn create_lease(
    State(s): State<Arc<AppState>>,
    headers: HeaderMap,
    Json(body): Json<CreateLease>,
) -> Result<Response, ApiError> {
    operate(&s, &headers, Operation::Start(body.asset_id)).await
}
#[utoipa::path(post,path="/v2/playback/leases/{id}/renew",params(("id" = Uuid, Path)),responses((status=200,body=super::response::Data<crate::playback::PlaybackLease>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn renew_lease(
    State(s): State<Arc<AppState>>,
    Path(id): Path<Uuid>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    operate(&s, &headers, Operation::Renew(id)).await
}
#[utoipa::path(post,path="/v2/playback/leases/{id}/seek",request_body=SeekLease,params(("id" = Uuid, Path)),responses((status=200,body=super::response::Data<crate::playback::PlaybackLease>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn seek_lease(
    State(s): State<Arc<AppState>>,
    Path(id): Path<Uuid>,
    headers: HeaderMap,
    Json(body): Json<SeekLease>,
) -> Result<Response, ApiError> {
    operate(&s, &headers, Operation::Seek(id, body.index)).await
}
#[utoipa::path(delete,path="/v2/playback/leases/{id}",params(("id" = Uuid, Path)),responses((status=200,body=super::response::Data<crate::playback::PlaybackLease>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn release_lease(
    State(s): State<Arc<AppState>>,
    Path(id): Path<Uuid>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    operate(&s, &headers, Operation::Release(id)).await
}
#[utoipa::path(post,path="/v2/playback/leases/{id}/keys",request_body=SegmentKeys,params(("id" = Uuid, Path)),responses((status=200,body=super::response::Data<crate::playback::SegmentKeyGrant>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn segment_keys(
    State(s): State<Arc<AppState>>,
    Path(id): Path<Uuid>,
    headers: HeaderMap,
    Json(body): Json<SegmentKeys>,
) -> Result<Response, ApiError> {
    let (token, fingerprint) = credentials(&headers)?;
    Ok(response::json(
        s.playback
            .keys(token, fingerprint, id, body.start, body.count)
            .await?,
    ))
}
async fn operate(s: &AppState, headers: &HeaderMap, op: Operation) -> Result<Response, ApiError> {
    let (token, fingerprint) = credentials(headers)?;
    Ok(response::json(
        s.playback.operate(token, fingerprint, op).await?,
    ))
}
fn credentials(headers: &HeaderMap) -> Result<(&str, &str), ApiError> {
    let token =
        cookie(headers, "ppm_session").ok_or_else(|| ApiError::unauthorized("播放会话不存在"))?;
    let fingerprint = headers
        .get("x-media-fingerprint")
        .and_then(|h| h.to_str().ok())
        .ok_or_else(|| ApiError::bad_request("缺少设备摘要"))?;
    Ok((token, fingerprint))
}
#[utoipa::path(get,path="/v2/admin/risk",responses((status=200,body=super::response::Data<crate::risk::RiskSnapshot>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn risk_snapshot(
    State(s): State<Arc<AppState>>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    authorize(&s, &headers).await?;
    Ok(response::json(s.playback.store().admin_snapshot().await?))
}
#[utoipa::path(post,path="/v2/admin/risk/sessions/{id}/revoke",params(("id" = Uuid, Path)),responses((status=200,body=super::response::Data<serde_json::Value>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn revoke_session(
    State(s): State<Arc<AppState>>,
    Path(id): Path<Uuid>,
    headers: HeaderMap,
) -> Result<Response, ApiError> {
    authorize(&s, &headers).await?;
    s.playback.store().revoke_session(id).await?;
    Ok(response::json(serde_json::json!({"revoked":true})))
}
#[utoipa::path(patch,path="/v2/admin/risk/devices/{device}",request_body=DeviceBlock,params(("device" = String, Path)),responses((status=200,body=super::response::Data<serde_json::Value>), (status=400,body=super::error::Problem), (status=401,body=super::error::Problem), (status=403,body=super::error::Problem), (status=410,body=super::error::Problem), (status=429,body=super::error::Problem), (status=503,body=super::error::Problem)))]
pub async fn set_device_block(
    State(s): State<Arc<AppState>>,
    Path(device): Path<String>,
    headers: HeaderMap,
    Json(body): Json<DeviceBlock>,
) -> Result<Response, ApiError> {
    authorize(&s, &headers).await?;
    if device.len() != 64 || !device.is_ascii() {
        return Err(ApiError::bad_request("无效设备编号"));
    }
    let bytes = device
        .as_bytes()
        .chunks_exact(2)
        .map(|b| u8::from_str_radix(std::str::from_utf8(b).unwrap_or(""), 16))
        .collect::<Result<Vec<_>, _>>()
        .map_err(|_| ApiError::bad_request("无效设备编号"))?;
    s.playback.store().set_block(&bytes, body.blocked).await?;
    Ok(response::json(serde_json::json!({"blocked":body.blocked})))
}
