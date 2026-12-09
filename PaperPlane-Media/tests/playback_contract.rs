use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use paperplane_media::{
    crypto::{AssetKey, DeviceJwk, KeyVault},
    media_format::{AudioFormat, MediaManifest, MediaSegment},
    persistence::{MediaRepository, NewAsset, NewTrack, TrackPatch, playback::Operation},
    playback::{CreateSession, PlaybackError, PlaybackService, jwk_thumbprint},
    risk::{RiskAction, RiskRules},
};
use rsa::{RsaPrivateKey, RsaPublicKey, traits::PublicKeyParts};
use sqlx::PgPool;
use uuid::Uuid;

fn jwk() -> DeviceJwk {
    let private = RsaPrivateKey::new(&mut rand::rng(), 2048).unwrap();
    let public = RsaPublicKey::from(&private);
    DeviceJwk {
        kty: "RSA".into(),
        alg: "RSA-OAEP-256".into(),
        e: "AQAB".into(),
        n: URL_SAFE_NO_PAD.encode(public.n().to_be_bytes()),
    }
}
async fn fixture(pool: PgPool) -> (PlaybackService, DeviceJwk, Uuid, MediaRepository) {
    let repository = MediaRepository::new(pool);
    let vault = KeyVault::new([9; 32], 1);
    let asset = Uuid::new_v4();
    let protected = vault
        .protect(asset, &AssetKey::from_bytes([42; 32]))
        .unwrap();
    let manifest = MediaManifest {
        protocol: "PPM2".into(),
        asset_id: asset,
        asset_version: Uuid::new_v4(),
        audio_format: AudioFormat::Mp3,
        container: "fmp4".into(),
        sample_rate: 44100,
        sample_count: 7938000,
        priming_samples: 0,
        padding_samples: 0,
        init_path: "assets/test.init".into(),
        init_sha256: "0".repeat(64),
        init_size: 0,
        duration_ms: 180_000,
        plaintext_size: 300,
        segments: (0..30)
            .map(|i| MediaSegment {
                index: i,
                start_ms: u64::from(i) * 6000,
                decode_start_ms: f64::from(i) * 6000.0,
                end_ms: u64::from(i + 1) * 6000,
                byte_offset: u64::from(i) * 10,
                byte_length: 10,
                cipher_path: format!("assets/{i:064x}.pp2"),
                sha256: format!("{i:064x}"),
                nonce: URL_SAFE_NO_PAD.encode([0; 12]),
            })
            .collect(),
    };
    repository
        .publish(
            &NewAsset {
                asset_id: asset,
                manifest_sha256: format!("{:064x}", 1),
                manifest: serde_json::to_value(manifest).unwrap(),
                encrypted_key: protected.ciphertext,
                key_nonce: protected.nonce.to_vec(),
                master_key_version: 1,
            },
            &NewTrack {
                music_key: Some(1),
                asset_id: asset,
                title: "song".into(),
                artist: "artist".into(),
                audio_format: AudioFormat::Mp3,
                cover_path: None,
                lyric_path: None,
                sort_order: 0,
                enabled: true,
            },
        )
        .await
        .unwrap();
    (
        PlaybackService::new(repository.clone(), vault, [7; 32], RiskRules::default()),
        jwk(),
        asset,
        repository,
    )
}
async fn session(
    service: &PlaybackService,
    jwk: &DeviceJwk,
) -> paperplane_media::playback::SessionCreated {
    service
        .create_session(
            CreateSession {
                device_public_key: jwk.clone(),
                fingerprint_sha256: "00".repeat(32),
                fingerprint_version: 1,
            },
            "192.0.2.1",
        )
        .await
        .unwrap()
}
#[sqlx::test(migrations = "./migrations")]
async fn concurrent_duplicates_consume_once_and_takeover_revokes(pool: PgPool) {
    let (service, jwk, asset, repo) = fixture(pool).await;
    let s = session(&service, &jwk).await;
    let lease = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    let mut requests = Vec::new();
    for _ in 0..30 {
        let service = service.clone();
        let token = s.cookie_token.clone();
        requests.push(tokio::spawn(async move {
            service
                .keys(&token, &"00".repeat(32), lease.lease_id, 0, 4)
                .await
        }));
    }
    for request in requests {
        let grant = request.await.unwrap().unwrap();
        assert_eq!(grant.keys.len(), 4);
        assert!(grant.expires_at - grant.server_time <= 30_000);
    }
    let tokens: f64 = sqlx::query_scalar("SELECT audio_tokens FROM media.risk_devices")
        .fetch_one(repo.pool())
        .await
        .unwrap();
    let capacity = RiskRules::default().bucket_capacity;
    assert!((capacity - 24.0..capacity - 20.0).contains(&tokens));
    let replacement = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    assert_ne!(replacement.lease_id, lease.lease_id);
    assert!(matches!(
        service
            .keys(&s.cookie_token, &"00".repeat(32), lease.lease_id, 0, 1)
            .await,
        Err(PlaybackError::Revoked)
    ));
}
#[sqlx::test(migrations = "./migrations")]
async fn budget_survives_new_session_ip_and_verification(pool: PgPool) {
    let (service, jwk, asset, repo) = fixture(pool).await;
    let s = session(&service, &jwk).await;
    let lease = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    sqlx::query("UPDATE media.risk_devices SET audio_tokens=0,budget_at=clock_timestamp()")
        .execute(repo.pool())
        .await
        .unwrap();
    let denied = service
        .keys(&s.cookie_token, &"00".repeat(32), lease.lease_id, 0, 4)
        .await;
    assert!(matches!(denied,Err(PlaybackError::Denied(d)) if d.reason=="audio_budget"));
    let _ = session(&service, &jwk).await;
    let _ = session(&service, &jwk).await;
    let challenged = session(&service, &jwk).await;
    assert_eq!(challenged.decision.action, RiskAction::Cooldown);
    // Admin releases restrictions but does not refill the audio bucket.
    service
        .store()
        .set_block(&jwk_thumbprint(&jwk), false)
        .await
        .unwrap();
    let s = session(&service, &jwk).await;
    let lease = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    assert!(
        matches!(service.keys(&s.cookie_token,&"00".repeat(32),lease.lease_id,10,1).await,Err(PlaybackError::Denied(d)) if d.reason=="authorization_window")
    );
    let tokens: f64 = sqlx::query_scalar("SELECT audio_tokens FROM media.risk_devices")
        .fetch_one(repo.pool())
        .await
        .unwrap();
    assert!(tokens < 6.0);
}
#[sqlx::test(migrations = "./migrations")]
async fn challenge_is_bound_single_use_and_does_not_refill(pool: PgPool) {
    let (service, jwk, _, repo) = fixture(pool).await;
    let _ = session(&service, &jwk).await;
    let _ = session(&service, &jwk).await;
    let _ = session(&service, &jwk).await;
    let challenged = session(&service, &jwk).await;
    assert_eq!(challenged.decision.action, RiskAction::ChallengeRequired);
    let id = challenged.decision.challenge_id.unwrap();
    let (hash, fp) = service
        .credentials(&challenged.cookie_token, &"00".repeat(32))
        .unwrap();
    assert!(
        service
            .store()
            .challenge_context(&hash, &[9; 32], id)
            .await
            .is_err()
    );
    sqlx::query("UPDATE media.risk_devices SET audio_tokens=1")
        .execute(repo.pool())
        .await
        .unwrap();
    service
        .store()
        .consume_challenge(&hash, &fp, id)
        .await
        .unwrap();
    assert!(
        service
            .store()
            .consume_challenge(&hash, &fp, id)
            .await
            .is_err()
    );
    let tokens: f64 = sqlx::query_scalar("SELECT audio_tokens FROM media.risk_devices")
        .fetch_one(repo.pool())
        .await
        .unwrap();
    assert_eq!(tokens, 1.0);
}
#[sqlx::test(migrations = "./migrations")]
async fn disable_reenable_and_admin_revoke_are_authoritative(pool: PgPool) {
    let (service, jwk, asset, repo) = fixture(pool).await;
    let s = session(&service, &jwk).await;
    let lease = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    let patch = |enabled| TrackPatch {
        title: None,
        artist: None,
        sort_order: None,
        enabled: Some(enabled),
    };
    repo.patch_track(1, patch(false)).await.unwrap();
    assert!(matches!(
        service
            .keys(&s.cookie_token, &"00".repeat(32), lease.lease_id, 0, 1)
            .await,
        Err(PlaybackError::Revoked)
    ));
    repo.patch_track(1, patch(true)).await.unwrap();
    assert!(matches!(
        service
            .operate(
                &s.cookie_token,
                &"00".repeat(32),
                Operation::Renew(lease.lease_id)
            )
            .await,
        Err(PlaybackError::Revoked)
    ));
    let fresh = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    service.store().revoke_session(s.session_id).await.unwrap();
    assert!(matches!(
        service
            .keys(&s.cookie_token, &"00".repeat(32), fresh.lease_id, 0, 1)
            .await,
        Err(PlaybackError::InvalidSession)
    ));
}

