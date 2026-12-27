use std::collections::BTreeSet;

use fontdb::Database;

/// Enumerate installed system font family names, deduplicated and sorted.
#[tauri::command]
pub fn list_system_fonts() -> Vec<String> {
    let mut db = Database::new();
    db.load_system_fonts();
    let mut families = BTreeSet::new();
    for face in db.faces() {
        for (name, _) in &face.families {
            let trimmed = name.trim();
            if !trimmed.is_empty() {
                families.insert(trimmed.to_string());
            }
        }
    }
    families.into_iter().collect()
}
