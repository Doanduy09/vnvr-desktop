//! The app's own video player for H.265 live tiles (../player): decoded on the
//! GPU and drawn under the page, which clears its background where a tile shows
//! it. macOS links it in; Windows runs one vnvr-player.exe per window. Each
//! window (the main one, the second screen) has its own slots. The
//! page (ui/src/lib/video/native.ts) decides when to use it and goes back to the
//! webview's player whenever this one reports trouble.

use serde::{Deserialize, Serialize};
use tauri::ipc::Response;
use tauri::WebviewWindow;

/// Per window. The C side of macOS has room for two windows (player/present_mac.m).
const SLOTS: usize = 64;

#[derive(Serialize, Default, Clone)]
pub struct Stats {
    /// Pictures really drawn.
    frames: i64,
    bytes: i64,
    width: i32,
    height: i32,
    audio: bool,
    /// Milliseconds from a picture's arrival to its drawing; 0: not known.
    behind: i32,
    /// Over: the page asks the core for a new ticket or plays it another way.
    ended: bool,
    error: String,
}

#[derive(Deserialize, Clone, Copy)]
pub struct Layout {
    x: f64,
    y: f64,
    w: f64,
    h: f64,
    radius: f64,
    /// Physical pixels per CSS pixel; macOS lays out in CSS pixels.
    #[cfg_attr(not(target_os = "windows"), allow(dead_code))]
    dpr: f64,
    zs: f64,
    zx: f64,
    zy: f64,
    /// The shape to keep; 0 fills the tile.
    aspect: f64,
    /// x, y, w and h are the part of the tile in sight (the wall scrolls):
    /// where it starts in the tile, and the whole tile's size.
    cx: f64,
    cy: f64,
    tw: f64,
    th: f64,
    /// The page's height: macOS may lay the webview under the title bar, with the page below it.
    #[cfg_attr(target_os = "windows", allow(dead_code))]
    page: f64,
    visible: bool,
}

/// Only the core's own gateway, and only its player route: the page must not
/// be able to point the player anywhere else, nor add a line to its commands.
fn allowed(url: &str) -> bool {
    let Some(rest) = url.strip_prefix("http://127.0.0.1:") else { return false };
    let Some((port, path)) = rest.split_once('/') else { return false };
    port.parse::<u16>().is_ok() && path.starts_with("mp4/") && url.len() < 2048 && url.bytes().all(|b| b.is_ascii_graphic())
}

/// Closes what an earlier page left behind. Whether there is a player here.
#[tauri::command]
pub fn native_start(window: WebviewWindow) -> bool {
    for slot in 0..SLOTS {
        platform::close(&window, slot);
    }
    platform::available()
}

/// Lets the window show through the page, in the page's own background colour.
#[tauri::command]
pub fn native_background(window: WebviewWindow, r: u8, g: u8, b: u8) {
    platform::background(&window, (r, g, b));
}

#[tauri::command]
pub fn native_open(window: WebviewWindow, slot: usize, url: String) -> Result<(), String> {
    if slot >= SLOTS || !allowed(&url) {
        return Err("not the core's address".into());
    }
    platform::open(&window, slot, &url)
}

#[tauri::command]
pub fn native_layout(window: WebviewWindow, slot: usize, layout: Layout) {
    if slot >= SLOTS {
        return;
    }
    platform::layout(&window, slot, layout);
}

#[tauri::command]
pub fn native_stats(window: WebviewWindow, slot: usize) -> Option<Stats> {
    if slot >= SLOTS {
        return None;
    }
    platform::stats(&window, slot)
}

/// Draws the pictures this long after they came, so that what the AI finds on
/// them is there in time.
#[tauri::command]
pub fn native_hold(window: WebviewWindow, slot: usize, ms: u16) {
    if slot < SLOTS {
        platform::hold(&window, slot, ms);
    }
}

/// The picture on screen: width and height (u32, little endian), then RGBA.
/// Empty when there is none.
#[tauri::command]
pub async fn native_grab(window: WebviewWindow, slot: usize, max_width: u32) -> Response {
    if slot >= SLOTS {
        return Response::new(Vec::new());
    }
    let picture = tauri::async_runtime::spawn_blocking(move || platform::grab(&window, slot, max_width.min(16384))).await;
    Response::new(match picture {
        Ok(Some((w, h, rgba))) => [&w.to_le_bytes()[..], &h.to_le_bytes()[..], &rgba[..]].concat(),
        _ => Vec::new(),
    })
}

