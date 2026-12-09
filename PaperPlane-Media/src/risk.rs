use serde::{Deserialize, Serialize};
use uuid::Uuid;

#[derive(Debug, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct RiskSnapshot {
    pub events: Vec<RiskEvent>,
    pub devices: Vec<DeviceRestriction>,
    pub sessions: Vec<AdminPlaybackSession>,
}
#[derive(Debug, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct RiskEvent {
    pub event_id: i64,
    pub device: String,
    pub session_id: Option<Uuid>,
    pub reason: String,
    pub action: String,
    pub created_at: String,
}
#[derive(Debug, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct DeviceRestriction {
    pub device: String,
    pub blocked: bool,
    pub cooldown_until: String,
    pub audio_tokens: f64,
    pub reason: String,
}
#[derive(Debug, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct AdminPlaybackSession {
    pub session_id: Uuid,
    pub device: String,
    pub revoked: bool,
    pub expires_at: String,
    pub created_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, utoipa::ToSchema, PartialEq, Eq)]
#[serde(rename_all = "snake_case")]
pub enum RiskAction {
    Allow,
    ChallengeRequired,
    Cooldown,
    Blocked,
}

#[derive(Debug, Clone, Serialize, Deserialize, utoipa::ToSchema)]
#[serde(rename_all = "camelCase")]
pub struct RiskDecision {
    pub action: RiskAction,
    pub reason: String,
    pub retry_at: Option<i64>,
    pub challenge_id: Option<Uuid>,
}
impl RiskDecision {
    pub fn allow() -> Self {
        Self::new(RiskAction::Allow, "allowed", None)
    }
    pub fn new(action: RiskAction, reason: &str, retry_at: Option<i64>) -> Self {
        Self {
            action,
            reason: reason.into(),
            retry_at,
            challenge_id: None,
        }
    }
    pub fn allowed(&self) -> bool {
        self.action == RiskAction::Allow
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(deny_unknown_fields, rename_all = "camelCase")]
pub struct RiskRules {
    pub device_sessions: i64,
    pub ip_devices: i64,
    pub seeks: i64,
    pub tracks: i64,
    pub requests: i64,
    pub bucket_capacity: f64,
    pub refill_per_second: f64,
    pub repeat_violations: i64,
}
impl Default for RiskRules {
    fn default() -> Self {
        Self {
            device_sessions: 3,
            ip_devices: 30,
            seeks: 5,
            tracks: 8,
            requests: 120,
            bucket_capacity: 120.0,
            refill_per_second: 1.25,
            repeat_violations: 3,
        }
    }
}
impl RiskRules {
    pub fn validate(&self) -> anyhow::Result<()> {
        anyhow::ensure!(
            [
                self.device_sessions,
                self.ip_devices,
                self.seeks,
                self.tracks,
                self.requests,
                self.repeat_violations
            ]
            .iter()
            .all(|v| *v > 0),
            "risk thresholds must be positive"
        );
        anyhow::ensure!(
            self.bucket_capacity.is_finite()
                && self.bucket_capacity > 0.0
                && self.bucket_capacity <= 120.0
                && self.refill_per_second.is_finite()
                && self.refill_per_second > 0.0
                && self.refill_per_second <= 1.25,
            "audio budget exceeds security limits"
        );
        Ok(())
    }
}

#[derive(Default)]
pub struct RiskFacts {
    pub blocked: bool,
    pub cooldown_until: i64,
    pub device_sessions: i64,
    pub ip_devices: i64,
    pub seeks: i64,
    pub tracks: i64,
    pub requests: i64,
    pub challenge_pending: bool,
}
pub fn decide(rules: &RiskRules, facts: &RiskFacts, now: i64) -> RiskDecision {
    use RiskAction::*;
    if facts.blocked {
        return RiskDecision::new(Blocked, "device_blocked", None);
    }
    if facts.cooldown_until > now {
        return RiskDecision::new(Cooldown, "device_cooldown", Some(facts.cooldown_until));
    }
    if facts.requests > rules.requests {
        return RiskDecision::new(Cooldown, "request_rate", Some(now + 60_000));
    }
    for (trigger, reason) in [
        (facts.challenge_pending, "challenge_pending"),
        (
            facts.device_sessions > rules.device_sessions,
            "session_burst",
        ),
        (facts.ip_devices > rules.ip_devices, "ip_device_burst"),
        (facts.seeks > rules.seeks, "seek_burst"),
        (facts.tracks > rules.tracks, "track_sweep"),
    ] {
        if trigger {
            return RiskDecision::new(ChallengeRequired, reason, None);
        }
    }
    RiskDecision::allow()
}
pub fn refill(tokens: f64, elapsed_seconds: f64, rules: &RiskRules) -> f64 {
    (tokens + elapsed_seconds.max(0.0) * rules.refill_per_second).min(rules.bucket_capacity)
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn boundaries_and_priority() {
        let r = RiskRules::default();
        r.validate().unwrap();
        let mut f = RiskFacts {
            device_sessions: 3,
            requests: 120,
            ..Default::default()
        };
        assert!(decide(&r, &f, 0).allowed());
        f.device_sessions = 4;
        assert_eq!(decide(&r, &f, 0).reason, "session_burst");
        f.requests = 121;
        assert_eq!(decide(&r, &f, 0).reason, "request_rate");
        f.blocked = true;
        assert_eq!(decide(&r, &f, 0).action, RiskAction::Blocked);
        assert_eq!(refill(0.0, 48.0, &r), 60.0);
        assert_eq!(refill(0.0, 120.0, &r), 120.0);
        assert_eq!(refill(5.0, -1.0, &r), 5.0);
    }
}
