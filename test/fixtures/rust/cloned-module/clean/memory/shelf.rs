use std::collections::BTreeMap;

/// Keeps entries in a map, up to a limit.
pub struct Shelf {
    entries: BTreeMap<String, String>,
    limit: usize,
}

impl Shelf {
    pub fn read_entry(&self, key: &str) -> Option<String> {
        let value = self.entries.get(key)?;
        if value.is_empty() {
            None
        } else {
            Some(value.clone())
        }
    }

    pub fn write_entry(&mut self, key: &str, value: &str) -> std::io::Result<()> {
        self.entries.insert(key.to_string(), value.to_string());
        while self.entries.len() > self.limit {
            let first = self.entries.keys().next().cloned();
            if let Some(first) = first {
                self.entries.remove(&first);
            }
        }
        Ok(())
    }

    pub fn list_entries(&self, prefix: &str) -> Vec<String> {
        let mut keys = Vec::new();
        for key in self.entries.keys() {
            if key.starts_with(prefix) {
                keys.push(key.clone());
            }
        }
        keys
    }

    pub fn drop_entry(&mut self, key: &str) -> bool {
        let dropped = self.entries.remove(key).is_some();
        if dropped && self.entries.is_empty() {
            println!("memory shelf: empty after dropping {key}");
        }
        dropped
    }
}
