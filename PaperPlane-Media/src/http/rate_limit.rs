use std::sync::{Arc, Mutex};

use sha2::{Digest, Sha256};

#[derive(Clone)]
pub struct RequestLimits {
    uploads: ExclusiveLimiter,
}

impl RequestLimits {
    pub fn production_defaults() -> Self {
        Self {
            uploads: ExclusiveLimiter::default(),
        }
    }

    pub fn acquire_upload(&self, authorization: &str) -> Option<ExclusivePermit> {
        self.uploads.acquire(digest_key(authorization))
    }
}

#[derive(Clone, Default)]
struct ExclusiveLimiter {
    active: Arc<Mutex<Vec<String>>>,
}

impl ExclusiveLimiter {
    fn acquire(&self, key: String) -> Option<ExclusivePermit> {
        let mut active = self.active.lock().expect("upload-limit lock poisoned");
        if active.contains(&key) {
            return None;
        }
        active.push(key.clone());
        Some(ExclusivePermit {
            limiter: self.clone(),
            key,
        })
    }
}

pub struct ExclusivePermit {
    limiter: ExclusiveLimiter,
    key: String,
}

impl Drop for ExclusivePermit {
    fn drop(&mut self) {
        let mut active = self
            .limiter
            .active
            .lock()
            .expect("upload-limit lock poisoned");
        active.retain(|value| value != &self.key);
    }
}

fn digest_key(value: &str) -> String {
    Sha256::digest(value.as_bytes())
        .iter()
        .map(|byte| format!("{byte:02x}"))
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn exclusive_permit_is_released_on_drop() {
        let limiter = ExclusiveLimiter::default();
        let permit = limiter.acquire("administrator".into()).unwrap();
        assert!(limiter.acquire("administrator".into()).is_none());
        drop(permit);
        assert!(limiter.acquire("administrator".into()).is_some());
    }
}
