//! PostgreSQL is the serialization point for authorization, takeover and revoke.
use crate::{
    crypto::DeviceJwk,
    media_format::MediaManifest,
    playback::{PlaybackError, PlaybackLease, SessionCreated, jwk_thumbprint},
    risk::{RiskAction, RiskDecision, RiskFacts, RiskRules, decide, refill},
};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use rand::Rng;
use sha2::{Digest, Sha256};
use sqlx::{FromRow, PgPool, Postgres, Transaction};
use time::{Duration, OffsetDateTime};
use uuid::Uuid;

#[derive(Clone)]
pub struct PlaybackRepository {
    pool: PgPool,
    rules: RiskRules,
}
#[derive(Clone, Copy)]
pub enum Operation {
    Start(Uuid),
    Renew(Uuid),
    Seek(Uuid, u32),
    Grant(Uuid, u32, u32),
    Release(Uuid),
}
#[derive(FromRow)]
struct Session {
    session_id: Uuid,
    device: Vec<u8>,
    fingerprint_hash: Vec<u8>,
    public_jwk: serde_json::Value,
}
#[derive(FromRow)]
struct Device {
    audio_tokens: f64,
    budget_at: OffsetDateTime,
    verified_at: OffsetDateTime,
    cooldown_until: OffsetDateTime,
    blocked: bool,
}
#[derive(FromRow)]
struct Lease {
    lease_id: Uuid,
    asset_id: Uuid,
    authorization_epoch: i64,
    anchor_ms: i64,
    anchor_at: OffsetDateTime,
    expires_at: OffsetDateTime,
}
pub struct AuthorizedPlayback {
    pub lease: PlaybackLease,
    pub public_jwk: serde_json::Value,
    pub encrypted_key: Vec<u8>,
    pub key_nonce: Vec<u8>,
    pub master_key_version: i32,
}
fn millis(t: OffsetDateTime) -> i64 {
    (t.unix_timestamp_nanos() / 1_000_000) as i64
}