#[tauri::command]
pub fn native_close(window: WebviewWindow, slot: usize) {
    if slot >= SLOTS {
        return;
    }
    platform::close(&window, slot);
}

/// A window is gone, and its page could not close its tiles.
pub fn window_closed(label: &str) {
    platform::window_closed(label);
}

#[cfg(native_player)]
mod platform {
    use super::{Layout, Stats, SLOTS};
    use std::ffi::{c_char, c_int, c_longlong, c_uchar, c_void, CStr, CString};
    use std::sync::{mpsc, Mutex};
    use std::time::Duration;
    use tauri::WebviewWindow;

    extern "C" {
        fn vnvr_player_prepare(web: *mut c_void, r: f64, g: f64, b: f64);
        fn vnvr_player_open(slot: c_int, web: *mut c_void, url: *const c_char) -> c_int;
        #[allow(clippy::too_many_arguments)]
        fn vnvr_player_layout(slot: c_int, web: *mut c_void, x: f64, y: f64, w: f64, h: f64, radius: f64, zs: f64, zx: f64, zy: f64, aspect: f64, cx: f64, cy: f64, tw: f64, th: f64, page: f64, visible: c_int);
        #[allow(clippy::too_many_arguments)]
        fn vnvr_player_stats(slot: c_int, frames: *mut c_longlong, bytes: *mut c_longlong, width: *mut c_int, height: *mut c_int, audio: *mut c_int, behind: *mut c_int, ended: *mut c_int, error: *mut c_char, n: c_int) -> c_int;
        fn vnvr_player_hold(slot: c_int, ms: c_int);
        fn vnvr_player_grab(slot: c_int, max_width: c_int, width: *mut c_int, height: *mut c_int) -> *mut c_uchar;
        fn vnvr_player_close(slot: c_int);
        fn free(p: *mut c_void);
    }

    /// The C side's slots change on the main thread only; readers take this too.
    static LOCK: Mutex<()> = Mutex::new(());

    /// The C side's number for a window's slot.
    fn at(label: &str, slot: usize) -> c_int {
        (slot + if label == "main" { 0 } else { SLOTS }) as c_int
    }

    pub fn window_closed(label: &str) {
        // Window events come on the main thread.
        let _l = LOCK.lock();
        for slot in 0..SLOTS {
            unsafe { vnvr_player_close(at(label, slot)) };
        }
    }

    pub fn available() -> bool {
        true
    }

    pub fn background(w: &WebviewWindow, bg: (u8, u8, u8)) {
        let c = |v: u8| f64::from(v) / 255.0;
        let _ = w.with_webview(move |wv| unsafe { vnvr_player_prepare(wv.inner(), c(bg.0), c(bg.1), c(bg.2)) });
    }

    pub fn open(w: &WebviewWindow, slot: usize, url: &str) -> Result<(), String> {
        let at = at(w.label(), slot);
        let url = CString::new(url).map_err(|e| e.to_string())?;
        w.with_webview(move |wv| {
            let _l = LOCK.lock();
            unsafe {
                vnvr_player_close(at);
                vnvr_player_open(at, wv.inner(), url.as_ptr())
            };
        })
        .map_err(|e| e.to_string())
    }

    pub fn layout(w: &WebviewWindow, slot: usize, l: Layout) {
        let at = at(w.label(), slot);
        let _ = w.with_webview(move |wv| unsafe {
            let _l = LOCK.lock();
            vnvr_player_layout(at, wv.inner(), l.x, l.y, l.w, l.h, l.radius, l.zs, l.zx, l.zy, l.aspect, l.cx, l.cy, l.tw, l.th, l.page, l.visible.into())
        });
    }

    pub fn stats(w: &WebviewWindow, slot: usize) -> Option<Stats> {
        let _l = LOCK.lock();
        let (mut frames, mut bytes, mut width, mut height, mut audio, mut behind, mut ended) = (0, 0, 0, 0, 0, 0, 0);
        let mut error = [0 as c_char; 160];
        let ok = unsafe { vnvr_player_stats(at(w.label(), slot), &mut frames, &mut bytes, &mut width, &mut height, &mut audio, &mut behind, &mut ended, error.as_mut_ptr(), 160) };
        (ok == 1).then(|| Stats { frames, bytes, width, height, audio: audio == 1, behind, ended: ended == 1, error: unsafe { CStr::from_ptr(error.as_ptr()) }.to_string_lossy().into_owned() })
    }