#[sqlx::test(migrations = "./migrations")]
async fn uncommitted_takedown_serializes_with_key_issuance(pool: PgPool) {
    let (service, jwk, asset, repo) = fixture(pool).await;
    let s = session(&service, &jwk).await;
    let lease = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    let mut tx = repo.pool().begin().await.unwrap();
    sqlx::query("UPDATE media.tracks SET enabled=FALSE,authorization_epoch=authorization_epoch+1 WHERE music_key=1").execute(&mut *tx).await.unwrap();
    let mut request = tokio::spawn(async move {
        service
            .keys(&s.cookie_token, &"00".repeat(32), lease.lease_id, 0, 1)
            .await
    });
    assert!(
        tokio::time::timeout(std::time::Duration::from_millis(100), &mut request)
            .await
            .is_err(),
        "grant must wait for the track mutation"
    );
    tx.commit().await.unwrap();
    assert!(matches!(
        request.await.unwrap(),
        Err(PlaybackError::Revoked)
    ));
    let grants: i64 = sqlx::query_scalar("SELECT count(*) FROM media.segment_grants")
        .fetch_one(repo.pool())
        .await
        .unwrap();
    assert_eq!(grants, 0);
}

#[sqlx::test(migrations = "./migrations")]
async fn invalid_authorization_attempts_count_toward_request_cooldown(pool: PgPool) {
    let (service, jwk, asset, repo) = fixture(pool).await;
    let s = session(&service, &jwk).await;
    let lease = service
        .operate(&s.cookie_token, &"00".repeat(32), Operation::Start(asset))
        .await
        .unwrap();
    for _ in 0..119 {
        assert!(matches!(
            service
                .keys(&s.cookie_token, &"00".repeat(32), lease.lease_id, 0, 0)
                .await,
            Err(PlaybackError::InvalidRequest)
        ));
    }
    assert!(
        matches!(service.keys(&s.cookie_token,&"00".repeat(32),lease.lease_id,0,1).await,Err(PlaybackError::Denied(d)) if d.reason=="request_rate" && d.retry_at.is_some())
    );
    let tokens: f64 = sqlx::query_scalar("SELECT audio_tokens FROM media.risk_devices")
        .fetch_one(repo.pool())
        .await
        .unwrap();
    assert_eq!(tokens, RiskRules::default().bucket_capacity);
}

