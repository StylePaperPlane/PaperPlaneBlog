use super::ppm2::MediaSegment;
use serde::Deserialize;
use std::io::{Read, Seek, SeekFrom};

#[derive(Debug, Deserialize)]
pub struct Probe {
    pub packets: Vec<AudioPacket>,
    pub streams: Vec<AudioStream>,
}
#[derive(Debug, Deserialize)]
pub struct AudioStream {
    pub codec_name: String,
    pub sample_rate: String,
}
#[derive(Debug, Deserialize)]
pub struct AudioPacket {
    pub pos: String,
    pub size: String,
    #[serde(default)]
    pub duration_time: String,
    #[serde(default)]
    pub data_hash: String,
    #[serde(default)]
    pub side_data_list: Vec<SkipSamples>,
}
#[derive(Debug, Deserialize)]
pub struct SkipSamples {
    #[serde(default)]
    pub skip_samples: u64,
    #[serde(default)]
    pub discard_padding: u64,
}
pub struct AudioIndex {
    pub init_length: usize,
    pub sample_rate: u32,
    pub sample_count: u64,
    pub priming_samples: u64,
    pub padding_samples: u64,
    pub duration_ms: u64,
    pub segments: Vec<MediaSegment>,
}
pub fn index_fragments(
    audio: &mut (impl Read + Seek),
    source: &Probe,
    target: &Probe,
) -> anyhow::Result<AudioIndex> {
    let length = usize::try_from(audio.seek(SeekFrom::End(0))?)?;
    anyhow::ensure!(
        source.streams.len() == 1 && target.streams.len() == 1,
        "one audio stream required"
    );
    anyhow::ensure!(
        source.streams[0].codec_name == target.streams[0].codec_name,
        "codec changed"
    );
    let sample_rate: u32 = source.streams[0].sample_rate.parse()?;
    anyhow::ensure!(
        (8000..=384000).contains(&sample_rate),
        "invalid sample rate"
    );
    anyhow::ensure!(
        source.packets.len() == target.packets.len() && !source.packets.is_empty(),
        "packet count changed"
    );
    let mut samples = 0_u64;
    for (original, remuxed) in source.packets.iter().zip(&target.packets) {
        anyhow::ensure!(
            !original.data_hash.is_empty() && original.data_hash == remuxed.data_hash,
            "encoded audio packet changed"
        );
        samples += packet_samples(original, sample_rate)?;
    }
    let priming = source
        .packets
        .iter()
        .flat_map(|p| &p.side_data_list)
        .map(|s| s.skip_samples)
        .sum::<u64>();
    let padding = source
        .packets
        .iter()
        .flat_map(|p| &p.side_data_list)
        .map(|s| s.discard_padding)
        .sum::<u64>();
    anyhow::ensure!(samples > priming + padding, "empty decoded audio");
    let total_samples = samples - priming - padding;
    let duration_ms = (total_samples * 1000).div_ceil(u64::from(sample_rate));
    anyhow::ensure!(duration_ms <= 7_200_000, "audio duration limit");
    let mut offset = 0;
    let mut moofs = Vec::new();
    let mut last_mdat_end = 0;
    while offset < length {
        audio.seek(SeekFrom::Start(offset as u64))?;
        let mut header = [0; 8];
        audio.read_exact(&mut header)?;
        let size32 = u32::from_be_bytes(header[..4].try_into()?);
        let (size, header_size) = match size32 {
            0 => (length - offset, 8),
            1 => {
                let mut wide = [0; 8];
                audio.read_exact(&mut wide)?;
                (usize::try_from(u64::from_be_bytes(wide))?, 16)
            }
            _ => (size32 as usize, 8),
        };
        anyhow::ensure!(
            size >= header_size && offset.checked_add(size).is_some_and(|end| end <= length),
            "invalid MP4 box"
        );
        match &header[4..8] {
            b"moof" => moofs.push(offset),
            b"mdat" => last_mdat_end = offset + size,
            _ => {}
        }
        offset += size;
    }
    anyhow::ensure!(
        !moofs.is_empty() && moofs.len() <= 8_000 && moofs[0] > 0,
        "fragmented MP4 required"
    );
    let init_length = moofs[0];
    anyhow::ensure!(
        init_length <= 1024 * 1024,
        "initialization metadata exceeds limit"
    );
    let mut packet_index = 0;
    let mut sample_cursor = 0;
    let mut segments = Vec::new();
    for (index, start) in moofs.iter().copied().enumerate() {
        let end = moofs.get(index + 1).copied().unwrap_or(length);
        let before = sample_cursor;
        while let Some(packet) = target.packets.get(packet_index) {
            let pos: usize = packet.pos.parse()?;
            let size: usize = packet.size.parse()?;
            if pos >= end {
                break;
            }
            anyhow::ensure!(
                pos >= start && size > 0 && pos.checked_add(size).is_some_and(|limit| limit <= end),
                "packet outside fragment"
            );
            sample_cursor += packet_samples(&source.packets[packet_index], sample_rate)?;
            packet_index += 1;
        }
        anyhow::ensure!(sample_cursor > before, "empty media fragment");
        let start_ms = (before.saturating_sub(priming) * 1000) / u64::from(sample_rate);
        let end_ms = (sample_cursor.saturating_sub(priming).min(total_samples) * 1000)
            .div_ceil(u64::from(sample_rate));
        anyhow::ensure!(
            end_ms > start_ms && end_ms - start_ms <= 6_000 && end - start <= 8 * 1024 * 1024,
            "fragment exceeds limits"
        );
        segments.push(MediaSegment {
            index: index as u32,
            start_ms,
            end_ms,
            decode_start_ms: (before as f64 - priming as f64) * 1000.0 / f64::from(sample_rate),
            byte_offset: start as u64,
            byte_length: (end - start) as u64,
            cipher_path: String::new(),
            sha256: String::new(),
            nonce: String::new(),
        });
    }
    anyhow::ensure!(
        packet_index == source.packets.len() && last_mdat_end > init_length,
        "missing audio packets"
    );
    Ok(AudioIndex {
        init_length,
        sample_rate,
        sample_count: total_samples,
        priming_samples: priming,
        padding_samples: padding,
        duration_ms,
        segments,
    })
}
fn packet_samples(packet: &AudioPacket, rate: u32) -> anyhow::Result<u64> {
    let duration: f64 = packet.duration_time.parse()?;
    anyhow::ensure!(
        duration.is_finite() && duration > 0.0 && duration <= 6.0,
        "invalid frame duration"
    );
    Ok((duration * f64::from(rate)).round() as u64)
}