    pub fn hold(w: &WebviewWindow, slot: usize, ms: u16) {
        let at = at(w.label(), slot);
        let _ = w.with_webview(move |_| {
            let _l = LOCK.lock();
            unsafe { vnvr_player_hold(at, ms.into()) };
        });
    }

    pub fn grab(w: &WebviewWindow, slot: usize, max_width: u32) -> Option<(u32, u32, Vec<u8>)> {
        let at = at(w.label(), slot);
        let (tx, rx) = mpsc::channel();
        w.with_webview(move |_| {
            let _l = LOCK.lock();
            let (mut width, mut height) = (0, 0);
            let picture = unsafe {
                let p = vnvr_player_grab(at, max_width as c_int, &mut width, &mut height);
                (!p.is_null()).then(|| {
                    let rgba = std::slice::from_raw_parts(p, width as usize * height as usize * 4).to_vec();
                    free(p.cast());
                    (width as u32, height as u32, rgba)
                })
            };
            let _ = tx.send(picture);
        })
        .ok()?;
        rx.recv_timeout(Duration::from_secs(5)).ok()?
    }

    pub fn close(w: &WebviewWindow, slot: usize) {
        let at = at(w.label(), slot);
        let _ = w.with_webview(move |_| {
            let _l = LOCK.lock();
            unsafe { vnvr_player_close(at) };
        });
    }
}

#[cfg(target_os = "windows")]
mod platform {
    use super::{Layout, Stats};
    use std::collections::HashMap;
    use std::io::{BufRead, BufReader, Read, Write};
    use std::os::windows::process::CommandExt;
    use std::path::PathBuf;
    use std::process::{Command, Stdio};
    use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
    use std::sync::mpsc::{channel, Sender};
    use std::sync::{Arc, LazyLock, Mutex};
    use std::time::Duration;
    use tauri::window::Color;
    use tauri::WebviewWindow;

    type Picture = Option<(u32, u32, Vec<u8>)>;

    /// One vnvr-player.exe for all tiles of a window; it ends when its stdin closes.
    struct Helper {
        id: u32,
        /// Lines go through a thread: a player that hangs must not hold up the
        /// app's own, which would freeze the window.
        lines: Sender<String>,
    }

    #[derive(Default)]
    struct State {
        helper: Option<Helper>,
        /// The last thing the player had to say, for the reason in the core's log.
        said: String,
        /// With the number of the opening: a line about the tile that had the
        /// slot before must not count for the new one.
        stats: HashMap<usize, (i64, Stats)>,
        opened: i64,
        grabs: HashMap<usize, Vec<Sender<Picture>>>,
    }

    /// By window label.
    static STATE: LazyLock<Mutex<HashMap<String, State>>> = LazyLock::new(Default::default);
    /// The player says something every second; silent for this many, it hangs.
    const SILENT_SECS: u32 = 10;

