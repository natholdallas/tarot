use tauri_plugin_sql::{Migration, MigrationKind};

// migrations returns the SQLite schema for the local chat cache. Every value
// is stored as JSON text and every identifier is fixed in this migration.
pub fn migrations() -> Vec<Migration> {
    vec![Migration {
        version: 1,
        description: "create_chat_cache",
        sql: "
CREATE TABLE IF NOT EXISTS chat_kv (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS chat_conversations (
  user_id INTEGER NOT NULL,
  id INTEGER NOT NULL,
  item TEXT NOT NULL,
  PRIMARY KEY (user_id, id)
);
CREATE TABLE IF NOT EXISTS chat_details (
  user_id INTEGER NOT NULL,
  conversation_id INTEGER NOT NULL,
  detail TEXT NOT NULL,
  PRIMARY KEY (user_id, conversation_id)
);
CREATE TABLE IF NOT EXISTS chat_messages (
  user_id INTEGER NOT NULL,
  id INTEGER NOT NULL,
  conversation_id INTEGER NOT NULL,
  message TEXT NOT NULL,
  PRIMARY KEY (user_id, id)
);
CREATE INDEX IF NOT EXISTS idx_chat_messages_conv
  ON chat_messages (user_id, conversation_id, id);
CREATE TABLE IF NOT EXISTS chat_pages (
  user_id INTEGER NOT NULL,
  conversation_id INTEGER NOT NULL,
  page_key TEXT NOT NULL,
  page TEXT NOT NULL,
  PRIMARY KEY (user_id, conversation_id, page_key)
);
CREATE TABLE IF NOT EXISTS chat_profiles (
  user_id INTEGER NOT NULL,
  id INTEGER NOT NULL,
  profile TEXT NOT NULL,
  PRIMARY KEY (user_id, id)
);
CREATE TABLE IF NOT EXISTS chat_media (
  user_id INTEGER NOT NULL,
  attachment_id INTEGER NOT NULL,
  kind TEXT NOT NULL,
  size INTEGER NOT NULL,
  mime TEXT NOT NULL,
  name TEXT NOT NULL,
  last_access_ms INTEGER NOT NULL,
  storage_key TEXT NOT NULL,
  PRIMARY KEY (user_id, attachment_id)
);
",
        kind: MigrationKind::Up,
    }]
}
