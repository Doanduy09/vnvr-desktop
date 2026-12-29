//! CPU, memory and GPU VNVR uses, in three parts: the app window (this process and
//! the webview processes that draw it), the VNVR service (`vnvr-core`, also
//! one this app did not start: the Windows service, a LaunchAgent), and what
//! the service runs (video engine, converter, AI). Other processes are not read.

use std::collections::{HashMap, HashSet};
use std::sync::Mutex;

use serde::Serialize;
use sysinfo::{MemoryRefreshKind, Pid, ProcessRefreshKind, ProcessesToUpdate, System};
use tauri::State;

use crate::usage_gpu::{busiest, Gpu};

#[derive(Debug, Default, Clone, Copy, Serialize)]
pub struct Part {
    /// Percent of the whole machine.
    cpu: f32,
    /// Bytes.
    memory: u64,
    /// Percent of the graphics engine VNVR keeps busiest; None where the
    /// system does not say.
    gpu: Option<f32>,
}

#[derive(Debug, Default, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Usage {
    app: Part,
    service: Part,
    helpers: Part,
    /// Bytes of memory in this computer; 0 where the system does not say.
    memory_total: u64,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum Group {
    App,
    Service,
    Helper,
}

struct Proc {
    pid: u32,
    parent: Option<u32>,
    core: bool,
}

/// Which part each of VNVR's processes belongs to. `own` are pids of the app
/// that are not its children (macOS starts webview processes through launchd).
fn classify(procs: &[Proc], me: u32, own: &HashSet<u32>) -> HashMap<u32, Group> {
    let mut children: HashMap<u32, Vec<&Proc>> = HashMap::new();
    for p in procs {
        if let Some(parent) = p.parent {
            children.entry(parent).or_default().push(p);
        }
    }
    let mut out = HashMap::new();
    let mut walk = |root: u32, group: Group| {
        let mut queue = vec![root];
        while let Some(pid) = queue.pop() {
            for child in children.get(&pid).into_iter().flatten() {
                if !child.core && !out.contains_key(&child.pid) {
                    out.insert(child.pid, group);
                    queue.push(child.pid);
                }
            }
        }
    };
    // The service's own first: the app's walk stops at it.
    for core in procs.iter().filter(|p| p.core) {
        walk(core.pid, Group::Helper);
    }
    walk(me, Group::App);
    for pid in own {
        walk(*pid, Group::App);
    }
    out.extend(own.iter().map(|pid| (*pid, Group::App)));
    out.insert(me, Group::App);
    for core in procs.iter().filter(|p| p.core) {
        out.insert(core.pid, Group::Service);
    }
    out
}

/// WebKit's content, GPU and network processes working for this app.
#[cfg(target_os = "macos")]
fn webview_pids(sys: &System, me: u32) -> HashSet<u32> {
    extern "C" {
        // libSystem: the app a process works for. Not in the public headers.
        fn responsibility_get_pid_responsible_for_pid(pid: libc::pid_t) -> libc::pid_t;
    }
    // SAFETY: takes a pid and returns one; no memory is shared.
    let responsible = |pid: u32| unsafe { responsibility_get_pid_responsible_for_pid(pid as libc::pid_t) };
    // In `tauri dev` the responsible app is the terminal, for the app and for its webviews.
    let mine = responsible(me);
    sys.processes()
        .iter()
        .filter(|(_, p)| p.name().to_string_lossy().starts_with("com.apple.WebKit."))
        .map(|(pid, _)| pid.as_u32())
        .filter(|pid| responsible(*pid) == mine)
        .collect()
}

#[cfg(not(target_os = "macos"))]
fn webview_pids(_: &System, _: u32) -> HashSet<u32> {
    HashSet::new()
}

/// The number Activity Monitor calls Memory; resident size where it cannot be read.
#[cfg(target_os = "macos")]
fn memory_of(pid: u32, resident: u64) -> u64 {
    // SAFETY: proc_pid_rusage fills the struct of the flavor asked for.
    unsafe {
        let mut info: libc::rusage_info_v2 = std::mem::zeroed();
        let r = libc::proc_pid_rusage(pid as libc::c_int, libc::RUSAGE_INFO_V2, (&raw mut info).cast());
        if r == 0 { info.ri_phys_footprint } else { resident }
    }
}

