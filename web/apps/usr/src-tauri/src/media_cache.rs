use std::path::{Path, PathBuf};

use tauri::{AppHandle, Manager};
use tokio::io::AsyncWriteExt;

const MAX_EXTENSION_LEN: usize = 8;
const MEDIA_DIR_NAME: &str = "chat-media";

fn cache_root(app: &AppHandle) -> Result<PathBuf, String> {
    let base = app
        .path()
        .app_cache_dir()
        .map_err(|err| format!("resolve cache dir: {err}"))?;
    Ok(base.join(MEDIA_DIR_NAME))
}

fn user_dir(app: &AppHandle, user_id: u32) -> Result<PathBuf, String> {
    Ok(cache_root(app)?.join(user_id.to_string()))
}

fn valid_extension(extension: &str) -> bool {
    let len = extension.len();
    len >= 1 && len <= MAX_EXTENSION_LEN && extension.chars().all(|ch| ch.is_ascii_alphanumeric())
}

fn validate_url(raw: &str) -> Result<url::Url, String> {
    let parsed = url::Url::parse(raw).map_err(|err| format!("invalid url: {err}"))?;
    match parsed.scheme() {
        "http" | "https" => Ok(parsed),
        _ => Err("url must use http or https".to_string()),
    }
}

fn find_cached_file(dir: &Path, attachment_id: u32) -> Option<PathBuf> {
    let prefix = format!("{attachment_id}.");
    let entries = std::fs::read_dir(dir).ok()?;
    for entry in entries.flatten() {
        let name = entry.file_name();
        let name = name.to_string_lossy();
        if name.starts_with(&prefix) && !name.ends_with(".part") && entry.path().is_file() {
            return Some(entry.path());
        }
    }
    None
}

fn remove_cached_files(dir: &Path, attachment_id: u32) -> Result<(), String> {
    if !dir.exists() {
        return Ok(());
    }
    let prefix = format!("{attachment_id}.");
    let entries = std::fs::read_dir(dir).map_err(|err| format!("read media dir: {err}"))?;
    for entry in entries.flatten() {
        let name = entry.file_name();
        let name = name.to_string_lossy();
        if name.starts_with(&prefix) {
            std::fs::remove_file(entry.path()).map_err(|err| format!("remove cached media: {err}"))?;
        }
    }
    Ok(())
}

#[tauri::command]
pub async fn media_cache_fetch(
    app: AppHandle,
    user_id: u32,
    attachment_id: u32,
    url: String,
    extension: String,
    max_bytes: u64,
) -> Result<String, String> {
    let target_url = validate_url(&url)?;
    if !valid_extension(&extension) {
        return Err("invalid extension".to_string());
    }
    let dir = user_dir(&app, user_id)?;
    tokio::fs::create_dir_all(&dir)
        .await
        .map_err(|err| format!("create media dir: {err}"))?;
    let final_path = dir.join(format!("{attachment_id}.{extension}"));
    let part_path = dir.join(format!("{attachment_id}.{extension}.part"));
    let _ = tokio::fs::remove_file(&part_path).await;

    let result: Result<(), String> = async {
        let client = reqwest::Client::builder()
            .build()
            .map_err(|err| format!("build http client: {err}"))?;
        let mut response = client
            .get(target_url)
            .send()
            .await
            .map_err(|err| format!("fetch media: {err}"))?;
        if !response.status().is_success() {
            return Err(format!("fetch media failed: {}", response.status()));
        }
        if let Some(length) = response.content_length() {
            if length > max_bytes {
                return Err("media exceeds cache item limit".to_string());
            }
        }
        let mut file = tokio::fs::File::create(&part_path)
            .await
            .map_err(|err| format!("create temp media file: {err}"))?;
        let mut total: u64 = 0;
        loop {
            match response
                .chunk()
                .await
                .map_err(|err| format!("read media stream: {err}"))?
            {
                Some(chunk) => {
                    total += chunk.len() as u64;
                    if total > max_bytes {
                        return Err("media exceeds cache item limit".to_string());
                    }
                    file.write_all(&chunk)
                        .await
                        .map_err(|err| format!("write temp media file: {err}"))?;
                }
                None => break,
            }
        }
        file.flush()
            .await
            .map_err(|err| format!("flush temp media file: {err}"))?;
        drop(file);
        if final_path.exists() {
            let _ = tokio::fs::remove_file(&final_path).await;
        }
        tokio::fs::rename(&part_path, &final_path)
            .await
            .map_err(|err| format!("finalize media file: {err}"))?;
        Ok(())
    }
    .await;

    if result.is_err() {
        let _ = tokio::fs::remove_file(&part_path).await;
        return Err(result.err().unwrap_or_default());
    }
    Ok(final_path.to_string_lossy().into_owned())
}

#[tauri::command]
pub fn media_cache_path(
    app: AppHandle,
    user_id: u32,
    attachment_id: u32,
) -> Result<Option<String>, String> {
    let dir = user_dir(&app, user_id)?;
    Ok(find_cached_file(&dir, attachment_id).map(|path| path.to_string_lossy().into_owned()))
}

#[tauri::command]
pub fn media_cache_remove(app: AppHandle, user_id: u32, attachment_id: u32) -> Result<(), String> {
    let dir = user_dir(&app, user_id)?;
    remove_cached_files(&dir, attachment_id)
}

#[tauri::command]
pub fn media_cache_clear(app: AppHandle, user_id: u32) -> Result<(), String> {
    let dir = user_dir(&app, user_id)?;
    if dir.exists() {
        std::fs::remove_dir_all(&dir).map_err(|err| format!("clear media dir: {err}"))?;
    }
    std::fs::create_dir_all(&dir).map_err(|err| format!("recreate media dir: {err}"))?;
    Ok(())
}
