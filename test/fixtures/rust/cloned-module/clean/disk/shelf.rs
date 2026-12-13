use std::fs;
use std::path::PathBuf;

/// Keeps one file per entry.
pub struct Shelf {
    folder: PathBuf,
}

impl Shelf {
    pub fn read_entry(&self, key: &str) -> Option<String> {
        let path = self.folder.join(format!("{key}.txt"));
        match fs::read_to_string(&path) {
            Ok(text) if !text.is_empty() => Some(text),
            _ => None,
        }
    }

    pub fn write_entry(&self, key: &str, value: &str) -> std::io::Result<()> {
        fs::create_dir_all(&self.folder)?;
        let path = self.folder.join(format!("{key}.txt"));
        fs::write(path, value.as_bytes())
    }

    pub fn list_entries(&self, prefix: &str) -> Vec<String> {
        let mut keys: Vec<String> = fs::read_dir(&self.folder)
            .into_iter()
            .flatten()
            .flatten()
            .filter_map(|entry| entry.file_name().to_str().map(|n| n.trim_end_matches(".txt").to_string()))
            .filter(|key| key.starts_with(prefix))
            .collect();
        keys.sort();
        keys
    }

    pub fn drop_entry(&self, key: &str) -> bool {
        if self.read_entry(key).is_none() {
            return false;
        }
        fs::remove_file(self.folder.join(format!("{key}.txt"))).is_ok()
    }
}
