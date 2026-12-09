use anyhow::{Context, Result, bail};
use base64::{Engine, engine::general_purpose::STANDARD};
use clap::{Parser, Subcommand};
use paperplane_media::{
    crypto::{KeyVault, ProtectedKey},
    persistence::{AssetRecord, MediaRepository},
};
use sqlx::{PgPool, postgres::PgPoolOptions};

#[derive(Parser)]
#[command(
    name = "mediactl",
    about = "PaperPlane Media migration and key operations"
)]
struct Cli {
    #[command(subcommand)]
    command: Command,
}

#[derive(Subcommand)]
enum Command {
    Migrate(DatabaseArgs),
    RotateMasterKey(RotateMasterKey),
    PurgeExpiredSessions(DatabaseArgs),
}

#[derive(clap::Args)]
struct DatabaseArgs {
    #[arg(long, env = "MIGRATION_DATABASE_URL", hide_env_values = true)]
    database_url: String,
}

#[derive(clap::Args)]
struct RotateMasterKey {
    #[arg(long, env = "MIGRATION_DATABASE_URL", hide_env_values = true)]
    database_url: String,
    #[arg(long, env = "MEDIA_MASTER_KEY", hide_env_values = true)]
    from_key: String,
    #[arg(long, env = "MEDIA_MASTER_KEY_VERSION")]
    from_version: i32,
    #[arg(long, env = "MEDIA_NEW_MASTER_KEY", hide_env_values = true)]
    to_key: String,
    #[arg(long, env = "MEDIA_NEW_MASTER_KEY_VERSION")]
    to_version: i32,
}

#[tokio::main]
async fn main() -> Result<()> {
    let cli = Cli::parse();
    match cli.command {
        Command::Migrate(args) => {
            let pool = connect(&args.database_url).await?;
            sqlx::migrate!().run(&pool).await?;
            Ok(())
        }
        Command::RotateMasterKey(args) => rotate_master_key(args).await,
        Command::PurgeExpiredSessions(args) => {
            let repository = MediaRepository::new(connect(&args.database_url).await?);
            println!(
                "purged {} expired sessions",
                repository.purge_expired_sessions().await?
            );
            Ok(())
        }
    }
}

async fn rotate_master_key(args: RotateMasterKey) -> Result<()> {
    if args.to_version <= args.from_version {
        bail!("new master key version must be greater than the old version");
    }
    let pool = connect(&args.database_url).await?;
    let old = KeyVault::new(decode_key(&args.from_key)?, args.from_version);
    let new = KeyVault::new(decode_key(&args.to_key)?, args.to_version);
    let mut tx = pool.begin().await?;
    let assets = sqlx::query_as::<_, AssetRecord>("SELECT asset_id,manifest_sha256,manifest,encrypted_key,key_nonce,master_key_version FROM media.assets WHERE master_key_version=$1 FOR UPDATE")
        .bind(args.from_version).fetch_all(&mut *tx).await?;
    for asset in &assets {
        let nonce: [u8; 12] = asset
            .key_nonce
            .as_slice()
            .try_into()
            .context("invalid stored key nonce")?;
        let key = old.reveal(
            asset.asset_id,
            &ProtectedKey {
                ciphertext: asset.encrypted_key.clone(),
                nonce,
                version: asset.master_key_version,
            },
        )?;
        let protected = new.protect(asset.asset_id, &key)?;
        sqlx::query("UPDATE media.assets SET encrypted_key=$2,key_nonce=$3,master_key_version=$4 WHERE asset_id=$1")
            .bind(asset.asset_id).bind(protected.ciphertext).bind(protected.nonce.to_vec()).bind(protected.version).execute(&mut *tx).await?;
    }
    tx.commit().await?;
    println!(
        "rewrapped {} content keys; media ciphertext was not changed",
        assets.len()
    );
    Ok(())
}

async fn connect(url: &str) -> Result<PgPool> {
    PgPoolOptions::new()
        .max_connections(4)
        .connect(url)
        .await
        .context("PostgreSQL connection failed")
}

fn decode_key(encoded: &str) -> Result<[u8; 32]> {
    STANDARD
        .decode(encoded)?
        .try_into()
        .map_err(|_| anyhow::anyhow!("master key must decode to 32 bytes"))
}
