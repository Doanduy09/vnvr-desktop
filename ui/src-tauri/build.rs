fn main() {
    native_player();
    tauri_build::build()
}

/// macOS: links the app's own video player (player/) when its libraries are
/// there: `go -C scripts/build-ffmpeg run . -player`. Without them the app is
/// built all the same and plays everything in the webview. Windows ships it as
/// a separate vnvr-player.exe.
fn native_player() {
    println!("cargo:rustc-check-cfg=cfg(native_player)");
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() != Ok("macos") {
        return;
    }
    let arch = if std::env::var("CARGO_CFG_TARGET_ARCH").as_deref() == Ok("x86_64") { "amd64" } else { "arm64" };
    let root = std::path::PathBuf::from(std::env::var("CARGO_MANIFEST_DIR").unwrap()).join("../..");
    let av = root.join(format!("core/third_party/bin/darwin_{arch}/player"));
    println!("cargo:rerun-if-changed=player");
    println!("cargo:rerun-if-changed={}", av.join("lib/libavcodec.a").display());
    if !av.join("lib/libavcodec.a").exists() {
        println!("cargo:warning=no player libraries for darwin_{arch}: building without the app's own H.265 player");
        return;
    }
    cc::Build::new()
        .files(["player/player.c", "player/present_mac.m"])
        .include(av.join("include"))
        .flag("-fobjc-arc")
        .flag("-Wno-deprecated-declarations")
        .flag("-mmacosx-version-min=11.0")
        .compile("vnvrplayer");
    println!("cargo:rustc-link-search=native={}", av.join("lib").display());
    for lib in ["avformat", "avcodec", "avutil"] {
        println!("cargo:rustc-link-lib=static={lib}");
    }
    for f in ["AVFoundation", "Cocoa", "CoreMedia", "CoreVideo", "CoreFoundation", "QuartzCore", "WebKit", "VideoToolbox"] {
        println!("cargo:rustc-link-lib=framework={f}");
    }
    // FFmpeg asks for the macOS version with @available, whose helper is in
    // clang's own library; rustc links without it.
    let dir = std::process::Command::new("xcrun").args(["clang", "--print-runtime-dir"]).output().expect("xcrun clang");
    println!("cargo:rustc-link-arg={}/libclang_rt.osx.a", String::from_utf8_lossy(&dir.stdout).trim());
    println!("cargo:rustc-cfg=native_player");
}
