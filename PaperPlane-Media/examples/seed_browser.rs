//! Test fixtures only. Refuses databases outside the disposable check database.
use paperplane_media::{
    crypto::KeyVault,
    ingest::{MusicPublisher, PublishRequest},
    persistence::MediaRepository,
    storage::LocalObjectStorage,
};
use sqlx::postgres::PgPoolOptions;
use std::io::{Cursor, Write};
use zip::{ZipWriter, write::SimpleFileOptions};
#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let url = std::env::var("DATABASE_URL")?;
    anyhow::ensure!(
        url.ends_with("/media_check")
            && (url.contains("@host.docker.internal:")
                || url.contains("@127.0.0.1:")
                || url.contains("@check-postgres:")),
        "fixture seeding requires isolated media_check"
    );
    let pool = PgPoolOptions::new()
        .max_connections(2)
        .connect(&url)
        .await?;
    sqlx::migrate!().run(&pool).await?;
    // Every run starts a clean, explicitly isolated playback state.
    sqlx::query("TRUNCATE media.risk_devices CASCADE")
        .execute(&pool)
        .await?;
    sqlx::query("DELETE FROM media.tracks WHERE title LIKE 'Fixture %'")
        .execute(&pool)
        .await?;
    sqlx::query("DELETE FROM media.assets a WHERE NOT EXISTS(SELECT 1 FROM media.tracks t WHERE t.asset_id=a.asset_id)").execute(&pool).await?;
    let storage = LocalObjectStorage::new(std::env::var("MEDIA_OBJECT_ROOT")?)?;
    let publisher = MusicPublisher::new(
        MediaRepository::new(pool.clone()),
        storage,
        KeyVault::new([9; 32], 1),
    );
    for format in ["mp3", "flac"] {
        let exists: bool =
            sqlx::query_scalar("SELECT EXISTS(SELECT 1 FROM media.tracks WHERE title=$1)")
                .bind(format!("Fixture {format}"))
                .fetch_one(&pool)
                .await?;
        if exists {
            continue;
        }
        let temp = tempfile::tempdir()?;
        let path = temp.path().join(format!("tone.{format}"));
        let status = tokio::process::Command::new("ffmpeg")
            .args([
                "-nostdin",
                "-v",
                "error",
                "-f",
                "lavfi",
                "-i",
                "sine=frequency=440:duration=90",
                "-y",
            ])
            .arg(&path)
            .status()
            .await?;
        anyhow::ensure!(status.success(), "ffmpeg fixture failed");
        let mut zip = ZipWriter::new(Cursor::new(Vec::new()));
        zip.start_file(format!("tone.{format}"), SimpleFileOptions::default())?;
        zip.write_all(&std::fs::read(path)?)?;
        publisher
            .publish(PublishRequest {
                archive: zip.finish()?.into_inner(),
                music_key: None,
                title: format!("Fixture {format}"),
                artist: "isolated test".into(),
                sort_order: 0,
                enabled: true,
            })
            .await?;
    }
    Ok(())
}
