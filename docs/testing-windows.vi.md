[English](testing-windows.md) · **Tiếng Việt**

# Chạy thử trên Windows

Windows là nền tảng phát hành chính. Kho công khai build trên máy do GitHub cung cấp (GitHub-hosted runner).
Có hai lớp kiểm tra: tự động, và bằng tay với bộ cài và thiết bị thật.

## 1. Kiểm tra tự động

```sh
gh workflow run ci.yml --ref <nhánh> -f runners=github
gh workflow run release.yml --ref <nhánh> -f mac=github -f windows=github   # build bộ cài, artifact vnvr-windows_amd64
```

Phải truyền các cờ: mặc định khi chạy tay là runner self-hosted riêng của người bảo trì.

Muốn chạy trên máy Windows của mình, cần Git, Visual Studio 2022 **Build Tools** (workload *Desktop development
with C++*), WebView2 Runtime (Windows 11 có sẵn), Go, Node.js với pnpm, Rust:

```powershell
cd core; go vet ./...; go test ./...
cd ../ui; pnpm install --frozen-lockfile; pnpm check; pnpm test; node scripts/i18n-extract.mjs --strict
pnpm sidecars
cd src-tauri; cargo check --locked; cargo test --locked
cd ..; pnpm bundle --bundles nsis
```

## 2. Kiểm tra bằng tay với bộ cài

Cài bộ cài (cùng mạng LAN với đầu ghi nếu muốn thử thiết bị thật), rồi kiểm tra:

- [ ] Bộ cài đăng ký dịch vụ `vnvr-core` (*services.msc*: Running, Automatic), gỡ cài thì dịch vụ biến mất.
- [ ] Mở app: kết nối dịch vụ qua named pipe, không hỏi quyền quản trị.
- [ ] Quét LAN thấy đầu ghi (cả đầu ghi không trả lời multicast, hiện dạng TCP).
- [ ] Thêm đầu ghi: mật khẩu lưu bằng DPAPI, khởi động lại máy vẫn kết nối được.
- [ ] Live: lưới, phóng to, toàn màn hình, HD/SD, không bị bóp hình khi đổi camera.
- [ ] Xem lại: timeline, tốc độ 1–8×, lưu clip MP4 mở được bằng trình phát của Windows.
- [ ] PTZ và preset.
- [ ] AI người/xe dùng GPU (DirectML), xem mức dùng CPU/GPU trong Task Manager.
- [ ] Ghi trên máy: bật công tắc ghi, lịch, ghi theo sự kiện; máy không ngủ khi đang ghi.
- [ ] Hub: bật Hub, ghép một máy khác, xem từ xa.
- [ ] Hub trên mạng Windows đặt là **Public** (cả khi cập nhật từ bản cũ): điện thoại ghép được mà không chỉnh gì trên máy.
- [ ] Dùng bình thường thì Windows Firewall không hỏi mở cổng (core chỉ nghe 127.0.0.1; nhận bàn giao qua mạng mới mở tạm một cổng LAN).
- [ ] Khởi động lại Windows: dịch vụ tự chạy trước khi đăng nhập.

## 3. Đo AI trên GPU (DirectML)

Phần DirectML được viết và build chéo trên Mac, **chưa từng chạy trên Windows**. Làm mục này trên máy có GPU thật trước khi phát hành. Ghi lại CPU, GPU, bản driver và bản Windows.

Mở PowerShell ở thư mục cài VNVR, chuẩn bị một video có người và xe dài khoảng 1 phút (`$v`):

```powershell
$v = "C:\test\clip.mp4"
.\vnvr-ai.exe -file $v > gpu.jsonl                       # GPU, Tiny
.\vnvr-ai.exe -file $v -model nano > gpu-nano.jsonl      # GPU, Nano
.\vnvr-ai.exe -file $v -accel=false > cpu.jsonl          # CPU, Nano (như các bản trước)
.\vnvr-ai.exe -file $v -accel=false -model tiny > cpu-tiny.jsonl
```

Mỗi lần chạy in ra stderr:

- dòng `vnvr-ai ready … provider=directml`. Nếu là `provider=cpu` thì dòng `GPU not used` ngay trước đó nói lý do;
- dòng cuối `per-frame=… ms`, gồm cả giải mã. Chạy mỗi lệnh 3 lần, lấy số giữa.

So **cùng model**: `gpu-nano` với `cpu`, và `gpu` với `cpu-tiny`. Số người và xe tìm được phải gần như nhau.

- [ ] **Kết quả đúng:** trong repo, `go test -run TestOpenRealModel -v ./internal/ai/ort` (từ `core/`, đặt `VNVR_ORT_LIB` và `VNVR_AI_MODELS`) in `provider directml` và độ lệch so với CPU.
- [ ] **Nhiều camera:** bật AI cho 1, 4, 8 rồi 16 camera. Ở trang AI ghi khung/giây và thời gian phát hiện của từng camera; trong Task Manager ghi CPU của `vnvr-ai` và GPU. Số camera tối đa là mức mà mọi camera còn đủ 5 khung/giây. Từ đó sửa `recommendedMax` (đang là 8, chưa kiểm chứng).
- [ ] **Chạy trong dịch vụ:** trang AI phải hiện DirectML khi `vnvr-core` chạy như dịch vụ Windows, kể cả sau khi khởi động lại máy mà chưa đăng nhập.
- [ ] **Mất GPU khi đang chạy:** bấm `Win+Ctrl+Shift+B` (khởi động lại driver màn hình), hoặc `dxcap -forcetdr` (cần tính năng Graphics Tools của Windows). Sự kiện vẫn phải tới liên tục, trang AI có thể chuyển sang CPU.
- [ ] **Không có GPU dùng được:** đổi tên `ai\DirectML.dll` rồi khởi động lại dịch vụ, và thử trên máy ảo. AI phải chạy bằng CPU.
- [ ] **Máy ngủ rồi thức dậy**, và **cập nhật driver** khi AI đang chạy: AI vẫn chạy tiếp.
- [ ] **Chạy 24 giờ** với số camera thường dùng: bộ nhớ của `vnvr-ai` không tăng dần.
- [ ] **Laptop hai GPU:** xem Task Manager để biết GPU nào được dùng (VNVR lấy GPU đầu tiên).

## Bộ cài build trên Mac

Bộ cài từ `scripts/build-windows-on-mac.sh` chưa từng chạy trên Windows. Trước khi công bố phải cài thử,
nâng cấp từ bản cũ và gỡ cài trên máy Windows thật.
