//! How busy each process keeps the graphics chip, without administrator
//! rights: macOS counts the time of every GPU client in the I/O registry,
//! Windows has the "GPU Engine" performance counters (what Task Manager shows).

use std::collections::HashMap;

/// Percent of one GPU engine used by one process.
#[derive(Debug, Clone, PartialEq)]
pub struct Load {
    pub pid: u32,
    /// The engine (3D, video decode…); Apple's chips report one.
    pub engine: String,
    pub percent: f32,
}

/// The engine these processes together keep busiest, and what each uses of it.
/// Engines work side by side, so adding them up would say nothing.
pub fn busiest(loads: &[Load], ours: impl Fn(u32) -> bool) -> HashMap<u32, f32> {
    let mut engines: HashMap<&str, HashMap<u32, f32>> = HashMap::new();
    for l in loads.iter().filter(|l| ours(l.pid)) {
        *engines.entry(&l.engine).or_default().entry(l.pid).or_default() += l.percent;
    }
    let sum = |m: &HashMap<u32, f32>| m.values().sum::<f32>();
    let mut top = engines.into_values().max_by(|a, b| sum(a).total_cmp(&sum(b))).unwrap_or_default();
    // Rounding and the edges of the interval can pass 100 a little.
    let over = sum(&top) / 100.0;
    if over > 1.0 {
        top.values_mut().for_each(|v| *v /= over);
    }
    top
}

#[cfg(target_os = "macos")]
mod os {
    use super::Load;
    use std::collections::HashMap;
    use std::ffi::{c_char, c_void, CStr};
    use std::time::Instant;

    type CF = *const c_void;
    const UTF8: u32 = 0x0800_0100;
    const SINT64: isize = 4;

    #[link(name = "IOKit", kind = "framework")]
    extern "C" {
        fn IOServiceMatching(name: *const c_char) -> CF;
        fn IOServiceGetMatchingServices(port: u32, matching: CF, it: *mut u32) -> i32;
        fn IOIteratorNext(it: u32) -> u32;
        fn IOObjectRelease(o: u32) -> i32;
        fn IORegistryEntryGetChildIterator(e: u32, plane: *const c_char, it: *mut u32) -> i32;
        fn IORegistryEntryGetRegistryEntryID(e: u32, id: *mut u64) -> i32;
        fn IORegistryEntryCreateCFProperty(e: u32, key: CF, alloc: CF, options: u32) -> CF;
    }
    #[link(name = "CoreFoundation", kind = "framework")]
    extern "C" {
        fn CFStringCreateWithCString(alloc: CF, s: *const c_char, enc: u32) -> CF;
        fn CFStringGetCString(s: CF, buf: *mut c_char, size: isize, enc: u32) -> u8;
        fn CFGetTypeID(v: CF) -> usize;
        fn CFStringGetTypeID() -> usize;
        fn CFArrayGetTypeID() -> usize;
        fn CFDictionaryGetTypeID() -> usize;
        fn CFNumberGetTypeID() -> usize;
        fn CFArrayGetCount(a: CF) -> isize;
        fn CFArrayGetValueAtIndex(a: CF, i: isize) -> CF;
        fn CFDictionaryGetValue(d: CF, key: CF) -> CF;
        fn CFNumberGetValue(n: CF, typ: isize, out: *mut c_void) -> u8;
        fn CFRelease(v: CF);
    }

    /// A CoreFoundation value this code must release.
    struct Owned(CF);
    impl Owned {
        fn string(s: &CStr) -> Self {
            // SAFETY: s is a NUL-terminated string that outlives the call.
            Owned(unsafe { CFStringCreateWithCString(std::ptr::null(), s.as_ptr(), UTF8) })
        }
    }
    impl Drop for Owned {
        fn drop(&mut self) {
            if !self.0.is_null() {
                // SAFETY: created by a Create function and released once.
                unsafe { CFRelease(self.0) }
            }
        }
    }

    struct Client {
        pid: u32,
        /// Nanoseconds of GPU time since the client was made.
        busy: u64,
    }

    /// "pid 410, WindowServer"
    pub(super) fn creator_pid(s: &str) -> Option<u32> {
        s.strip_prefix("pid ")?.split(',').next()?.trim().parse().ok()
    }

