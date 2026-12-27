package main

// The app's native video player (ui/src-tauri/player) links a second, much
// smaller build of the same pinned FFmpeg: demux fragmented MP4 over HTTP and
// decode H.264/H.265 on the GPU, nothing else. `-player` makes it:
//
//	darwin_*       static libraries in core/third_party/bin/<target>/player/,
//	               which the app's build.rs links (cargo feature native-player)
//	windows_amd64  vnvr-player.exe in core/third_party/bin/windows_amd64/,
//	               shipped beside the app as a sidecar

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

func playerArgs(tgt string) ([]string, error) {
	args := []string{
		"--disable-everything",
		"--disable-autodetect",
		"--disable-shared", "--enable-static",
		"--disable-programs", "--disable-doc", "--disable-debug",
		"--disable-avdevice", "--disable-avfilter", "--disable-swscale", "--disable-swresample",
		"--enable-pic",
		"--enable-protocol=http,tcp",
		"--enable-demuxer=mov",
		"--enable-parser=h264,hevc",
		"--enable-decoder=h264,hevc",
		"--enable-bsf=h264_mp4toannexb,hevc_mp4toannexb,extract_extradata",
	}
	switch tgt {
	case "darwin_arm64", "darwin_amd64":
		if runtime.GOOS != "darwin" {
			return nil, fmt.Errorf("%s: build on a Mac (VideoToolbox needs Apple's SDK)", tgt)
		}
		arch := map[string]string{"darwin_arm64": "arm64", "darwin_amd64": "x86_64"}[tgt]
		flags := "-arch " + arch + " -mmacosx-version-min=" + macOSMin
		args = append(args,
			"--arch="+arch, "--target-os=darwin",
			"--cc=clang", "--extra-cflags="+flags, "--extra-ldflags="+flags,
			"--enable-pthreads", "--enable-videotoolbox",
			"--enable-hwaccel=h264_videotoolbox,hevc_videotoolbox",
		)
		if arch != hostArch() {
			args = append(args, "--enable-cross-compile")
		}
	case "windows_amd64":
		if runtime.GOOS == "windows" {
			return nil, errors.New("windows_amd64: cross-compile with mingw-w64 on Linux or macOS")
		}
		args = append(args,
			"--arch=x86_64", "--target-os=mingw32", "--enable-cross-compile",
			"--cross-prefix=x86_64-w64-mingw32-",
			"--enable-w32threads", "--enable-d3d11va",
			"--enable-hwaccel=h264_d3d11va,h264_d3d11va2,hevc_d3d11va,hevc_d3d11va2",
		)
	default:
		return nil, fmt.Errorf("the player is built for darwin_arm64, darwin_amd64 and windows_amd64, not %q", tgt)
	}
	return args, nil
}

// buildPlayer configures and builds the libraries in a fresh tree, then
// installs what the app needs.
func buildPlayer(root, work, tgt string, data []byte, l lock, args []string, jobs int, keep bool) error {
	src := filepath.Join(work, "player-"+l.Version+"-"+tgt)
	prefix := src + "-out"
	if err := errors.Join(os.RemoveAll(src), os.RemoveAll(prefix)); err != nil {
		return err
	}
	if err := extract(data, src); err != nil {
		return fmt.Errorf("extract: %w", err)
	}
	args = append(args, "--prefix="+prefix)
	fmt.Printf("build-ffmpeg: player libraries %s %s\n", l.Version, tgt)
	if err := sh(src, nil, append([]string{"./configure"}, args...)...); err != nil {
		return fmt.Errorf("configure (see %s): %w", filepath.Join(src, "ffbuild", "config.log"), err)
	}
	if err := licenseIsLGPL(src); err != nil {
		return err
	}
	if err := sh(src, nil, "make", "-j"+strconv.Itoa(max(jobs, 1))); err != nil {
		return fmt.Errorf("make: %w", err)
	}
	if err := sh(src, nil, "make", "install"); err != nil {
		return fmt.Errorf("make install: %w", err)
	}

	out := filepath.Join(root, "core", "third_party", "bin", tgt)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	lic, err := licenseText(src)
	if err != nil {
		return err
	}
	if tgt == "windows_amd64" {
		sources := filepath.Join(root, "ui", "src-tauri", "player")
		exe := filepath.Join(out, "vnvr-player.exe")
		cc := []string{"x86_64-w64-mingw32-gcc", "-O2", "-Wall", "-static", "-s", "-D_WIN32_WINNT=0x0A00",
			"-I" + filepath.Join(prefix, "include"),
			filepath.Join(sources, "player.c"), filepath.Join(sources, "win_main.c"),
			"-o", exe, "-L" + filepath.Join(prefix, "lib")}
		cc = append(cc, strings.Fields("-lavformat -lavcodec -lavutil -ld3d11 -ldxgi -ldxguid -lgdi32 -luser32 -lws2_32 -lbcrypt -lsecur32 -lole32 -lstrmiids -luuid -lpthread")...)
		if err := sh(root, nil, cc...); err != nil {
			return fmt.Errorf("vnvr-player.exe: %w", err)
		}
		if err := writeFile(filepath.Join(out, "vnvr-player-LICENSE.txt"), lic, 0o644); err != nil {
			return err
		}
		fmt.Println("build-ffmpeg:", exe)
	} else {
		dst := filepath.Join(out, "player")
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		if err := os.Rename(prefix, dst); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(dst, "LICENSE.txt"), lic, 0o644); err != nil {
			return err
		}
		fmt.Println("build-ffmpeg:", dst)
	}
	if keep {
		return nil
	}
	return errors.Join(os.RemoveAll(src), os.RemoveAll(prefix))
}
