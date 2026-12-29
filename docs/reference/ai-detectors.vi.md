[English](ai-detectors.md) · **Tiếng Việt**

# Bộ phát hiện AI

Mỗi máy có một bộ phát hiện mặc định, và mỗi camera có thể chọn bộ riêng: `builtin` (YOLOX, `models/manifest.json`), gói model `pack` hoặc plugin `http`. Mã nguồn: `core/internal/ai/detector`.

## Lớp

`classes` ánh xạ nhãn của bộ phát hiện sang lớp VNVR. `person` tạo sự kiện `person`; `bicycle`, `car`, `motorcycle`, `bus`, `truck` tạo `vehicle`; tên khác (`[a-z0-9_-]`, ≤ 32) tạo sự kiện `other` mang tên đó. Nhãn không ánh xạ bị bỏ qua. Không có `classes` thì dùng tên COCO.

## Gói model

Thư mục gồm `vnvr-model.json` (≤ 1 MiB) và tệp ONNX:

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

| Trường | Bắt buộc | Giá trị |
|---|---|---|
| `schema` | có | `1` |
| `id` | có | `[a-z0-9-]{1,40}`, không phải `builtin` |
| `name` / `version` | có | ≤ 80 / ≤ 40 ký tự |
| `license` / `source` | không | ≤ 100 / ≤ 500 ký tự |
| `file` | có | tên tệp trong thư mục, ≤ 500 MB |
| `sha256` | không | 64 chữ số hex, kiểm khi thêm |
| `format` | có | `yolox` (lưới thô `[1,N,5+C]`), `yolov5` (đã giải mã `[1,N,5+C]`), `yolov8` (`[1,4+C,N]`, cả YOLO11) |
| `input.width`, `height` | có | 32–1280, chia hết cho 32 |
| `input.color` | không | `rgb` (mặc định), `bgr` |
| `input.scale` | không | `255` (mặc định, giá trị 0–1), `1` (giữ 0–255) |
| `input.letterbox` | không | `center` (mặc định), `topleft` |
| `input.pad` | không | 0–255, mặc định 114 |
| `labels` | có | 1–2000 tên, đúng thứ tự đầu ra |
| `classes` | không | xem trên |
| `threshold` | không | 0.05–0.95, mặc định 0.35 |

Kết quả dưới `threshold` (tới một phần năm) vẫn được giữ cho bộ theo dõi: nó không mở track mới, chỉ nối track qua khung yếu.

## Plugin HTTP (tương thích DeepStack / CodeProject.AI)

```json
{ "id": "lab-gpu", "name": "GPU box", "url": "http://192.168.1.50:32168/v1/vision/detection",
  "classes": { "person": "person" }, "minConfidence": 0.4, "timeoutMs": 2000 }
```

Mỗi khung: `POST <url>`, `multipart/form-data` gồm `image` (JPEG, cạnh dài ≤ 1280) và `min_confidence`.

```json
{ "success": true, "predictions": [ { "label": "person", "confidence": 0.91, "x_min": 10, "y_min": 20, "x_max": 110, "y_max": 220 } ] }
```

- `minConfidence` 0.05–0.95 (mặc định 0.4); `timeoutMs` 200–10000 (mặc định 2000); phản hồi ≤ 1 MiB.
- Địa chỉ phải là loopback hoặc private; không theo chuyển hướng.
- Plugin chậm thì bỏ khung, không xếp hàng.

## Nhiều model trên một camera

`builtin` (YOLOX-s, hoặc Nano trên CPU), `builtin-nano`, các gói model và plugin đều chọn được theo camera. `ai.settings.set` nhận `models: [{id, zones}]` (tối đa 4; `zones` rỗng là toàn khung hình) và `detail` (phân tích luồng chính). `models` rỗng: bộ mặc định, trong mọi vùng của camera.

