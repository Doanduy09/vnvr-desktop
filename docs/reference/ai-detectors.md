**English** · [Tiếng Việt](ai-detectors.vi.md)

# AI detectors

Each computer has a default detector and each camera can choose its own: `builtin` (YOLOX, `models/manifest.json`), a model `pack` or an `http` plugin. Code: `core/internal/ai/detector`.

## Classes

`classes` maps detector labels to VNVR classes. `person` creates `person` events; `bicycle`, `car`, `motorcycle`, `bus`, `truck` create `vehicle` events; any other name (`[a-z0-9_-]`, ≤ 32) creates an `other` event with that name. Unmapped labels are ignored. Without `classes`, the COCO names are used.

## Model pack

A folder with `vnvr-model.json` (≤ 1 MiB) and the ONNX file:

```json
{
  "schema": 1, "id": "helmet-yolov8n", "name": "Helmet detector", "version": "1.0.0",
  "license": "AGPL-3.0", "source": "https://example.org/helmet",
  "file": "model.onnx", "sha256": "…", "format": "yolov8",
  "input": { "width": 640, "height": 640, "color": "rgb", "scale": 255, "letterbox": "center", "pad": 114 },
  "labels": ["person", "helmet", "no-helmet"],
  "classes": { "person": "person", "no-helmet": "no-helmet" },
  "threshold": 0.35
}
```

| Field | Required | Value |
|---|---|---|
| `schema` | yes | `1` |
| `id` | yes | `[a-z0-9-]{1,40}`, not `builtin` |
| `name` / `version` | yes | ≤ 80 / ≤ 40 characters |
| `license` / `source` | no | ≤ 100 / ≤ 500 characters |
| `file` | yes | file name in the folder, ≤ 500 MB |
| `sha256` | no | 64 hex digits, checked when added |
| `format` | yes | `yolox` (raw grid `[1,N,5+C]`), `yolov5` (decoded `[1,N,5+C]`), `yolov8` (`[1,4+C,N]`, also YOLO11) |
| `input.width`, `height` | yes | 32–1280, divisible by 32 |
| `input.color` | no | `rgb` (default), `bgr` |
| `input.scale` | no | `255` (default, values 0–1), `1` (keep 0–255) |
| `input.letterbox` | no | `center` (default), `topleft` |
| `input.pad` | no | 0–255, default 114 |
| `labels` | yes | 1–2000 names in output order |
| `classes` | no | see above |
| `threshold` | no | 0.05–0.95, default 0.35 |

Detections under `threshold` (down to a fifth of it) are still kept for the tracker: they never start a track, they carry one through a weak frame.

## HTTP plugin (DeepStack / CodeProject.AI compatible)

```json
{ "id": "lab-gpu", "name": "GPU box", "url": "http://192.168.1.50:32168/v1/vision/detection",
  "classes": { "person": "person" }, "minConfidence": 0.4, "timeoutMs": 2000 }
```

Request per analysed frame: `POST <url>`, `multipart/form-data` with `image` (JPEG, long side ≤ 1280) and `min_confidence`.

```json
{ "success": true, "predictions": [ { "label": "person", "confidence": 0.91, "x_min": 10, "y_min": 20, "x_max": 110, "y_max": 220 } ] }
```

- `minConfidence` 0.05–0.95 (default 0.4); `timeoutMs` 200–10000 (default 2000); response ≤ 1 MiB.
- The address must be loopback or private; redirects are not followed.
- Frames are dropped, not queued, when the plugin is slow.

## Several models on one camera

`builtin` (YOLOX-s, or Nano on the CPU), `builtin-nano`, model packs and plugins can all be chosen per camera. `ai.settings.set` takes `models: [{id, zones}]` (at most 4; empty `zones` is the whole picture) and `detail` (analyse the main stream). Empty `models`: the default detector, in all of the camera's zones.

- One sidecar runs them all. Each model is loaded once, shared by the cameras, and let go after 30 s without use. Changing models reconnects only that camera.
- A model with zones gets only the part of the frame around them, and only objects whose foot point is inside count.
- A model that reports neither people nor vehicles runs about every 300 ms. A slow plugin is not waited for: it gets the newest frame once it has answered.
- What several models find is merged (IoU 0.45).
- A model that fails is tried again after 30 s, then less often, up to 5 minutes. A channel fails only when none of its models works. `ai.status` has `models` per channel and `load` (models in all).
- Recording scans use the default detector.
- If one model crashes ONNX Runtime the whole sidecar goes down, and the core restarts it.

## Model library

