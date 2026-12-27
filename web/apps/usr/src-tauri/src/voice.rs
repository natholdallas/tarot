use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::{Arc, Mutex};
use std::thread::JoinHandle;
use std::time::Duration;

use cpal::traits::{DeviceTrait, HostTrait, StreamTrait};
use tauri::State;

pub const TARGET_RATE: u32 = 16_000;

struct Active {
    stop: Sender<()>,
    join: JoinHandle<()>,
    buffer: Arc<Mutex<Vec<i16>>>,
    rate: u32,
    channels: u16,
}

#[derive(Default)]
pub struct VoiceState {
    active: Mutex<Option<Active>>,
    starting: AtomicBool,
}

fn push_f32(buffer: &Arc<Mutex<Vec<i16>>>, data: &[f32]) {
    let mut buf = buffer.lock().unwrap();
    buf.extend(data.iter().map(|&s| (s.clamp(-1.0, 1.0) * i16::MAX as f32) as i16));
}

fn push_i16(buffer: &Arc<Mutex<Vec<i16>>>, data: &[i16]) {
    buffer.lock().unwrap().extend_from_slice(data);
}

fn push_u16(buffer: &Arc<Mutex<Vec<i16>>>, data: &[u16]) {
    let mut buf = buffer.lock().unwrap();
    buf.extend(data.iter().map(|&s| (s as i32 - 32768) as i16));
}

fn capture(
    buffer: Arc<Mutex<Vec<i16>>>,
    stop_rx: Receiver<()>,
    ready_tx: Sender<Result<(u32, u16), String>>,
) {
    let setup = (|| -> Result<(cpal::Stream, u32, u16), String> {
        let host = cpal::default_host();
        let device = host
            .default_input_device()
            .ok_or_else(|| "no microphone input device".to_string())?;
        let supported = device
            .default_input_config()
            .map_err(|err| format!("microphone config: {err}"))?;
        let sample_format = supported.sample_format();
        let config: cpal::StreamConfig = supported.into();
        let rate = config.sample_rate.0;
        let channels = config.channels;
        let err_fn = |err| eprintln!("voice recorder stream error: {err}");
        let stream = match sample_format {
            cpal::SampleFormat::F32 => {
                let buf = buffer.clone();
                device.build_input_stream(
                    &config,
                    move |data: &[f32], _| push_f32(&buf, data),
                    err_fn,
                    None,
                )
            }
            cpal::SampleFormat::I16 => {
                let buf = buffer.clone();
                device.build_input_stream(
                    &config,
                    move |data: &[i16], _| push_i16(&buf, data),
                    err_fn,
                    None,
                )
            }
            cpal::SampleFormat::U16 => {
                let buf = buffer.clone();
                device.build_input_stream(
                    &config,
                    move |data: &[u16], _| push_u16(&buf, data),
                    err_fn,
                    None,
                )
            }
            other => return Err(format!("unsupported microphone sample format: {other:?}")),
        }
        .map_err(|err| format!("build microphone stream: {err}"))?;
        stream
            .play()
            .map_err(|err| format!("start microphone stream: {err}"))?;
        Ok((stream, rate, channels))
    })();

    match setup {
        Ok((stream, rate, channels)) => {
            let _ = ready_tx.send(Ok((rate, channels)));
            // The callback owns the capture until stop() or cancel() signals us.
            let _ = stop_rx.recv();
            drop(stream);
        }
        Err(err) => {
            let _ = ready_tx.send(Err(err));
        }
    }
}

#[tauri::command]
pub async fn voice_recorder_start(state: State<'_, VoiceState>) -> Result<(), String> {
    if state.starting.swap(true, Ordering::SeqCst) {
        return Err("microphone is already starting".to_string());
    }
    let result = voice_recorder_start_inner(state.inner()).await;
    state.starting.store(false, Ordering::SeqCst);
    result
}