- Một sidecar chạy tất cả. Mỗi model nạp một lần, các camera dùng chung, nhả sau 30 s không ai dùng. Đổi model chỉ nối lại camera đó.
- Model có vùng chỉ nhận phần khung hình quanh vùng, và chỉ tính vật có điểm chân nằm trong vùng.
- Model không báo người hay xe chạy cách nhau khoảng 300 ms. Plugin chậm không bị chờ: nó nhận khung mới nhất khi trả lời xong.
- Vật được nhiều model cùng thấy thì gộp lại (IoU 0,45).
- Model lỗi được thử lại sau 30 s, rồi lâu dần tới 5 phút. Kênh chỉ báo lỗi khi không model nào chạy. `ai.status` có `models` cho từng kênh và `load` (tổng số model).
- Quét bản ghi dùng bộ mặc định.
- ONNX Runtime sập vì một model thì cả sidecar sập theo, rồi core khởi động lại.

## Thư viện model

App đọc `index.json` ở nhánh `index` của [vnvr-market](https://github.com/vnvr-app/vnvr-market) và chỉ tải file từ release `models` của repo đó, rồi so `sha256`. Model đi qua đúng các bước kiểm tra của một gói model.

## Nhà cung cấp AI

Mã nguồn: `core/internal/ai/ask`. Người dùng thêm tài khoản ở nhà cung cấp bằng khoá API; trong mã nguồn và RPC gọi là *service* (`ai.cloud.*`). Theo chu kỳ, core gửi một ảnh JPEG (toàn khung hoặc một vùng) kèm câu hỏi và nhận `yes`, `no` hoặc `unsure`. `yes` mở một sự kiện `other` mang tên câu hỏi; sự kiện kết thúc khi câu trả lời thôi là `yes`.

| Loại | API |
|---|---|
| `claude` | Messages API của Anthropic, JSON theo schema, `effort` thấp |
| `openai`, `gemini`, `openrouter`, `custom` | chat completions kiểu OpenAI; `custom` là máy chủ riêng, `http://` chỉ trong mạng LAN |
| `gdecision` | Decisions API của Google (`POST /v1beta/decisions`), câu hỏi kiểu `noul`: xác suất "có" từ 0 đến 1. Từ 0,7 là có, tới 0,3 là không, ở giữa là không chắc. Chưa dùng `choice` và `score` |
| `gvision` | Google Cloud Vision, tìm vật theo tên |

Khoá nằm trong kho mật khẩu của core, không có trong trả lời RPC, log hay thông báo lỗi. Không theo chuyển hướng. `dailyMax` giới hạn số ảnh mỗi ngày của một nhà cung cấp, còn nguyên sau khi khởi động lại. Câu hỏi dừng khi AI đang tạm ngừng hoặc đang tắt ở camera đó.

## Cờ của `vnvr-ai`

| Cờ | Nghĩa |
|---|---|
| `-detector <tệp.json>` | `{"type":"pack","dir":"…"}` hoặc `{"type":"http", …}` |
| `-no-models` | chạy không có ONNX Runtime và model có sẵn, khi mọi kênh chỉ dùng plugin HTTP |
| `-check-pack <thư mục>`, `-check-http <tệp.json>` | kiểm tra, in một dòng JSON `{"ok":…}`, mã thoát 0 khi đạt |
| `-try-pack <thư mục>` | chạy gói trên `picture.jpg` trong thư mục đó, in `{"ok":…,"seen":[…]}` |

## GPU, và CPU khi GPU hỏng

`-accel` (mặc định bật) dùng CoreML trên macOS và DirectML trên Windows; `-accel=false` ép chạy CPU. `provider` là thứ đang chạy: `coreml`, `directml`, `cpu` hoặc `http`. Đọc chữ trên biển số (OCR) và khuôn mặt luôn chạy CPU.

DirectML chỉ cho một lần suy luận tại một thời điểm trên mỗi phiên, nên các camera dùng chung bộ phát hiện lần lượt chờ nhau. Quá tải thì bỏ bớt khung, không camera nào bị ngắt. VNVR dùng GPU đầu tiên Windows liệt kê, trên laptop hai GPU thường là GPU tích hợp.

Nhận diện không được dừng vì GPU:

| Hỏng ở đâu | Xử lý |
|---|---|
| Thiếu `DirectML.dll`, không có GPU, không mở được model, khung thử lỗi hoặc quá 10 s | Chạy CPU ngay từ đầu |
| Đang chạy thì GPU báo lỗi, treo 5 s, hoặc trả về NaN/Inf | CPU làm thay trong cùng tiến trình, bắt đầu từ chính khung đó, tới khi sidecar khởi động lại |
| Driver làm sập sidecar | Core khởi động lại sidecar. Sập trong phút đầu, sập hai lần trong 30 phút, hoặc không khởi động nổi, thì thêm `-accel=false` trong 24 giờ. Bản ghi lỗi nằm trong log của core (`vnvr-ai crashed`) |
| Windows không có `dxcore.dll` (Windows 10 trước bản 2004) | ONNX Runtime vẫn khởi động; vẫn thử GPU như thường |

`-model auto` là YOLOX-s (416) trên GPU và YOLOX-Nano trên CPU, nên khi chuyển sang CPU thì cũng đổi model. Thông điệp `stats` mang `provider` và `model`, nên trạng thái đổi theo mà kênh không phải nối lại.

## RPC (chỉ trên máy này)

| Phương thức | Tham số → kết quả |
|---|---|
| `ai.status` | → `AIStatus` (cũng là thông báo) |
| `ai.settings.setMany` | `{items: [{deviceId, channel, enabled}]}` (≤ 256) |
| `ai.detectors.list` | → `{active, detectors}` |
| `ai.detectors.addPack` | `{path \| url, replace?, accept: true}` → `AIDetector`; `path` là thư mục hoặc `.zip`, `url` là `https://` tới `.zip` (≤ 500 MB, không phải địa chỉ LAN, chỉ trên máy này). Báo tiến độ bằng `ai.detectors.addProgress` `{id?, done, total}` |
| `ai.detectors.draft` | `{path \| url}` của file `.onnx` → `AIDraft`: những gì file ghi (`formats`, `counts`, cỡ ảnh, `labels`). Bước này không chạy model |
| `ai.detectors.draftTry` | `{model, deviceId?, channel?, picture?}` → `{picture, seen, ms}`; `seen` gồm mọi kết quả từ 0.05 trở lên |
| `ai.detectors.draftAdd` / `draftDrop` | `{model, accept: true}` → `AIDetector` (VNVR tự viết gói); `{id}` bỏ file đang mở |
| `ai.detectors.export` | `{id, folder}` → `{path}` của file `.zip` |
| `ai.detectors.addCancel` | dừng lần tải đang chạy |
| `ai.market.list` | → danh sách của thư viện (bản lưu lần trước khi mất mạng) |
| `ai.market.install` | `{id, version, replace?, accept: true}` → `AIDetector` |
| `ai.cloud.list` | → `{services, checks}`, không bao giờ kèm khoá |
| `ai.cloud.service.set` / `remove` | thêm, sửa hoặc bỏ một nhà cung cấp AI. Khi thêm, một ảnh vẽ sẵn được gửi thử trước |
| `ai.cloud.checks.set` / `test` | câu hỏi của một camera (≤ 4); gửi thử một ảnh |
| `ai.detectors.addHttp` | `{name, url, classes?, minConfidence?, timeoutMs?, accept: true}` → `AIDetector` |
| `ai.detectors.test` | `{id}` → `{ok, ms?, error?}` |
| `ai.detectors.select` / `remove` | `{id}` |
| `ai.files.remove` | xóa tệp AI đã tải (mọi kênh tắt) |

```ts
type AIState = 'off' | 'missing' | 'downloading' | 'starting' | 'running' | 'failed' | 'paused';
interface AIDetector { id: string; kind: 'builtin' | 'pack' | 'http'; name: string; version?: string;
  license?: string; source?: string; url?: string; classes: string[]; bytes?: number; error?: string }
```

Người thêm model chịu trách nhiệm về giấy phép của model đó.