    /// Every GPU client by registry id; None where the driver counts no time.
    fn clients() -> Option<HashMap<u64, Client>> {
        let usage = Owned::string(c"AppUsage");
        let creator = Owned::string(c"IOUserClientCreator");
        let time = Owned::string(c"accumulatedGPUTime");
        let mut out = HashMap::new();
        let mut counted = false;
        // SAFETY: every object from an iterator and every created value is
        // released; values read out of a container are used while it lives, and
        // each value's type is checked before use.
        unsafe {
            let mut gpus = 0;
            // The matching dictionary is consumed by the call.
            if IOServiceGetMatchingServices(0, IOServiceMatching(c"IOAccelerator".as_ptr()), &mut gpus) != 0 {
                return None;
            }
            loop {
                let gpu = IOIteratorNext(gpus);
                if gpu == 0 {
                    break;
                }
                let mut kids = 0;
                if IORegistryEntryGetChildIterator(gpu, c"IOService".as_ptr(), &mut kids) == 0 {
                    loop {
                        let kid = IOIteratorNext(kids);
                        if kid == 0 {
                            break;
                        }
                        let list = Owned(IORegistryEntryCreateCFProperty(kid, usage.0, std::ptr::null(), 0));
                        if !list.0.is_null() && CFGetTypeID(list.0) == CFArrayGetTypeID() {
                            counted = true;
                            let mut busy = 0u64;
                            for i in 0..CFArrayGetCount(list.0) {
                                let d = CFArrayGetValueAtIndex(list.0, i);
                                if d.is_null() || CFGetTypeID(d) != CFDictionaryGetTypeID() {
                                    continue;
                                }
                                let n = CFDictionaryGetValue(d, time.0);
                                let mut v = 0i64;
                                if !n.is_null() && CFGetTypeID(n) == CFNumberGetTypeID() && CFNumberGetValue(n, SINT64, (&raw mut v).cast()) != 0 {
                                    busy += v.max(0) as u64;
                                }
                            }
                            let name = Owned(IORegistryEntryCreateCFProperty(kid, creator.0, std::ptr::null(), 0));
                            let mut buf = [0 as c_char; 256];
                            let mut id = 0u64;
                            if !name.0.is_null()
                                && CFGetTypeID(name.0) == CFStringGetTypeID()
                                && CFStringGetCString(name.0, buf.as_mut_ptr(), buf.len() as isize, UTF8) != 0
                                && IORegistryEntryGetRegistryEntryID(kid, &mut id) == 0
                            {
                                if let Some(pid) = CStr::from_ptr(buf.as_ptr()).to_str().ok().and_then(creator_pid) {
                                    out.insert(id, Client { pid, busy });
                                }
                            }
                        }
                        IOObjectRelease(kid);
                    }
                    IOObjectRelease(kids);
                }
                IOObjectRelease(gpu);
            }
            IOObjectRelease(gpus);
        }
        counted.then_some(out)
    }

    #[derive(Default)]
    pub struct Gpu(Option<(Instant, HashMap<u64, Client>)>);

    impl Gpu {
        /// Since the last call; None the first time and where nothing is counted.
        pub fn sample(&mut self) -> Option<Vec<Load>> {
            let now = Instant::now();
            let next = clients()?;
            let last = self.0.replace((now, next));
            let (then, before) = last?;
            let span = now.duration_since(then).as_nanos() as f32;
            let (_, next) = self.0.as_ref()?;
            Some(
                next.iter()
                    .map(|(id, c)| {
                        let was = before.get(id).map_or(0, |b| b.busy);
                        Load { pid: c.pid, engine: String::new(), percent: c.busy.saturating_sub(was) as f32 / span.max(1.0) * 100.0 }
                    })
                    .collect(),
            )
        }
    }
}

#[cfg(target_os = "windows")]
mod os {
    use super::Load;
    use windows_sys::Win32::System::Performance::{
        PdhAddEnglishCounterW, PdhCloseQuery, PdhCollectQueryData, PdhGetFormattedCounterArrayW, PdhOpenQueryW, PDH_CSTATUS_NEW_DATA,
        PDH_CSTATUS_VALID_DATA, PDH_FMT_COUNTERVALUE_ITEM_W, PDH_FMT_DOUBLE, PDH_HCOUNTER, PDH_HQUERY, PDH_MORE_DATA,
    };

    #[derive(Default)]
    pub struct Gpu {
        open: Option<(PDH_HQUERY, PDH_HCOUNTER)>,
        /// No such counters here: a virtual machine, an old driver.
        absent: bool,
    }
    // SAFETY: the handles are used by one thread at a time (Sampler's lock).
    unsafe impl Send for Gpu {}

    impl Drop for Gpu {
        fn drop(&mut self) {
            if let Some((q, _)) = self.open {
                // SAFETY: opened by sample and closed once.
                unsafe { PdhCloseQuery(q) };
            }
        }
    }

    impl Gpu {
        fn start(&mut self) -> Option<(PDH_HQUERY, PDH_HCOUNTER)> {
            if self.absent {
                return None;
            }
            if self.open.is_none() {
                let path: Vec<u16> = "\\GPU Engine(*)\\Utilization Percentage\0".encode_utf16().collect();
                let (mut q, mut c): (PDH_HQUERY, PDH_HCOUNTER) = (std::ptr::null_mut(), std::ptr::null_mut());
                // SAFETY: out pointers are valid; path is NUL-terminated.
                unsafe {
                    if PdhOpenQueryW(std::ptr::null(), 0, &mut q) != 0 {
                        self.absent = true;
                        return None;
                    }
                    if PdhAddEnglishCounterW(q, path.as_ptr(), 0, &mut c) != 0 {
                        PdhCloseQuery(q);
                        self.absent = true;
                        return None;
                    }
                }
                self.open = Some((q, c));
            }
            self.open
        }