The app reads `index.json` on the `index` branch of [vnvr-market](https://github.com/vnvr-app/vnvr-market), downloads files only from that repository's `models` release and compares their `sha256`. A model then goes through the same checks as any pack.

## AI providers

Source: `core/internal/ai/ask`. The user adds an account at a provider with its API key; in code and RPC it is a *service* (`ai.cloud.*`). From time to time the core sends one JPEG (the whole picture or one zone) with a question and gets `yes`, `no` or `unsure`. `yes` opens an `other` event named after the question; it ends when the answer is no longer `yes`.

| Kind | API |
|---|---|
| `claude` | Anthropic's Messages API, JSON by schema, low `effort` |
| `openai`, `gemini`, `openrouter`, `custom` | OpenAI-style chat completions; `custom` is a server of one's own, `http://` only on the LAN |
| `gdecision` | Google's Decisions API (`POST /v1beta/decisions`), question type `noul`: a probability of yes from 0 to 1. At least 0.7 is yes, at most 0.3 is no, between them unsure. `choice` and `score` are not used yet |
| `gvision` | Google Cloud Vision, finds objects by name |

Keys are kept in the core's vault and never appear in RPC answers, logs or error messages. Redirects are not followed. `dailyMax` limits a provider's pictures a day and survives a restart. Questions wait while AI is paused or off for the camera.

## `vnvr-ai` flags

| Flag | Meaning |
|---|---|
| `-detector <file.json>` | `{"type":"pack","dir":"…"}` or `{"type":"http", …}` |
| `-no-models` | run without ONNX Runtime and the built-in models, when every channel only uses HTTP plugins |
| `-check-pack <dir>`, `-check-http <file.json>` | test, print one JSON line `{"ok":…}`, exit 0 on success |
| `-try-pack <dir>` | run the pack on `picture.jpg` in its folder, print `{"ok":…,"seen":[…]}` |

## GPU, and the CPU when it fails

`-accel` (on by default) uses CoreML on macOS and DirectML on Windows; `-accel=false` forces the CPU. `provider` is what runs now: `coreml`, `directml`, `cpu` or `http`. Plate reading (OCR) and faces always run on the CPU.

DirectML allows one inference at a time on a session, so the cameras sharing a detector take turns. Under too much load frames are skipped; no camera is disconnected. VNVR uses the first GPU Windows lists, on a laptop with two often the integrated one.

Detection must not stop because of the GPU:

| What fails | What happens |
|---|---|
| No `DirectML.dll`, no GPU, the model does not open, or the trial frame fails or takes over 10 s | The CPU from the start |
| While running, the GPU reports an error, hangs for 5 s or returns NaN/Inf | The CPU takes over in the same process, starting with that very frame, until the sidecar restarts |
| The driver takes the sidecar down | The core restarts it. After a crash in its first minute, two in 30 minutes, or when it cannot start, it adds `-accel=false` for 24 hours. The crash report is in the core's log (`vnvr-ai crashed`) |
| Windows has no `dxcore.dll` (Windows 10 before 2004) | ONNX Runtime still starts; the GPU is tried as usual |

`-model auto` is YOLOX-s (416) on the GPU and YOLOX-Nano on the CPU, so falling back also changes the model. `stats` messages carry `provider` and `model`, so the status follows without reconnecting a channel.

## RPC (this computer only)

| Method | Params → result |
|---|---|
| `ai.status` | → `AIStatus` (also a notification) |
| `ai.settings.setMany` | `{items: [{deviceId, channel, enabled}]}` (≤ 256) |
| `ai.detectors.list` | → `{active, detectors}` |
| `ai.detectors.addPack` | `{path \| url, replace?, accept: true}` → `AIDetector`; `path` is a folder or `.zip`, `url` an `https://` address of a `.zip` (≤ 500 MB, no LAN address, on this computer only). Progress comes as `ai.detectors.addProgress` `{id?, done, total}` |
| `ai.detectors.draft` | `{path \| url}` of an `.onnx` file → `AIDraft`: what the file says (`formats`, `counts`, picture size, `labels`). No code of the model runs |
| `ai.detectors.draftTry` | `{model, deviceId?, channel?, picture?}` → `{picture, seen, ms}`; `seen` holds everything from 0.05 up |
| `ai.detectors.draftAdd` / `draftDrop` | `{model, accept: true}` → `AIDetector` (a pack is written for it); `{id}` forgets the file |
| `ai.detectors.export` | `{id, folder}` → `{path}` of the `.zip` |
| `ai.detectors.addCancel` | stops the download that is running |
| `ai.market.list` | → the library's list (the last one when offline) |
| `ai.market.install` | `{id, version, replace?, accept: true}` → `AIDetector` |
| `ai.cloud.list` | → `{services, checks}`, never with a key |
| `ai.cloud.service.set` / `remove` | add, change or remove an AI provider. A drawn picture is sent first to try it |
| `ai.cloud.checks.set` / `test` | the questions of a camera (≤ 4); send one picture to try |
| `ai.detectors.addHttp` | `{name, url, classes?, minConfidence?, timeoutMs?, accept: true}` → `AIDetector` |
| `ai.detectors.test` | `{id}` → `{ok, ms?, error?}` |
| `ai.detectors.select` / `remove` | `{id}` |
| `ai.files.remove` | delete downloaded AI files (all channels off) |

```ts
type AIState = 'off' | 'missing' | 'downloading' | 'starting' | 'running' | 'failed' | 'paused';
interface AIDetector { id: string; kind: 'builtin' | 'pack' | 'http'; name: string; version?: string;
  license?: string; source?: string; url?: string; classes: string[]; bytes?: number; error?: string }
```

The licence of an added model is the responsibility of whoever adds it.
