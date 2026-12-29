[English](scenarios.md) · **Tiếng Việt**

# Kịch bản

Kịch bản là một bản vẽ: Bắt đầu, một sự kiện, rồi các khối kiểm tra rẽ nhánh và các hành động. Mã nguồn: `core/internal/flows` (bộ chạy), `core/internal/app/flows.go` (camera, lưu trữ, RPC), `ui/src/lib/flows` và `ui/src/components/flows` (màn hình vẽ).

## Định dạng

`Flow {id, name (≤ 60), icon?, on, nodes: [{id, type, x, y, cfg}], edges: [{id, from, port, to}], updated}`. Tối đa 50 kịch bản, mỗi kịch bản 60 khối và 120 dây, câu chữ ≤ 1000 ký tự. Đúng một `start`, không có vòng lặp. Một đầu ra có thể nối nhiều dây: tất cả đều chạy.

| `type` | `cfg` | Đầu ra | Tác dụng |
|---|---|---|---|
| `start` | `cams` (≤ 64), `rest` s, `busy: skip\|queue\|both`, `from`, `to` | out | Điểm bắt đầu duy nhất. `rest` tính riêng từng camera; không có giờ là cả ngày |
| `see` | `class`, `zone?`, `hold` s | yes, no | Ngay sau Bắt đầu: là sự kiện (chỉ `yes`). Ở phía sau: lúc này có thấy không? |
| `behave` | `rule`, `zone?` | yes | Sự kiện: một quy tắc AI của camera |
| `plate` |  | yes | Sự kiện: đọc được biển số |
| `device` | `kind: loss\|tamper\|motion` | yes | Sự kiện do camera hoặc đầu ghi báo |
| `clock` | `every` s (60–86400) | yes | Sự kiện: theo chu kỳ |
| `face` | `people?`, `wait` s (≤ 120) | known, stranger, unsure | So sánh trên máy này; `unsure` khi hết giờ mà chưa thấy rõ mặt |
| `ask` | `service`, `question`, `fail` | yes, no, unsure | Gửi ảnh tới dịch vụ online; `fail` là nhánh đi khi lỗi hoặc hết lượt trong ngày |
| `list` | `group?` | yes, no | Biển số có trong danh sách xe không? |
| `hours` | `from`, `to` | yes, no | Giờ địa phương, có thể qua nửa đêm |
| `snap` | `cam?`, `object` | out | Chụp ảnh cho các khối sau dùng |
| `zalo`, `tele` | `chats?` (none: every linked chat), `text`, `picture` | out | Gửi tin nhắn |
| `notice` | `text`, `loud` | out | Báo trong app |
| `hook` | `url`, `text?`, `picture` | out | Webhook `vnvr.scenario` |
| `mark` | `label` | out | Lưu sự kiện `other` kèm ảnh; sự kiện này không làm kịch bản nào chạy |
| `speak` | `where: computer\|remote`, `url`, `text`, `volume` % | out | Loa của máy này (macOS `say`, giọng đọc của Windows, `spd-say` trên Linux), hoặc webhook `vnvr.scenario` có `speak: true` |
| `end` |  |  | Kết thúc nhánh; không bắt buộc |

Câu chữ dùng được `{camera}`, `{time}`, `{person}`, `{plate}`, `{answer}`.

Kịch bản chưa xong vẫn lưu được nhưng không bật được. `problems` có `{node?, code, field?, port?, warning?}`: `no_camera`, `no_event`, `not_an_event`, `event_inside`, `unreachable`, `empty`, `zone_many_cameras` (chọn vùng thì chỉ được một camera), `no_action`, `open_branch` (chỉ cảnh báo).

## Khi chạy

- Cùng lúc 16 lượt chạy và 64 lượt chờ; sự kiện đến thêm bị bỏ. Mỗi lượt tối đa 5 phút.
- `busy` quyết định sự kiện mới trên cùng camera lúc đang chạy: bỏ qua, chờ, hoặc chạy song song.
- AI đang tạm dừng thì không kịch bản nào bắt đầu.
- Hành động lỗi được ghi vào lịch sử; các khối sau vẫn chạy.
- `needs` cho biết camera còn thiếu gì: `ai`, `model`, `kind`, `rule`, `plates`, `people`, `camera`, hoặc `module` (đang tắt cho cả máy, không có `cam`).

## RPC (chỉ trong máy này)

| Phương thức | Tham số → kết quả |
|---|---|
| `flows.list` | → `{flows: FlowState[], paused, sealed}`; `FlowState` là kịch bản kèm `problems`, `needs`, `sends`, `lastRun?` |
| `flows.save` | `{flow, accept?}` → `FlowState`; không có `id` là tạo mới |
| `flows.turn` | `{id, on, accept?}` |
| `flows.remove` / `flows.runs` | `{id}` / `{id}` → `{runs}`, mới nhất trước |
| `flows.try` | `{flow, event?, answers?}` → `{steps}`: đi thử theo bản vẽ, không làm gì thật |
| `flows.speak` | `{text, volume}`: đọc ngay trên máy này |

Kịch bản đang bật mà gửi gì ra ngoài (`sends`: `ask`, `zalo`, `tele`, `hook`, `speak`) thì phải có `accept: true`, nếu không trả `1200`. Dịch vụ đang được kịch bản dùng thì không xoá được. Thông báo `flows.changed {id}`.

## Mã hoá

Các cài đặt có khoá bắt đầu bằng `ai.` hoặc `flows.` được lưu bằng AES-GCM; khoá `settings/key` nằm trong kho khoá của hệ điều hành và đi kèm bản sao lưu VNVR. Phiên bản cũ hơn không đọc được. File model không được mã hoá.