    fn windows() -> std::sync::MutexGuard<'static, HashMap<String, State>> {
        STATE.lock().unwrap_or_else(|e| e.into_inner())
    }

    fn exe() -> Option<PathBuf> {
        Some(std::env::current_exe().ok()?.with_file_name("vnvr-player.exe"))
    }

    /// Dropping the helper closes its stdin, which ends it.
    pub fn window_closed(label: &str) {
        windows().remove(label);
    }

    pub fn available() -> bool {
        exe().is_some_and(|p| p.is_file())
    }

    pub fn background(w: &WebviewWindow, bg: (u8, u8, u8)) {
        let _ = w.as_ref().window().set_background_color(Some(Color(bg.0, bg.1, bg.2, 255)));
        let _ = w.as_ref().set_background_color(Some(Color(0, 0, 0, 0)));
    }

    fn start(w: &WebviewWindow) -> Result<Helper, String> {
        let hwnd = w.hwnd().map_err(|e| e.to_string())?.0 as usize;
        let mut child = Command::new(exe().ok_or("no path")?)
            .arg(hwnd.to_string())
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .creation_flags(0x0800_0000) // CREATE_NO_WINDOW
            .spawn()
            .map_err(|e| format!("vnvr-player: {e}"))?;
        let id = child.id();
        let mut stdin = child.stdin.take().ok_or("no stdin")?;
        let out = child.stdout.take().ok_or("no stdout")?;
        let child = Arc::new(Mutex::new(child));
        let (lines, queue) = channel::<String>();
        std::thread::spawn(move || {
            for line in queue {
                if writeln!(stdin, "{line}").is_err() {
                    break;
                }
            }
        });
        let heard = Arc::new(AtomicU64::new(0));
        let over = Arc::new(AtomicBool::new(false));
        // On its own thread: a hung player can block the app's, whose window it
        // is in. Counts its own seconds, so that the computer's sleep is none.
        let (watched, lines_heard, ended) = (child.clone(), heard.clone(), over.clone());
        std::thread::spawn(move || {
            let (mut last, mut silent) = (0, 0);
            while !ended.load(Ordering::Relaxed) {
                std::thread::sleep(Duration::from_secs(1));
                let now = lines_heard.load(Ordering::Relaxed);
                silent = if now == last { silent + 1 } else { 0 };
                last = now;
                if silent >= SILENT_SECS {
                    // Its output then closes, and gone() tells every tile.
                    if let Ok(mut c) = watched.lock() {
                        let _ = c.kill();
                    }
                    return;
                }
            }
        });
        let label = w.label().to_string();
        std::thread::spawn(move || {
            read(BufReader::new(out), &label, id, &heard);
            over.store(true, Ordering::Relaxed);
            gone(&label, id);
            if let Ok(mut c) = child.lock() {
                let _ = c.kill();
                let _ = c.wait();
            }
        });
        Ok(Helper { id, lines })
    }

    fn read(mut out: BufReader<impl Read>, label: &str, id: u32, heard: &AtomicU64) {
        let mut raw = Vec::new();
        loop {
            raw.clear();
            if !matches!(out.read_until(b'\n', &mut raw), Ok(n) if n > 0) {
                return;
            }
            heard.fetch_add(1, Ordering::Relaxed);
            let line = String::from_utf8_lossy(&raw);
            let line = line.trim_end_matches(['\r', '\n']);
            let mut p = line.splitn(11, ' ');
            let verb = p.next().unwrap_or("");
            let mut n = || p.next().and_then(|v| v.parse::<i64>().ok()).unwrap_or(0);
            let mut picture = None;
            let mut stats = None;
            match verb {
                "stats" => {
                    let (slot, opening, frames, bytes, width, height, audio, behind, ended) = (n(), n(), n(), n(), n(), n(), n(), n(), n());
                    let error = p.next().unwrap_or("").to_string();
                    stats = Some((slot as usize, opening, Stats { frames, bytes, width: width as i32, height: height as i32, audio: audio == 1, behind: behind as i32, ended: ended == 1, error }));
                }
                "picture" => {
                    let (slot, width, height, size) = (n(), n(), n(), n());
                    if !(0..=1 << 30).contains(&size) || size != width * height * 4 {
                        return;
                    }
                    let mut rgba = vec![0; size as usize];
                    if out.read_exact(&mut rgba).is_err() {
                        return;
                    }
                    picture = Some((slot as usize, (size > 0).then_some((width as u32, height as u32, rgba))));
                }
                _ => {}
            }
            let said = line.strip_prefix("log ").map(str::to_string);
            let mut all = windows();
            let Some(s) = all.get_mut(label) else { return };
            if s.helper.as_ref().is_none_or(|h| h.id != id) {
                return; // another one has taken over
            }
            if let Some(said) = said {
                s.said = said;
            }
            if let Some((slot, opening, new)) = stats {
                // Only tiles still open: a late line must not bring one back.
                if let Some((_, old)) = s.stats.get_mut(&slot).filter(|(o, _)| *o == opening) {
                    *old = new;
                }
            }
            if let Some((slot, p)) = picture {
                if let Some(waiting) = s.grabs.remove(&slot) {
                    for tx in waiting {
                        let _ = tx.send(p.clone());
                    }
                }
            }
        }
    }

    /// Every tile it played is over; the page opens them again or goes back to
    /// the webview's player.
    fn gone(label: &str, id: u32) {
        let mut all = windows();
        let Some(s) = all.get_mut(label) else { return };
        if s.helper.as_ref().is_some_and(|h| h.id != id) {
            return;
        }
        s.helper = None;
        s.grabs.clear();
        let said = std::mem::take(&mut s.said);
        for (_, st) in s.stats.values_mut() {
            st.ended = true;
            st.error = format!("the player stopped {said}").trim_end().to_string();
        }
    }

    pub fn open(w: &WebviewWindow, slot: usize, url: &str) -> Result<(), String> {
        let mut all = windows();
        let s = all.entry(w.label().to_string()).or_default();
        if s.helper.is_none() {
            s.helper = Some(start(w)?);
        }
        s.opened += 1;
        s.stats.insert(slot, (s.opened, Stats::default()));
        if let Some(h) = &s.helper {
            let _ = h.lines.send(format!("open {slot} {} {url}", s.opened));
        }
        Ok(())
    }

    fn send(w: &WebviewWindow, line: String) {
        if let Some(h) = windows().get(w.label()).and_then(|s| s.helper.as_ref()) {
            let _ = h.lines.send(line);
        }
    }

    pub fn layout(w: &WebviewWindow, slot: usize, l: Layout) {
        let px = |v: f64| (v * l.dpr).round() as i32;
        send(w, format!("layout {slot} {} {} {} {} {} {} {} {} {} {} {} {} {} {}", px(l.x), px(l.y), px(l.x + l.w) - px(l.x), px(l.y + l.h) - px(l.y), px(l.radius), l.zs, l.zx, l.zy, l.aspect, px(l.cx), px(l.cy), px(l.tw), px(l.th), i32::from(l.visible)));
    }

    pub fn hold(w: &WebviewWindow, slot: usize, ms: u16) {
        send(w, format!("hold {slot} {ms}"));
    }

    pub fn stats(w: &WebviewWindow, slot: usize) -> Option<Stats> {
        windows().get(w.label())?.stats.get(&slot).map(|(_, s)| s.clone())
    }

    pub fn grab(w: &WebviewWindow, slot: usize, max_width: u32) -> Picture {
        let (tx, rx) = channel();
        {
            let mut all = windows();
            let s = all.get_mut(w.label())?;
            s.helper.as_ref()?.lines.send(format!("grab {slot} {max_width}")).ok()?;
            s.grabs.entry(slot).or_default().push(tx);
        }
        rx.recv_timeout(Duration::from_secs(5)).ok()?
    }

    pub fn close(w: &WebviewWindow, slot: usize) {
        let mut all = windows();
        let Some(s) = all.get_mut(w.label()) else { return };
        if s.stats.remove(&slot).is_some() {
            if let Some(h) = &s.helper {
                let _ = h.lines.send(format!("close {slot}"));
            }
        }
    }
}