#[sqlx::test(migrations = "./migrations")]
async fn verification_attempts_are_counted_but_provider_outages_are_not(pool: PgPool) {
    let (service, identity, _, repo) = fixture(pool).await;
    let verifier =
        paperplane_media::playback::ChallengeVerifier::new(String::new(), String::new()).unwrap();
    let s = session(&service, &identity).await;
    let request = paperplane_media::playback::VerifyChallenge {
        challenge_id: Uuid::new_v4(),
        token: "invalid".into(),
    };
    for _ in 0..120 {
        assert!(matches!(
            service
                .verify_challenge(&verifier, &s.cookie_token, &"00".repeat(32), &request)
                .await,
            Err(PlaybackError::InvalidChallenge)
        ));
    }
    assert!(
        matches!(service.verify_challenge(&verifier,&s.cookie_token,&"00".repeat(32),&request).await,Err(PlaybackError::Denied(d)) if d.reason=="request_rate")
    );
    let device = jwk();
    for _ in 0..3 {
        session(&service, &device).await;
    }
    let s = session(&service, &device).await;
    let request = paperplane_media::playback::VerifyChallenge {
        challenge_id: s.decision.challenge_id.unwrap(),
        token: "provider-unavailable".into(),
    };
    assert!(matches!(
        service
            .verify_challenge(&verifier, &s.cookie_token, &"00".repeat(32), &request)
            .await,
        Err(PlaybackError::VerificationUnavailable)
    ));
    let count: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM media.risk_events WHERE session_id=$1 AND action='request'",
    )
    .bind(s.session_id)
    .fetch_one(repo.pool())
    .await
    .unwrap();
    assert_eq!(count, 0);
}
