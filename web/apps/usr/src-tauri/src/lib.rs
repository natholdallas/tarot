mod chat_cache;
mod fonts;
mod media_cache;
mod voice;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
  tauri::Builder::default()
    .plugin(tauri_plugin_opener::init())
    .plugin(tauri_plugin_notification::init())
    .plugin(
      tauri_plugin_sql::Builder::default()
        .add_migrations("sqlite:tarot-chat.db", chat_cache::migrations())
        .build(),
    )
    .manage(voice::VoiceState::default())
    .invoke_handler(tauri::generate_handler![
      fonts::list_system_fonts,
      voice::voice_recorder_start,
      voice::voice_recorder_stop,
      voice::voice_recorder_cancel,
      media_cache::media_cache_fetch,
      media_cache::media_cache_path,
      media_cache::media_cache_remove,
      media_cache::media_cache_clear
    ])
    .setup(|app| {
      if cfg!(debug_assertions) {
        app.handle().plugin(
          tauri_plugin_log::Builder::default()
            .level(log::LevelFilter::Info)
            .build(),
        )?;
      }
      Ok(())
    })
    .run(tauri::generate_context!())
    .expect("error while running tauri application");
}