impl PlaybackRepository {
    pub fn new(pool: PgPool, rules: RiskRules) -> Self {
        Self { pool, rules }
    }
    /// Count completed verification attempts with other authorization requests.
    /// Provider outages never call this method and do not penalize the device.
    pub async fn record_verification_attempt(
        &self,
        hash: &[u8],
        fingerprint: &[u8],
    ) -> Result<(), PlaybackError> {
        let mut tx = self.pool.begin().await?;
        let session = find_session(&mut tx, hash).await?;
        let state = lock_device(&mut tx, &session.device).await?;
        let session = find_session(&mut tx, hash).await?;
        if session.fingerprint_hash != fingerprint {
            return Err(PlaybackError::InvalidSession);
        }
        let now = db_now(&mut tx).await?;
        sqlx::query("INSERT INTO media.risk_events(device,session_id,action,reason) VALUES($1,$2,'request','verification')").bind(&session.device).bind(session.session_id).execute(&mut *tx).await?;
        let requests:i64=sqlx::query_scalar("SELECT count(*) FROM media.risk_events WHERE session_id=$1 AND created_at>$2 AND action IN ('request','start','seek','release')").bind(session.session_id).bind(now-Duration::minutes(1)).fetch_one(&mut *tx).await?;
        let decision = decide(
            &self.rules,
            &RiskFacts {
                blocked: state.blocked,
                cooldown_until: millis(state.cooldown_until),
                requests,
                ..Default::default()
            },
            millis(now),
        );
        if !decision.allowed() {
            let denied = self
                .record_decision(&mut tx, &session.device, session.session_id, decision, now)
                .await?;
            tx.commit().await?;
            return Err(PlaybackError::Denied(denied));
        }
        tx.commit().await?;
        Ok(())
    }
    pub async fn create_session(
        &self,
        jwk: DeviceJwk,
        fingerprint: Vec<u8>,
        ip: Vec<u8>,
    ) -> Result<SessionCreated, PlaybackError> {
        let device = jwk_thumbprint(&jwk);
        let mut tx = self.pool.begin().await?;
        sqlx::query("SELECT pg_advisory_xact_lock(hashtextextended(encode($1::bytea,'hex'),0))")
            .bind(&ip)
            .execute(&mut *tx)
            .await?;
        sqlx::query("INSERT INTO media.risk_devices(device, audio_tokens) VALUES($1, $2) ON CONFLICT DO NOTHING")
            .bind(&device)
            .bind(self.rules.bucket_capacity)
            .execute(&mut *tx)
            .await?;
        let state = lock_device(&mut tx, &device).await?;
        let now = db_now(&mut tx).await?;
        let sessions:i64=sqlx::query_scalar("SELECT count(*) FROM media.playback_sessions WHERE device=$1 AND created_at>GREATEST($2,$3)")
            .bind(&device).bind(now-Duration::minutes(10)).bind(state.verified_at).fetch_one(&mut *tx).await?;
        let devices:i64=sqlx::query_scalar("SELECT count(DISTINCT device) FROM media.playback_sessions WHERE ip_hash=$1 AND created_at>$2")
            .bind(&ip).bind(now-Duration::minutes(10)).fetch_one(&mut *tx).await?;
        let known_ip_device:bool=sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM media.playback_sessions WHERE ip_hash=$1 AND device=$2 AND created_at>$3)")
            .bind(&ip).bind(&device).bind(now-Duration::minutes(10)).fetch_one(&mut *tx).await?;
        let mut token = [0; 32];
        rand::rng().fill_bytes(&mut token);
        let id = Uuid::new_v4();
        let expires = now + Duration::hours(12);
        sqlx::query("INSERT INTO media.playback_sessions(session_id,session_hash,device,fingerprint_hash,ip_hash,public_jwk,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7)")
            .bind(id).bind(Sha256::digest(token).to_vec()).bind(&device).bind(fingerprint).bind(ip).bind(serde_json::to_value(jwk)?).bind(expires).execute(&mut *tx).await?;
        let pending:bool=sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM media.playback_challenges WHERE device=$1 AND NOT consumed)").bind(&device).fetch_one(&mut *tx).await?;
        let facts = RiskFacts {
            blocked: state.blocked,
            cooldown_until: millis(state.cooldown_until),
            device_sessions: sessions + 1,
            ip_devices: if state.verified_at > now - Duration::minutes(10) || known_ip_device {
                0
            } else {
                devices + 1
            },
            challenge_pending: pending,
            ..Default::default()
        };
        let decision = decide(&self.rules, &facts, millis(now));
        let decision = self
            .record_decision(&mut tx, &device, id, decision, now)
            .await?;
        tx.commit().await?;
        Ok(SessionCreated {
            session_id: id,
            expires_at: millis(expires),
            decision,
            cookie_token: URL_SAFE_NO_PAD.encode(token),
        })
    }

    pub async fn operate(
        &self,
        hash: &[u8],
        fingerprint: &[u8],
        operation: Operation,
    ) -> Result<AuthorizedPlayback, PlaybackError> {
        let mut tx = self.pool.begin().await?;
        let session = find_session(&mut tx, hash).await?;
        let state = lock_device(&mut tx, &session.device).await?;
        let session = find_session(&mut tx, hash).await?;
        if session.fingerprint_hash != fingerprint {
            return Err(PlaybackError::InvalidSession);
        }
        let now = db_now(&mut tx).await?;
        let (asset, lease_id) = match operation {
            Operation::Start(asset) => (asset, None),
            Operation::Renew(id)
            | Operation::Seek(id, _)
            | Operation::Grant(id, _, _)
            | Operation::Release(id) => {
                let asset:Option<Uuid>=sqlx::query_scalar("SELECT asset_id FROM media.playback_leases WHERE lease_id=$1 AND session_id=$2 AND NOT revoked")
                    .bind(id).bind(session.session_id).fetch_optional(&mut *tx).await?;
                (asset.ok_or(PlaybackError::Revoked)?, Some(id))
            }
        };
        let track: Option<(i64, bool)> = sqlx::query_as(
            "SELECT authorization_epoch,enabled FROM media.tracks WHERE asset_id=$1 FOR SHARE",
        )
        .bind(asset)
        .fetch_optional(&mut *tx)
        .await?;
        let epoch = match track {
            Some((epoch, true)) => epoch,
            _ => return Err(PlaybackError::Revoked),
        };
        let record=sqlx::query_as::<_,super::AssetRecord>("SELECT asset_id,manifest_sha256,manifest,encrypted_key,key_nonce,master_key_version FROM media.assets WHERE asset_id=$1")
            .bind(asset).fetch_one(&mut *tx).await?;
        let manifest: MediaManifest =
            serde_json::from_value(record.manifest.ok_or(PlaybackError::Revoked)?)?;
        let action = match operation {
            Operation::Start(_) => "start",
            Operation::Seek(_, _) => "seek",
            Operation::Release(_) => "release",
            _ => "request",
        };
        sqlx::query("INSERT INTO media.risk_events(device,session_id,asset_id,action,reason) VALUES($1,$2,$3,$4,'request')")
            .bind(&session.device).bind(session.session_id).bind(asset).bind(action).execute(&mut *tx).await?;
        let counts:(i64,i64,i64)=sqlx::query_as("SELECT count(*) FILTER(WHERE session_id=$2),count(*) FILTER(WHERE action='seek' AND created_at>$4),count(DISTINCT asset_id) FILTER(WHERE action='start' AND created_at>$4) FROM media.risk_events WHERE device=$1 AND created_at>$3 AND action IN ('request','start','seek','release')")
            .bind(&session.device).bind(session.session_id).bind(now-Duration::minutes(1)).bind(state.verified_at).fetch_one(&mut *tx).await?;
        let pending:bool=sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM media.playback_challenges WHERE device=$1 AND NOT consumed)").bind(&session.device).fetch_one(&mut *tx).await?;
        let facts = RiskFacts {
            blocked: state.blocked,
            cooldown_until: millis(state.cooldown_until),
            requests: counts.0,
            seeks: counts.1,
            tracks: counts.2,
            challenge_pending: pending,
            ..Default::default()
        };
        let decision = decide(&self.rules, &facts, millis(now));
        if !decision.allowed() && !matches!(operation, Operation::Release(_)) {
            let denied = self
                .record_decision(&mut tx, &session.device, session.session_id, decision, now)
                .await?;
            tx.commit().await?;
            return Err(PlaybackError::Denied(denied));
        }
        let mut lease = if let Some(id) = lease_id {
            sqlx::query_as::<_,Lease>("SELECT lease_id,asset_id,authorization_epoch,anchor_ms,anchor_at,expires_at FROM media.playback_leases WHERE lease_id=$1 AND session_id=$2 AND NOT revoked FOR UPDATE")
                .bind(id).bind(session.session_id).fetch_optional(&mut *tx).await?.ok_or(PlaybackError::Revoked)?
        } else {
            sqlx::query(
                "UPDATE media.playback_leases SET revoked=TRUE WHERE device=$1 AND NOT revoked",
            )
            .bind(&session.device)
            .execute(&mut *tx)
            .await?;
            let id = Uuid::new_v4();
            let expires = now + Duration::seconds(30);
            sqlx::query("INSERT INTO media.playback_leases(lease_id,session_id,device,asset_id,authorization_epoch,anchor_ms,anchor_at,expires_at) VALUES($1,$2,$3,$4,$5,0,$6,$7)")
                .bind(id).bind(session.session_id).bind(&session.device).bind(asset).bind(epoch).bind(now).bind(expires).execute(&mut *tx).await?;
            Lease {
                lease_id: id,
                asset_id: asset,
                authorization_epoch: epoch,
                anchor_ms: 0,
                anchor_at: now,
                expires_at: expires,
            }
        };
        if lease.expires_at <= now || lease.authorization_epoch != epoch {
            return Err(PlaybackError::Revoked);
        }
        match operation {
            Operation::Seek(_, index) => {
                if index as usize >= manifest.segments.len() {
                    tx.commit().await?;
                    return Err(PlaybackError::InvalidRequest);
                }
                let segment = manifest
                    .segments
                    .get(index as usize)
                    .ok_or(PlaybackError::InvalidRequest)?;
                lease.anchor_ms = segment.start_ms as i64;
                lease.anchor_at = now;
                sqlx::query(
                    "UPDATE media.playback_leases SET anchor_ms=$2,anchor_at=$3 WHERE lease_id=$1",
                )
                .bind(lease.lease_id)
                .bind(lease.anchor_ms)
                .bind(now)
                .execute(&mut *tx)
                .await?;
            }
            Operation::Grant(_, start, count) => {
                if count == 0
                    || count > 4
                    || start
                        .checked_add(count)
                        .is_none_or(|end| end as usize > manifest.segments.len())
                {
                    tx.commit().await?;
                    return Err(PlaybackError::InvalidRequest);
                }
                let segments = &manifest.segments[start as usize..(start + count) as usize];
                let window_start = lease.anchor_ms as u64;
                let elapsed = (now - lease.anchor_at).whole_milliseconds().max(0) as u64;
                if segments[0].start_ms < window_start
                    || segments.last().expect("nonempty").end_ms > window_start + elapsed + 24_000
                    || segments.last().expect("nonempty").end_ms - segments[0].start_ms > 24_000
                {
                    tx.commit().await?;
                    return Err(PlaybackError::Denied(RiskDecision::new(
                        RiskAction::Cooldown,
                        "authorization_window",
                        Some(millis(now) + 1000),
                    )));
                }
                let mut cost = 0.0;
                for segment in segments {
                    let existed:bool=sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM media.segment_grants WHERE device=$1 AND asset_id=$2 AND asset_version=$3 AND segment_index=$4)")
                        .bind(&session.device).bind(asset).bind(manifest.asset_version).bind(segment.index as i32).fetch_one(&mut *tx).await?;
                    if !existed {
                        cost += (segment.end_ms - segment.start_ms) as f64 / 1000.0;
                    }
                }
                let tokens = refill(
                    state.audio_tokens,
                    (now - state.budget_at).as_seconds_f64(),
                    &self.rules,
                );
                if cost > tokens + 0.000_001 {
                    let retry = millis(now)
                        + (((cost - tokens) / self.rules.refill_per_second) * 1000.0).ceil() as i64;
                    let denied = self
                        .record_decision(
                            &mut tx,
                            &session.device,
                            session.session_id,
                            RiskDecision::new(RiskAction::Cooldown, "audio_budget", Some(retry)),
                            now,
                        )
                        .await?;
                    tx.commit().await?;
                    return Err(PlaybackError::Denied(denied));
                }
                sqlx::query(
                    "UPDATE media.risk_devices SET audio_tokens=$2,budget_at=$3 WHERE device=$1",
                )
                .bind(&session.device)
                .bind((tokens - cost).max(0.0))
                .bind(now)
                .execute(&mut *tx)
                .await?;
                for segment in segments {
                    sqlx::query("INSERT INTO media.segment_grants(device,asset_id,asset_version,segment_index) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING")
                        .bind(&session.device).bind(asset).bind(manifest.asset_version).bind(segment.index as i32).execute(&mut *tx).await?;
                }
            }
            Operation::Release(_) => {
                sqlx::query("UPDATE media.playback_leases SET revoked=TRUE WHERE lease_id=$1")
                    .bind(lease.lease_id)
                    .execute(&mut *tx)
                    .await?;
            }
            _ => {}
        }
        if matches!(operation, Operation::Renew(_)) {
            lease.expires_at = now + Duration::seconds(30);
            sqlx::query("UPDATE media.playback_leases SET expires_at=$2 WHERE lease_id=$1")
                .bind(lease.lease_id)
                .bind(lease.expires_at)
                .execute(&mut *tx)
                .await?;
        }
        let result = AuthorizedPlayback {
            lease: PlaybackLease {
                lease_id: lease.lease_id,
                asset_id: lease.asset_id,
                asset_version: manifest.asset_version,
                expires_at: millis(lease.expires_at),
                server_time: millis(now),
                anchor_ms: lease.anchor_ms as u64,
                manifest,
            },
            public_jwk: session.public_jwk,
            encrypted_key: record.encrypted_key,
            key_nonce: record.key_nonce,
            master_key_version: record.master_key_version,
        };
        tx.commit().await?;
        Ok(result)
    }

    async fn record_decision(
        &self,
        tx: &mut Transaction<'_, Postgres>,
        device: &[u8],
        session: Uuid,
        mut decision: RiskDecision,
        now: OffsetDateTime,
    ) -> Result<RiskDecision, PlaybackError> {
        if decision.allowed() {
            return Ok(decision);
        }
        let violation = !matches!(
            decision.reason.as_str(),
            "challenge_pending" | "device_blocked" | "device_cooldown"
        );
        sqlx::query("INSERT INTO media.risk_events(device,session_id,action,reason,violation) VALUES($1,$2,'decision',$3,$4)").bind(device).bind(session).bind(&decision.reason).bind(violation).execute(&mut **tx).await?;
        let violations:i64=sqlx::query_scalar("SELECT count(*) FROM media.risk_events WHERE device=$1 AND violation AND created_at>GREATEST($2,(SELECT verified_at FROM media.risk_devices WHERE device=$1))").bind(device).bind(now-Duration::minutes(10)).fetch_one(&mut **tx).await?;
        if violation && violations >= self.rules.repeat_violations {
            decision = RiskDecision::new(
                RiskAction::Cooldown,
                "repeated_violations",
                Some(millis(now + Duration::minutes(15))),
            );
        }
        if decision.action == RiskAction::Cooldown {
            let until = OffsetDateTime::from_unix_timestamp_nanos(
                i128::from(decision.retry_at.unwrap_or(millis(now) + 60_000)) * 1_000_000,
            )
            .map_err(|_| PlaybackError::InvalidRequest)?;
            sqlx::query("UPDATE media.risk_devices SET cooldown_until=GREATEST(cooldown_until,$2),restriction_reason=$3 WHERE device=$1").bind(device).bind(until).bind(&decision.reason).execute(&mut **tx).await?;
        }
        if decision.action == RiskAction::ChallengeRequired {
            let id:Uuid=sqlx::query_scalar("INSERT INTO media.playback_challenges(challenge_id,session_id,device) VALUES($1,$2,$3) ON CONFLICT(session_id) DO UPDATE SET challenge_id=CASE WHEN media.playback_challenges.expires_at<clock_timestamp() OR media.playback_challenges.consumed THEN EXCLUDED.challenge_id ELSE media.playback_challenges.challenge_id END,expires_at=CASE WHEN media.playback_challenges.expires_at<clock_timestamp() OR media.playback_challenges.consumed THEN EXCLUDED.expires_at ELSE media.playback_challenges.expires_at END,consumed=FALSE RETURNING challenge_id")
                .bind(Uuid::new_v4()).bind(session).bind(device).fetch_one(&mut **tx).await?;
            decision.challenge_id = Some(id);
        }
        sqlx::query("UPDATE media.risk_events SET resolution=$3 WHERE device=$1 AND session_id=$2 AND action='decision' AND event_id=(SELECT max(event_id) FROM media.risk_events WHERE device=$1 AND session_id=$2)").bind(device).bind(session).bind(match decision.action {RiskAction::Allow=>"allow",RiskAction::ChallengeRequired=>"challenge_required",RiskAction::Cooldown=>"cooldown",RiskAction::Blocked=>"blocked"}).execute(&mut **tx).await?;
        Ok(decision)
    }

    pub async fn challenge_context(
        &self,
        hash: &[u8],
        fingerprint: &[u8],
        id: Uuid,
    ) -> Result<(), PlaybackError> {
        let valid:bool=sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM media.playback_challenges c JOIN media.playback_sessions s USING(session_id) WHERE s.session_hash=$1 AND s.fingerprint_hash=$2 AND NOT s.revoked AND s.expires_at>clock_timestamp() AND c.challenge_id=$3 AND c.device=s.device AND NOT c.consumed AND c.expires_at>clock_timestamp())")
            .bind(hash).bind(fingerprint).bind(id).fetch_one(&self.pool).await?;
        if valid {
            Ok(())
        } else {
            Err(PlaybackError::InvalidChallenge)
        }
    }
    pub async fn consume_challenge(
        &self,
        hash: &[u8],
        fingerprint: &[u8],
        id: Uuid,
    ) -> Result<(), PlaybackError> {
        let mut tx = self.pool.begin().await?;
        let session = find_session(&mut tx, hash).await?;
        lock_device(&mut tx, &session.device).await?;
        let session = find_session(&mut tx, hash).await?;
        if session.fingerprint_hash != fingerprint {
            return Err(PlaybackError::InvalidChallenge);
        }
        let used=sqlx::query("UPDATE media.playback_challenges SET consumed=TRUE WHERE challenge_id=$1 AND session_id=$2 AND device=$3 AND NOT consumed AND expires_at>clock_timestamp()")
            .bind(id).bind(session.session_id).bind(&session.device).execute(&mut *tx).await?.rows_affected();
        if used != 1 {
            return Err(PlaybackError::InvalidChallenge);
        }
        sqlx::query("UPDATE media.playback_challenges SET consumed=TRUE WHERE device=$1")
            .bind(&session.device)
            .execute(&mut *tx)
            .await?;
        sqlx::query("UPDATE media.risk_devices SET verified_at=clock_timestamp() WHERE device=$1")
            .bind(&session.device)
            .execute(&mut *tx)
            .await?;
        tx.commit().await?;
        Ok(())
    }
    pub async fn admin_snapshot(&self) -> Result<crate::risk::RiskSnapshot, sqlx::Error> {
        let events:Vec<(serde_json::Value,)>=sqlx::query_as("SELECT jsonb_build_object('eventId',event_id,'device',encode(device,'hex'),'sessionId',session_id,'reason',reason,'action',COALESCE(NULLIF(resolution,''),action),'createdAt',created_at) FROM media.risk_events WHERE action='decision' ORDER BY event_id DESC LIMIT 200").fetch_all(&self.pool).await?;
        let devices:Vec<(serde_json::Value,)>=sqlx::query_as("SELECT jsonb_build_object('device',encode(device,'hex'),'blocked',blocked,'cooldownUntil',cooldown_until,'audioTokens',audio_tokens,'reason',restriction_reason) FROM media.risk_devices WHERE blocked OR cooldown_until>clock_timestamp() ORDER BY cooldown_until DESC LIMIT 200").fetch_all(&self.pool).await?;
        let sessions:Vec<(serde_json::Value,)>=sqlx::query_as("SELECT jsonb_build_object('sessionId',session_id,'device',encode(device,'hex'),'revoked',revoked,'expiresAt',expires_at,'createdAt',created_at) FROM media.playback_sessions ORDER BY created_at DESC LIMIT 200").fetch_all(&self.pool).await?;
        serde_json::from_value(
            serde_json::json!({"events":events.into_iter().map(|v|v.0).collect::<Vec<_>>(),"devices":devices.into_iter().map(|v|v.0).collect::<Vec<_>>(),"sessions":sessions.into_iter().map(|v|v.0).collect::<Vec<_>>()}),
        ).map_err(|e|sqlx::Error::Decode(Box::new(e)))
    }
    pub async fn revoke_session(&self, id: Uuid) -> Result<(), PlaybackError> {
        let mut tx = self.pool.begin().await?;
        let device: Option<Vec<u8>> =
            sqlx::query_scalar("SELECT device FROM media.playback_sessions WHERE session_id=$1")
                .bind(id)
                .fetch_optional(&mut *tx)
                .await?;
        let device = device.ok_or(PlaybackError::InvalidSession)?;
        lock_device(&mut tx, &device).await?;
        sqlx::query("UPDATE media.playback_sessions SET revoked=TRUE WHERE session_id=$1")
            .bind(id)
            .execute(&mut *tx)
            .await?;
        sqlx::query("UPDATE media.playback_leases SET revoked=TRUE WHERE session_id=$1")
            .bind(id)
            .execute(&mut *tx)
            .await?;
        tx.commit().await?;
        Ok(())
    }
    pub async fn set_block(&self, device: &[u8], blocked: bool) -> Result<(), PlaybackError> {
        let mut tx = self.pool.begin().await?;
        lock_device(&mut tx, device).await?;
        sqlx::query("UPDATE media.risk_devices SET blocked=$2,cooldown_until='epoch',verified_at=clock_timestamp(),restriction_reason=CASE WHEN $2 THEN 'admin_block' ELSE 'none' END WHERE device=$1").bind(device).bind(blocked).execute(&mut *tx).await?;
        sqlx::query("UPDATE media.playback_challenges SET consumed=TRUE WHERE device=$1")
            .bind(device)
            .execute(&mut *tx)
            .await?;
        if blocked {
            sqlx::query("UPDATE media.playback_leases SET revoked=TRUE WHERE device=$1")
                .bind(device)
                .execute(&mut *tx)
                .await?;
        }
        sqlx::query("INSERT INTO media.risk_events(device,action,reason) VALUES($1,'admin',$2)")
            .bind(device)
            .bind(if blocked {
                "admin_block"
            } else {
                "admin_release"
            })
            .execute(&mut *tx)
            .await?;
        tx.commit().await?;
        Ok(())
    }
    pub async fn maintain(&self) -> Result<(), sqlx::Error> {
        sqlx::query(
            "DELETE FROM media.risk_events WHERE created_at<clock_timestamp()-interval '7 days'",
        )
        .execute(&self.pool)
        .await?;
        sqlx::query("DELETE FROM media.playback_sessions WHERE expires_at<clock_timestamp()-interval '7 days'").execute(&self.pool).await?;
        Ok(())
    }
}
async fn lock_device(
    tx: &mut Transaction<'_, Postgres>,
    device: &[u8],
) -> Result<Device, sqlx::Error> {
    sqlx::query_as("SELECT audio_tokens,budget_at,verified_at,cooldown_until,blocked FROM media.risk_devices WHERE device=$1 FOR UPDATE").bind(device).fetch_one(&mut **tx).await
}
async fn find_session(
    tx: &mut Transaction<'_, Postgres>,
    hash: &[u8],
) -> Result<Session, PlaybackError> {
    sqlx::query_as("SELECT session_id,device,fingerprint_hash,public_jwk FROM media.playback_sessions WHERE session_hash=$1 AND NOT revoked AND expires_at>clock_timestamp()").bind(hash).fetch_optional(&mut **tx).await?.ok_or(PlaybackError::InvalidSession)
}
async fn db_now(tx: &mut Transaction<'_, Postgres>) -> Result<OffsetDateTime, sqlx::Error> {
    sqlx::query_scalar("SELECT clock_timestamp()")
        .fetch_one(&mut **tx)
        .await
}
