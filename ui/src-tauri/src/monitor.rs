//! The second-screen window: the same page as the main window, told by its
//! address to show only a grid or one camera. One at a time; asking again
//! shows the new target in it.

use tauri::{AppHandle, Emitter, Manager, WebviewUrl, WebviewWindowBuilder};

pub const LABEL: &str = "monitor";
/// Event carrying the new target to the open window.
const SHOW_EVENT: &str = "monitor://show";

/// A query string as URLSearchParams writes one, so nothing in it can change
/// which page is loaded.
fn query_ok(query: &str) -> bool {
    query.starts_with("monitor=")
        && query.len() <= 1024
        && query.bytes().all(|b| b.is_ascii_alphanumeric() || b"=&%+-._*".contains(&b))
}

// Async: creating a window from a synchronous command deadlocks on Windows.
#[tauri::command]
pub async fn open_monitor(app: AppHandle, query: String, title: String) -> Result<(), String> {
    if !query_ok(&query) {
        return Err("not a second-screen target".into());
    }
    if let Some(w) = app.get_webview_window(LABEL) {
        app.emit_to(LABEL, SHOW_EVENT, query).map_err(|e| e.to_string())?;
        let _ = w.unminimize();
        let _ = w.show();
        return w.set_focus().map_err(|e| e.to_string());
    }
    WebviewWindowBuilder::new(&app, LABEL, WebviewUrl::App(format!("index.html?{query}").into()))
        .title(title)
        .inner_size(1280.0, 720.0)
        .min_inner_size(480.0, 270.0)
        .build()
        .map(|_| ())
        .map_err(|e| e.to_string())
}

/// Closing the main window closes this one too, so VNVR quits as before.
pub fn close(app: &AppHandle) {
    if let Some(w) = app.get_webview_window(LABEL) {
        let _ = w.close();
    }
}

#[cfg(test)]
mod tests {
    use super::query_ok;

    #[test]
    fn takes_only_a_target() {
        assert!(query_ok("monitor=camera&key=ab-12%3A0"));
        assert!(query_ok("monitor=wall&view=v1&layout=1%2B5&page=0"));
        assert!(!query_ok("x=1"));
        assert!(!query_ok("monitor=wall#/../x"));
        assert!(!query_ok("monitor=wall /x"));
    }
}