#[cfg(not(any(target_os = "windows", native_player)))]
mod platform {
    use super::{Layout, Stats};
    use tauri::WebviewWindow;
    pub fn available() -> bool {
        false
    }
    pub fn background(_: &WebviewWindow, _: (u8, u8, u8)) {}
    pub fn open(_: &WebviewWindow, _: usize, _: &str) -> Result<(), String> {
        Err("built without the native player".into())
    }
    pub fn layout(_: &WebviewWindow, _: usize, _: Layout) {}
    pub fn hold(_: &WebviewWindow, _: usize, _: u16) {}
    pub fn stats(_: &WebviewWindow, _: usize) -> Option<Stats> {
        None
    }
    pub fn grab(_: &WebviewWindow, _: usize, _: u32) -> Option<(u32, u32, Vec<u8>)> {
        None
    }
    pub fn close(_: &WebviewWindow, _: usize) {}
    pub fn window_closed(_: &str) {}
}

#[cfg(test)]
mod tests {
    use super::allowed;

    #[test]
    fn only_the_cores_player_route() {
        assert!(allowed("http://127.0.0.1:49796/mp4/0a1b?token=x_y-z"));
        for bad in [
            "http://127.0.0.1:49796/file/x",
            "http://127.0.0.1:80@evil.example/mp4/x",
            "http://127.0.0.1.evil.example/mp4/x",
            "https://127.0.0.1:1/mp4/x",
            "rtsp://127.0.0.1:1/mp4/x",
            "http://127.0.0.1:1/mp4/x\nopen 2 http://evil.example/",
            "http://127.0.0.1:1/mp4/x y",
        ] {
            assert!(!allowed(bad), "{bad}");
        }
    }
}