async fn voice_recorder_start_inner(state: &VoiceState) -> Result<(), String> {
    if state.active.lock().unwrap().is_some() {
        return Err("already recording".to_string());
    }
    let (stop_tx, stop_rx) = mpsc::channel::<()>();
    let (ready_tx, ready_rx) = mpsc::channel::<Result<(u32, u16), String>>();
    let buffer = Arc::new(Mutex::new(Vec::<i16>::new()));
    let buffer_thread = buffer.clone();
    let join = std::thread::spawn(move || capture(buffer_thread, stop_rx, ready_tx));
    let ready = match tauri::async_runtime::spawn_blocking(move || {
        ready_rx
            .recv_timeout(Duration::from_secs(5))
            .map_err(|_| "microphone did not start".to_string())?
    })
    .await
    {
        Ok(result) => result,
        Err(err) => {
            let _ = stop_tx.send(());
            let _ = join.join();
            return Err(format!("microphone task failed: {err}"));
        }
    };
    let (rate, channels) = match ready {
        Ok(values) => values,
        Err(err) => {
            let _ = stop_tx.send(());
            let _ = join.join();
            return Err(format!("cannot open microphone: {err}"));
        }
    };
    *state.active.lock().unwrap() = Some(Active {
        stop: stop_tx,
        join,
        buffer,
        rate,
        channels,
    });
    Ok(())
}

#[tauri::command]
pub async fn voice_recorder_stop(state: State<'_, VoiceState>) -> Result<Vec<u8>, String> {
    let active = state
        .active
        .lock()
        .unwrap()
        .take()
        .ok_or_else(|| "not recording".to_string())?;
    let Active {
        stop,
        join,
        buffer,
        rate,
        channels,
    } = active;
    let _ = stop.send(());
    tauri::async_runtime::spawn_blocking(move || {
        let _ = join.join();
        let samples = std::mem::take(&mut *buffer.lock().unwrap());
        if samples.is_empty() {
            return Err("no audio captured".to_string());
        }
        let frame_count = samples.len() / usize::from(channels.max(1));
        let duration_ms = (frame_count as u64) * 1000 / u64::from(rate.max(1));
        if duration_ms > 60_000 {
            return Err("recording too long".to_string());
        }
        let wav = encode_wav(&samples, rate, channels);
        if wav.len() > 2_200_000 {
            return Err("recording too large".to_string());
        }
        Ok(wav)
    })
    .await
    .map_err(|err| format!("microphone task failed: {err}"))?
}

#[tauri::command]
pub async fn voice_recorder_cancel(state: State<'_, VoiceState>) -> Result<(), String> {
    let active = state.active.lock().unwrap().take();
    if let Some(Active { stop, join, .. }) = active {
        let _ = stop.send(());
        tauri::async_runtime::spawn_blocking(move || {
            let _ = join.join();
        })
        .await
        .map_err(|err| format!("microphone task failed: {err}"))?;
    }
    Ok(())
}

fn encode_wav(samples: &[i16], rate: u32, channels: u16) -> Vec<u8> {
    let channels = usize::from(channels.max(1));
    let mono: Vec<f32> = samples
        .chunks(channels)
        .map(|frame| frame.iter().map(|&s| f32::from(s) / 32768.0).sum::<f32>() / frame.len() as f32)
        .collect();
    let out: Vec<f32> = if rate == TARGET_RATE {
        mono
    } else {
        let ratio = rate as f32 / TARGET_RATE as f32;
        let length = ((mono.len() as f32) / ratio).floor() as usize;
        let mut resampled = Vec::with_capacity(length);
        for i in 0..length {
            let pos = i as f32 * ratio;
            let idx = pos.floor() as usize;
            let frac = pos - idx as f32;
            let a = mono.get(idx).copied().unwrap_or(0.0);
            let b = mono.get(idx + 1).copied().unwrap_or(a);
            resampled.push(a + (b - a) * frac);
        }
        resampled
    };
    let data_len = out.len() * 2;
    let mut wav = Vec::with_capacity(44 + data_len);
    wav.extend_from_slice(b"RIFF");
    wav.extend_from_slice(&((36 + data_len) as u32).to_le_bytes());
    wav.extend_from_slice(b"WAVE");
    wav.extend_from_slice(b"fmt ");
    wav.extend_from_slice(&16u32.to_le_bytes());
    wav.extend_from_slice(&1u16.to_le_bytes());
    wav.extend_from_slice(&1u16.to_le_bytes());
    wav.extend_from_slice(&TARGET_RATE.to_le_bytes());
    wav.extend_from_slice(&(TARGET_RATE * 2).to_le_bytes());
    wav.extend_from_slice(&2u16.to_le_bytes());
    wav.extend_from_slice(&16u16.to_le_bytes());
    wav.extend_from_slice(b"data");
    wav.extend_from_slice(&(data_len as u32).to_le_bytes());
    for sample in out {
        let clamped = sample.clamp(-1.0, 1.0);
        let value = if clamped < 0.0 {
            (clamped * 32768.0) as i16
        } else {
            (clamped * 32767.0) as i16
        };
        wav.extend_from_slice(&value.to_le_bytes());
    }
    wav
}
