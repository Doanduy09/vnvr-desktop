# Sự kiện và AI

## Sự kiện đến từ đâu

- **Từ đầu ghi và camera:** VNVR nhận sự kiện thiết bị báo về: chuyển động, vượt hàng rào ảo, xâm nhập vùng, mất video, che/xoay camera, và người/xe nếu thiết bị có tính năng thông minh đó. Sự kiện chỉ đến khi tính năng tương ứng đã bật trên thiết bị.
- **Từ AI của VNVR trên máy này:** nhận diện **người** và **xe** ngay trên máy tính này, kể cả với camera không có tính năng thông minh.

Sự kiện được giữ 30 ngày.

## Trang Sự kiện

- Lọc theo **Thiết bị**, **Kênh**, **Loại sự kiện** và **Ngày** (mũi tên ngày trước / ngày sau, hoặc chọn trong lịch).
- Mỗi dòng có ảnh (nếu có), giờ, camera, loại và thời lượng. Sự kiện chưa kết thúc hiện **Đang diễn ra**.
- Sự kiện mới hiện ngay khi xảy ra. Mỗi ngày hiện tối đa 500 sự kiện mới nhất.
- Bấm ảnh hoặc **Phát** để mở camera ở trang **Xem lại**, đúng thời điểm sự kiện.

Các loại sự kiện: Chuyển động, Vượt hàng rào ảo, Xâm nhập, Người, Xe, Mất video, Che/xoay camera, Khác.

## Nhận diện người và xe trên máy này

1. Ở trang **Trực tiếp**, chọn camera.
2. Trong **Bảng chi tiết**, bật **Nhận diện người và xe**.
3. Lần đầu, VNVR tải khoảng 75 MB tệp AI (cần internet một lần); thanh tiến độ hiện số MB đã tải. Không tải được thì bấm **Thử lại** sau khi kiểm tra kết nối.

Từ đó mỗi lần thấy người hoặc xe, VNVR tạo một sự kiện kèm **ảnh chụp lúc đó**. Việc nhận diện chạy hoàn toàn trên máy tính này: video không được gửi đi đâu. (Chỉ khi bạn tự thêm [câu hỏi cho nhà cung cấp AI](ai-models.md) thì ảnh của camera đó mới được gửi.) Ảnh sự kiện được lưu nguyên, không làm mờ.

Bật cho từng camera, vì mỗi camera tốn thêm sức xử lý. Nếu máy không chạy được AI, Bảng chi tiết hiện "Máy tính này chưa hỗ trợ nhận diện AI."

### AI chạy bằng card đồ họa hay CPU

Mở **Giám sát › Tổng quan** và xem mục **Chạy trên**.

Nhãn này cho biết AI đang chạy bằng gì:

- **DirectML**: card đồ họa, trên Windows.
- **CoreML**: chip của máy Mac.
- **CPU**: bộ xử lý của máy. AI vẫn nhận diện, nhưng dùng model nhẹ hơn và máy phải làm nhiều hơn.

VNVR tự chọn, bạn không phải cài đặt gì. Máy Windows không có card đồ họa phù hợp thì chạy bằng CPU.

Nếu card đồ họa gặp lỗi khi đang chạy, VNVR tự chuyển sang CPU để nhận diện tiếp. Muốn dùng lại card đồ họa, hãy cập nhật driver rồi khởi động lại máy.

Thẻ **Camera** ghi số **fps** (khung mỗi giây) và thời gian xử lý mỗi khung của từng camera. Nếu số fps giảm nhiều khi bật thêm camera, hãy tắt AI ở camera ít cần.

Muốn nhận diện thứ khác, hoặc dùng model khác cho từng camera và từng vùng: xem [Chọn AI cho từng camera](ai-models.md).

Sự kiện AI dùng được ở mọi nơi khác: trang Sự kiện, [ghi theo sự kiện](recording.md) và [cảnh báo Telegram](telegram.md).
