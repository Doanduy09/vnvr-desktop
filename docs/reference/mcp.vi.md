[English](mcp.md) · **Tiếng Việt**

# Agent (MCP) và nhà thông minh (HTTP)

Cài đặt > MCP cho phép phần mềm khác dùng camera của máy này. Mã nguồn: `core/internal/mcp` (giao thức), `core/internal/app/mcp.go` (port, key, RPC), `core/internal/app/mcp_tools.go` (những việc làm được), `ui/src/components/McpSettings.svelte`.

Một port, mặc định 8486, nhận cả HTTP và HTTPS (chứng chỉ tự ký), đóng cho đến khi người dùng bật:

- `POST /mcp`: MCP qua Streamable HTTP, chỉ trả JSON, không có session. Giao thức 2026-07-28, và 2025-11-25, 2025-06-18, 2025-03-26 với `initialize`.
- `/api/v1/<công cụ>`: cùng các công cụ đó cho phần mềm không có MCP. `GET` với tham số trên URL cho công cụ chỉ xem; `POST` với JSON object cho mọi công cụ. Ảnh được trả về nguyên dạng. Lỗi: `{"error": "…"}` với 401 (key), 404 (key này không có công cụ đó), 422 (tham số sai hoặc VNVR từ chối), 429 (quá nhiều).

Key đặt trong `Authorization: Bearer <key>`, hoặc làm mật khẩu của Basic. Không bao giờ đặt trên URL.

## Công cụ

| Công cụ | Tham số | Quyền | Trả về hoặc làm gì |
|---|---|---|---|
| `list_cameras` |  | read | Camera: id, tên, đầu ghi, online, ptz, ai |
| `list_events` | camera, kind, minutes or from/to, limit | read | Sự kiện, mới nhất trước |
| `count_objects` | camera, minutes or from/to | read | Số lượt vào, ra, đi qua theo loại |
| `list_scenarios` |  | read | Kịch bản và lần chạy gần nhất |
| `get_picture` | camera | pictures | Ảnh JPEG hiện tại |
| `get_event_picture` | event | pictures | Ảnh của sự kiện |
| `search_plates` | plate, camera, minutes or from/to, limit | plates | Tra xe theo biển số |
| `move_camera` | camera, direction, seconds (≤ 5) | control | Xoay rồi tự dừng |
| `goto_preset` | camera, preset | control | Đến vị trí đã lưu |
| `turn_scenario` | scenario, on | control | Bật hoặc tắt |
| `run_scenario` | scenario, camera | control | Chạy thật một lần |
| `speak` | text, volume | control | Đọc ra loa máy này |
| `notify` | text | control | Thông báo ở biểu tượng chuông |

Id camera là `<id thiết bị>:<kênh>`. Không ghi thời gian là 60 phút gần nhất; tối đa 31 ngày.

## Bảo mật

- Mặc định đóng; khi bật chỉ nghe ở `127.0.0.1`, muốn mở cho mạng nội bộ phải bật riêng. Địa chỉ không thuộc mạng riêng bị từ chối.
- Key là 256 bit ngẫu nhiên, chỉ hiện một lần; máy chỉ lưu SHA-256 trong phần cài đặt được mã hoá trên ổ đĩa (`mcp.config`). `settings.get` và `settings.set` từ chối `mcp.*`. Bản sao lưu khôi phục không mang theo key và để port đóng.
- Mọi key đều xem được thông tin; ảnh, biển số và điều khiển cấp riêng từng quyền, và có thể giới hạn camera. Thứ key không được dùng thì không xuất hiện. Kịch bản chỉ hiện khi key xem được mọi camera của nó. Sự kiện của cả thiết bị cần key dùng được tất cả camera. Camera của Hub khác không bao giờ xuất hiện.
- Không công cụ nào đọc hay sửa mật khẩu, cài đặt, key, địa chỉ thiết bị, bản sao lưu, nhật ký, hay thêm, gỡ, xoá bất cứ thứ gì. Công cụ mới phải được thêm có chủ đích vào `mcpTools`; không tự lấy từ các phương thức RPC.
- Điều khiển và xem ảnh được ghi vào nhật ký kèm tên key (ảnh: mỗi giờ một lần cho từng camera).
- Request có `Origin` (từ trang web) bị từ chối, và `GET` không thay đổi gì. Mỗi key mỗi phút: 120 lần gọi, 30 ảnh, 30 thao tác; mỗi địa chỉ 20 lần sai key; 16 lần gọi cùng lúc; 64 KB mỗi request.
- Agent được nhắc rằng tên, nhãn và biển số chỉ là dữ liệu. Điều đó không bảo đảm Agent không bị nội dung nó đọc đánh lừa: chỉ cấp quyền Điều khiển ở nơi làm sai cũng không gây hại.

## RPC

| Phương thức | |
|---|---|
| `mcp.get` | → `{on, port, lan, open, error?: "busy", addresses, keys}` |
| `mcp.set` | `{on, port, lan, accept?}`; cần `accept` khi bật hoặc mở cho mạng nội bộ |
| `mcp.key.add` | `{name, cams?, pictures?, plates?, control?, accept}` → `{key, state}`; tối đa 20 |
| `mcp.key.remove` | `{id}`; có hiệu lực ngay |

Trên giao diện web, `mcp.set` và `mcp.key.add` hỏi lại mật khẩu quản trị.