        /// Since the last call; None the first time and where nothing is counted.
        pub fn sample(&mut self) -> Option<Vec<Load>> {
            let (q, c) = self.start()?;
            // SAFETY: the buffer is as large as PDH asked for and aligned for
            // its items; the names it points to are inside the same buffer.
            unsafe {
                if PdhCollectQueryData(q) != 0 {
                    return None;
                }
                let (mut size, mut count) = (0u32, 0u32);
                if PdhGetFormattedCounterArrayW(c, PDH_FMT_DOUBLE, &mut size, &mut count, std::ptr::null_mut()) != PDH_MORE_DATA {
                    return None;
                }
                let item = std::mem::size_of::<PDH_FMT_COUNTERVALUE_ITEM_W>();
                let mut buf: Vec<PDH_FMT_COUNTERVALUE_ITEM_W> = Vec::with_capacity((size as usize).div_ceil(item));
                if PdhGetFormattedCounterArrayW(c, PDH_FMT_DOUBLE, &mut size, &mut count, buf.as_mut_ptr()) != 0 {
                    return None;
                }
                let items = std::slice::from_raw_parts(buf.as_ptr(), count as usize);
                Some(
                    items
                        .iter()
                        .filter(|i| matches!(i.FmtValue.CStatus, PDH_CSTATUS_VALID_DATA | PDH_CSTATUS_NEW_DATA))
                        .filter_map(|i| {
                            let len = (0..).take_while(|&n| *i.szName.add(n) != 0).count();
                            let name = String::from_utf16_lossy(std::slice::from_raw_parts(i.szName, len));
                            let (pid, engine) = super::engine_of(&name)?;
                            Some(Load { pid, engine, percent: i.FmtValue.Anonymous.doubleValue as f32 })
                        })
                        .collect(),
                )
            }
        }
    }
}

#[cfg(not(any(target_os = "macos", target_os = "windows")))]
mod os {
    #[derive(Default)]
    pub struct Gpu;

    impl Gpu {
        pub fn sample(&mut self) -> Option<Vec<super::Load>> {
            None
        }
    }
}

pub use os::Gpu;

/// "pid_1234_luid_0x0_0xA1B2_phys_0_eng_3_engtype_VideoDecode": the process,
/// and the engine it is on (which chip and which of its engines).
#[cfg(any(target_os = "windows", test))]
fn engine_of(instance: &str) -> Option<(u32, String)> {
    let (pid, engine) = instance.strip_prefix("pid_")?.split_once('_')?;
    Some((pid.parse().ok()?, engine.to_string()))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn l(pid: u32, engine: &str, percent: f32) -> Load {
        Load { pid, engine: engine.into(), percent }
    }

    #[test]
    fn takes_the_engine_our_processes_use_most() {
        // 9 is another app: its 90% must not decide.
        let loads = [l(1, "3d", 10.0), l(1, "decode", 20.0), l(2, "decode", 15.0), l(2, "3d", 5.0), l(9, "3d", 90.0)];
        let got = busiest(&loads, |pid| pid != 9);
        assert_eq!(got, HashMap::from([(1, 20.0), (2, 15.0)]));
    }

    #[test]
    fn adds_the_clients_of_a_process_and_stays_within_100() {
        let got = busiest(&[l(1, "", 60.0), l(1, "", 40.0), l(2, "", 100.0)], |_| true);
        assert_eq!(got, HashMap::from([(1, 50.0), (2, 50.0)]));
        assert!(busiest(&[], |_| true).is_empty());
    }

    #[test]
    fn reads_windows_instance_names() {
        assert_eq!(engine_of("pid_1234_luid_0x0_0xA1_phys_0_eng_3_engtype_3D"), Some((1234, "luid_0x0_0xA1_phys_0_eng_3_engtype_3D".into())));
        assert_eq!(engine_of("_Total"), None);
    }

    #[cfg(target_os = "macos")]
    #[test]
    fn reads_macos_creators() {
        assert_eq!(os::creator_pid("pid 410, WindowServer"), Some(410));
        assert_eq!(os::creator_pid("kernel"), None);
    }

    /// On a Mac with an Apple chip the window server always has clients.
    #[cfg(all(target_os = "macos", target_arch = "aarch64"))]
    #[test]
    fn measures_this_mac() {
        let mut g = Gpu::default();
        assert!(g.sample().is_none(), "two samples are needed");
        std::thread::sleep(std::time::Duration::from_millis(200));
        // A virtual Mac (CI) may count nothing.
        if let Some(loads) = g.sample() {
            assert!(loads.iter().all(|l| l.percent >= 0.0 && l.percent.is_finite()));
        }
    }
}
