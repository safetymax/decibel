//! One running thing (voice engine, screen watch, screen share) that the webview opens and closes
//! with fire-and-forget commands. Tauri runs async commands concurrently, so a close sent before
//! an open can arrive after it: a plain take() then closed the NEW engine (connected but silent
//! until the app restarted). Each open names its id; a close only takes the thing with its id.

use std::sync::Mutex;

pub struct Slot<T>(Mutex<Option<(String, T)>>);

impl<T> Default for Slot<T> {
    fn default() -> Self {
        Slot(Mutex::new(None))
    }
}

impl<T: Clone> Slot<T> {
    /// The current thing, whatever its id.
    pub fn get(&self) -> Option<T> {
        self.0.lock().unwrap().as_ref().map(|(_, v)| v.clone())
    }
}

impl<T> Slot<T> {
    /// Puts `v` under `id`; returns the one it replaces (to be closed by the caller).
    pub fn put(&self, id: &str, v: T) -> Option<T> {
        self.0.lock().unwrap().replace((id.to_string(), v)).map(|(_, v)| v)
    }

    /// Takes the thing if it is `id`'s (None = any: callers without an id).
    pub fn take(&self, id: Option<&str>) -> Option<T> {
        let mut g = self.0.lock().unwrap();
        match (id, g.as_ref()) {
            (Some(want), Some((have, _))) if want != have => None,
            _ => g.take().map(|(_, v)| v),
        }
    }

    /// The id of the current thing.
    pub fn id(&self) -> Option<String> {
        self.0.lock().unwrap().as_ref().map(|(i, _)| i.clone())
    }

    pub fn with<R>(&self, f: impl FnOnce(Option<&T>) -> R) -> R {
        f(self.0.lock().unwrap().as_ref().map(|(_, v)| v))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn late_close_leaves_the_new_one() {
        let s: Slot<&str> = Slot::default();
        s.put("a", "old");
        // reconnect: the new engine opens before the old close arrives
        assert_eq!(s.put("b", "new"), Some("old"));
        assert_eq!(s.take(Some("a")), None, "a stale close must not close the new engine");
        assert_eq!(s.get(), Some("new"));
        assert_eq!(s.take(Some("b")), Some("new"));
        assert_eq!(s.get(), None);
    }

    #[test]
    fn close_without_id_takes_any() {
        let s: Slot<u8> = Slot::default();
        s.put("x", 1);
        assert_eq!(s.take(None), Some(1));
        assert_eq!(s.take(None), None);
        assert_eq!(s.take(Some("x")), None);
    }
}
