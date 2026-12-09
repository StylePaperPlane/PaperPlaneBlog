use axum::{
    Json,
    response::{IntoResponse, Response},
};
use http::{HeaderValue, StatusCode, header};
use serde::Serialize;

use crate::{
    auth::AdminAuthError, catalog::PlaylistError, ingest::IngestError, playback::PlaybackError,
    storage::StorageError,
};

#[derive(Debug)]
pub struct ApiError {
    status: StatusCode,
    title: &'static str,
    detail: String,
    decision: Option<crate::risk::RiskDecision>,
}

#[derive(Serialize, utoipa::ToSchema)]
pub struct Problem {
    #[serde(rename = "type")]
    problem_type: String,
    title: String,
    status: u16,
    detail: String,
    reason: String,
    decision: Option<crate::risk::RiskDecision>,
}

impl ApiError {
    pub fn forbidden(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::FORBIDDEN,
            title: "访问被拒绝",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn bad_request(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::BAD_REQUEST,
            title: "请求无效",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn unauthorized(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::UNAUTHORIZED,
            title: "需要认证",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn not_found(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::NOT_FOUND,
            title: "资源不存在",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn conflict(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::CONFLICT,
            title: "资源冲突",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn unprocessable_entity(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::UNPROCESSABLE_ENTITY,
            title: "数据校验失败",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn payload_too_large(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::PAYLOAD_TOO_LARGE,
            title: "上传内容过大",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn too_many_requests(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::TOO_MANY_REQUESTS,
            title: "请求过于频繁",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn range_not_satisfiable(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::RANGE_NOT_SATISFIABLE,
            title: "Range 不可满足",
            detail: detail.into(),
            decision: None,
        }
    }
    pub fn internal(detail: impl Into<String>) -> Self {
        Self {
            status: StatusCode::INTERNAL_SERVER_ERROR,
            title: "媒体服务异常",
            detail: detail.into(),
            decision: None,
        }
    }
}

impl IntoResponse for ApiError {
    fn into_response(self) -> Response {
        if self.status.is_server_error() {
            tracing::error!(status = self.status.as_u16(), "media dependency failure");
        }
        let reason = self
            .decision
            .as_ref()
            .map(|d| d.reason.clone())
            .unwrap_or_else(|| {
                if self.detail.len() <= 64
                    && self
                        .detail
                        .bytes()
                        .all(|b| b.is_ascii_lowercase() || b == b'_')
                {
                    self.detail.clone()
                } else if self.status.is_server_error() {
                    "dependency_unavailable".into()
                } else {
                    "invalid_request".into()
                }
            });
        let retry_after = self
            .decision
            .as_ref()
            .and_then(|d| d.retry_at)
            .map(|retry| {
                ((retry / 1000 - time::OffsetDateTime::now_utc().unix_timestamp()).max(1))
                    .to_string()
            });
        let problem_type = format!("https://media.paperplane.codes/problems/{reason}");
        let mut response = (
            self.status,
            Json(Problem {
                problem_type,
                title: self.title.into(),
                status: self.status.as_u16(),
                detail: if self.status.is_server_error() {
                    "媒体依赖暂时不可用，请稍后重试".into()
                } else {
                    self.detail
                },
                reason,
                decision: self.decision,
            }),
        )
            .into_response();
        response.headers_mut().insert(
            header::CONTENT_TYPE,
            HeaderValue::from_static("application/problem+json"),
        );
        if let Some(retry) = retry_after
            && let Ok(value) = HeaderValue::from_str(&retry)
        {
            response.headers_mut().insert(header::RETRY_AFTER, value);
        }
        response
            .headers_mut()
            .insert(header::CACHE_CONTROL, HeaderValue::from_static("no-store"));
        response
    }
}

impl From<sqlx::Error> for ApiError {
    fn from(error: sqlx::Error) -> Self {
        Self::internal(error.to_string())
    }
}
impl From<std::io::Error> for ApiError {
    fn from(error: std::io::Error) -> Self {
        Self::internal(error.to_string())
    }
}
impl From<StorageError> for ApiError {
    fn from(error: StorageError) -> Self {
        Self::internal(error.to_string())
    }
}
impl From<AdminAuthError> for ApiError {
    fn from(error: AdminAuthError) -> Self {
        match error {
            AdminAuthError::Rejected => Self::unauthorized(error.to_string()),
            _ => Self::internal(error.to_string()),
        }
    }
}
impl From<PlaybackError> for ApiError {
    fn from(error: PlaybackError) -> Self {
        match error {
            PlaybackError::Denied(decision) => Self {
                status: if matches!(
                    decision.action,
                    crate::risk::RiskAction::ChallengeRequired | crate::risk::RiskAction::Blocked
                ) {
                    StatusCode::FORBIDDEN
                } else {
                    StatusCode::TOO_MANY_REQUESTS
                },
                title: "播放受限",
                detail: decision.reason.clone(),
                decision: Some(decision),
            },
            PlaybackError::InvalidSession => Self::unauthorized("session_invalid"),
            PlaybackError::Revoked => Self {
                status: StatusCode::GONE,
                title: "播放已停止",
                detail: "lease_revoked".into(),
                decision: None,
            },
            PlaybackError::InvalidRequest => Self::bad_request("invalid_request"),
            PlaybackError::InvalidChallenge => Self::bad_request("invalid_challenge"),
            _ => Self {
                status: StatusCode::SERVICE_UNAVAILABLE,
                title: "暂时不可用",
                detail: "dependency_unavailable".into(),
                decision: None,
            },
        }
    }
}
impl From<IngestError> for ApiError {
    fn from(error: IngestError) -> Self {
        match &error {
            IngestError::Busy => Self::too_many_requests(error.to_string()),
            IngestError::Timeout | IngestError::Worker => Self::internal("ingest unavailable"),
            IngestError::Archive(
                crate::ingest::ArchiveError::ArchiveTooLarge
                | crate::ingest::ArchiveError::ExtractedTooLarge,
            ) => Self::payload_too_large(error.to_string()),
            IngestError::Database(_) | IngestError::Storage(_) | IngestError::Io(_) => {
                Self::internal(error.to_string())
            }
            _ => Self::bad_request(error.to_string()),
        }
    }
}

impl From<PlaylistError> for ApiError {
    fn from(error: PlaylistError) -> Self {
        match error {
            PlaylistError::InvalidName | PlaylistError::DuplicateTrackIds => {
                Self::bad_request(error.to_string())
            }
            PlaylistError::DuplicateName => Self::conflict(error.to_string()),
            PlaylistError::NotFound => Self::not_found(error.to_string()),
            PlaylistError::UnknownTracks(_) => Self::unprocessable_entity(error.to_string()),
            PlaylistError::Database(_) => Self::internal(error.to_string()),
        }
    }
}
