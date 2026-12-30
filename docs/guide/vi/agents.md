# Kết nối AI Agent (MCP) và nhà thông minh

AI Agent hoặc hệ thống nhà thông minh như Home Assistant có thể xem thông tin camera, sự kiện và làm những việc bạn cho phép. Tính năng này tắt cho tới khi bạn bật.

## Bật kết nối

1. Mở **Cài đặt**, tìm mục **AI Agent và nhà thông minh** và bật **Cho phép phần mềm khác dùng VNVR**.
2. Ở **Ai được kết nối**, giữ **Máy này** nếu phần mềm chạy cùng máy. Chọn **Mạng nội bộ** nếu nó chạy trên máy khác.
3. Bấm **Tạo key**, đặt tên phần mềm, chọn camera và quyền.
4. Sao chép key ngay: VNVR chỉ hiện một lần.
5. Làm theo **Cách kết nối** ở cuối trang: có sẵn lệnh cho phần mềm MCP và địa chỉ cho HTTP.

Mỗi phần mềm nên có một key riêng. **Thu hồi key** cắt kết nối của phần mềm đó ngay.

## Các quyền

| Quyền | Phần mềm làm được gì |
|---|---|
| **Xem thông tin** (luôn có) | Tên camera, sự kiện, số lượt người và xe, danh sách kịch bản |
| **Xem ảnh** | Chụp ảnh từ camera bất cứ lúc nào, xem ảnh của sự kiện |
| **Tra cứu biển số** | Xe nào đã đi qua, ở đâu và lúc nào |
| **Điều khiển** | Xoay camera, bật tắt và chạy kịch bản, đọc ra loa, hiện thông báo |

Không key nào đọc được mật khẩu, cài đặt, bản sao lưu hay nhật ký, và cũng không thể thêm hoặc xoá bất cứ thứ gì. Việc xem ảnh và điều khiển được ghi vào nhật ký.

## Dùng cho an toàn

- AI Agent gửi những gì nó đọc được, kể cả ảnh có người, tới nhà cung cấp AI của nó.
- AI Agent có thể hiểu nhầm hoặc bị nội dung nó đọc đánh lừa. Chỉ cấp quyền **Điều khiển** khi làm sai cũng không gây hại.
- Với HTTP, key và ảnh đi trong mạng mà không mã hoá. Hãy dùng HTTPS, hoặc chỉ dùng trong mạng bạn tin cậy. HTTPS dùng certificate self-signed.
- Muốn dùng từ internet, hãy đi qua tunnel hoặc VPN. Không mở port này trên router.