#[cfg(not(target_os = "macos"))]
fn memory_of(_: u32, resident: u64) -> u64 {
    resident
}

/// Keeps the last sample: CPU and GPU are measured between two of them.
#[derive(Default)]
pub struct Sampler(Mutex<(System, Gpu)>);

impl Sampler {
    fn sample(&self) -> Usage {
        let mut last = self.0.lock().unwrap_or_else(|e| e.into_inner());
        let (sys, gpu) = &mut *last;
        sys.refresh_processes_specifics(ProcessesToUpdate::All, true, ProcessRefreshKind::nothing().with_cpu().with_memory());
        let me = std::process::id();
        let procs: Vec<Proc> = sys
            .processes()
            .iter()
            // Linux lists threads too.
            .filter(|(_, p)| p.thread_kind().is_none())
            .map(|(pid, p)| Proc {
                pid: pid.as_u32(),
                parent: p.parent().map(Pid::as_u32),
                core: matches!(p.name().to_str(), Some("vnvr-core" | "vnvr-core.exe")),
            })
            .collect();
        let groups = classify(&procs, me, &webview_pids(sys, me));
        let cores = std::thread::available_parallelism().map_or(1, |n| n.get()) as f32;
        if sys.total_memory() == 0 {
            sys.refresh_memory_specifics(MemoryRefreshKind::nothing().with_ram());
        }
        let mut usage = Usage { memory_total: sys.total_memory(), ..Usage::default() };
        let gpu = gpu.sample().map(|loads| busiest(&loads, |pid| groups.contains_key(&pid)));
        if gpu.is_some() {
            for part in [&mut usage.app, &mut usage.service, &mut usage.helpers] {
                part.gpu = Some(0.0);
            }
        }
        for (pid, group) in groups {
            let Some(p) = sys.process(Pid::from_u32(pid)) else { continue };
            let part = match group {
                Group::App => &mut usage.app,
                Group::Service => &mut usage.service,
                Group::Helper => &mut usage.helpers,
            };
            part.cpu += p.cpu_usage() / cores;
            part.memory += memory_of(pid, p.memory());
            if let (Some(sum), Some(gpu)) = (&mut part.gpu, &gpu) {
                *sum += gpu.get(&pid).copied().unwrap_or(0.0);
            }
        }
        usage
    }
}

#[tauri::command]
pub async fn app_usage(sampler: State<'_, Sampler>) -> Result<Usage, String> {
    Ok(sampler.sample())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn p(pid: u32, parent: u32, core: bool) -> Proc {
        Proc { pid, parent: Some(parent), core }
    }

    #[test]
    fn counts_the_app_the_service_and_its_helpers() {
        // 10 is the app: a webview (11), the core it started (20) with the video
        // engine (21) and its converter (22). 90 is someone else's.
        let procs = [p(10, 1, false), p(11, 10, false), p(20, 10, true), p(21, 20, false), p(22, 21, false), p(30, 1, false), p(31, 30, false), p(90, 1, false)];
        let g = classify(&procs, 10, &HashSet::from([30]));
        assert_eq!(g.get(&10), Some(&Group::App));
        assert_eq!(g.get(&11), Some(&Group::App));
        assert_eq!(g.get(&30), Some(&Group::App));
        assert_eq!(g.get(&31), Some(&Group::App));
        assert_eq!(g.get(&20), Some(&Group::Service));
        assert_eq!(g.get(&21), Some(&Group::Helper));
        assert_eq!(g.get(&22), Some(&Group::Helper));
        assert_eq!(g.get(&90), None);
    }

    #[test]
    fn counts_a_service_the_app_did_not_start() {
        let g = classify(&[p(10, 1, false), p(20, 1, true), p(21, 20, false)], 10, &HashSet::new());
        assert_eq!(g.get(&20), Some(&Group::Service));
        assert_eq!(g.get(&21), Some(&Group::Helper));
    }

    #[test]
    fn measures_itself() {
        let u = Sampler::default().sample();
        assert!(u.app.memory > 0);
        assert!(u.memory_total > u.app.memory);
    }
}
