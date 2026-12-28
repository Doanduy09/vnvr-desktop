**English** · [Tiếng Việt](testing-windows.vi.md)

# Testing on Windows

Windows is the main release platform. The public repository builds on GitHub-hosted runners.
There are two layers of testing: automated, and by hand with the installer and real devices.

## 1. Automated checks

```sh
gh workflow run ci.yml --ref <branch> -f runners=github
gh workflow run release.yml --ref <branch> -f mac=github -f windows=github   # builds installers, artifact vnvr-windows_amd64
```

Pass the options: the default for a manual run is the maintainers' own self-hosted runners.

To run them on your own Windows computer you need Git, Visual Studio 2022 **Build Tools** (workload *Desktop
development with C++*), the WebView2 Runtime (included in Windows 11), Go, Node.js with pnpm, and Rust:

```powershell
cd core; go vet ./...; go test ./...
cd ../ui; pnpm install --frozen-lockfile; pnpm check; pnpm test; node scripts/i18n-extract.mjs --strict
pnpm sidecars
cd src-tauri; cargo check --locked; cargo test --locked
cd ..; pnpm bundle --bundles nsis
```

## 2. Manual checks with the installer

Run the installer (on the same LAN as a recorder if you want to test real devices), then check:

- [ ] The installer registers the `vnvr-core` service (*services.msc*: Running, Automatic); uninstalling removes it.
- [ ] Open the app: it connects to the service through the named pipe without asking for admin rights.
- [ ] The LAN scan finds the recorder (including recorders that do not answer multicast, shown as TCP).
- [ ] Add a recorder: the password is stored with DPAPI and it still connects after a reboot.
- [ ] Live: grid, zoom, full screen, HD/SD, no distorted picture when switching cameras.
- [ ] Playback: timeline, 1–8× speed, a saved MP4 clip opens in the Windows player.
- [ ] PTZ and presets.
- [ ] People/vehicle AI uses the GPU (DirectML); watch CPU/GPU use in Task Manager.
- [ ] Recording on this computer: the switch, schedule, event recording; the computer does not sleep while recording.
- [ ] Hub: turn on Hub, pair another computer, watch remotely.
- [ ] Hub on a network Windows marks **Public** (also after updating from an older version): a phone pairs with nothing changed on the computer.
- [ ] In normal use Windows Firewall does not ask to open a port (the core listens on 127.0.0.1 only; receiving a handover over the network temporarily opens a LAN port).
- [ ] Restart Windows: the service starts before sign-in.

## 3. Measuring the AI on the GPU (DirectML)

The DirectML part was written and cross-built on a Mac. CI only shows that the DLLs load and that the CPU takes over:
**it has not run on a Windows computer with a GPU yet.** Do this on one before a release. Note the CPU, GPU, driver
and Windows versions.

Open PowerShell in VNVR's install folder, with a video of about a minute that shows people and vehicles (`$v`):

```powershell
$v = "C:\test\clip.mp4"
.\vnvr-ai.exe -file $v > gpu.jsonl                       # GPU, Tiny
.\vnvr-ai.exe -file $v -model nano > gpu-nano.jsonl      # GPU, Nano
.\vnvr-ai.exe -file $v -accel=false > cpu.jsonl          # CPU, Nano (as in earlier versions)
.\vnvr-ai.exe -file $v -accel=false -model tiny > cpu-tiny.jsonl
```

Each run prints to stderr:

- a line `vnvr-ai ready … provider=directml`. If it says `provider=cpu`, the line `GPU not used` before it tells why;
- at the end `per-frame=… ms`, decoding included. Run each command three times and take the middle number.

Compare **the same model**: `gpu-nano` with `cpu`, and `gpu` with `cpu-tiny`. They must find nearly the same people
and vehicles.

- [ ] **Same answers:** in the repository, `go test -run TestOpenRealModel -v ./internal/ai/ort` (from `core/`, with
  `VNVR_ORT_LIB` and `VNVR_AI_MODELS` set) prints `provider directml` and the difference from the CPU.
- [ ] **Many cameras:** turn the AI on for 1, 4, 8, then 16 cameras. Note each camera's frames per second and detection
  time on the AI page, and the CPU of `vnvr-ai` and the GPU in Task Manager. The limit is where every camera still gets
  5 frames per second; correct `recommendedMax` with it (8 today, never verified).
- [ ] **In the service:** the AI page shows DirectML while `vnvr-core` runs as the Windows service, also after a restart
  before anybody signs in.
- [ ] **Losing the GPU while running:** press `Win+Ctrl+Shift+B` (restarts the display driver), or run `dxcap -forcetdr`
  (needs Windows' Graphics Tools). Events must keep coming; the AI page may change to CPU.
- [ ] **No usable GPU:** rename `ai\DirectML.dll` and restart the service, and try a virtual machine. The AI must run on
  the CPU.
- [ ] **Sleep and wake**, and a **driver update**, while the AI runs: it goes on.
- [ ] **24 hours** with the usual cameras: the memory of `vnvr-ai` does not keep growing.
- [ ] **Laptop with two GPUs:** see in Task Manager which one is used (VNVR takes the first).

## Installers built on a Mac

An installer from `scripts/build-windows-on-mac.sh` has never run on Windows. Before publishing it, install it,
upgrade from an older version and uninstall it on a real Windows computer.
