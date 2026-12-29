# Kịch bản: camera thấy, VNVR tự làm

Kịch bản nối những gì camera thấy với việc cần làm. Ví dụ: thấy người lạ ban đêm, chụp ảnh, hỏi AI xem người đó có trèo cổng không, nếu có thì phát ra loa và gửi Zalo.

Máy chạy VNVR phải đang bật thì kịch bản mới chạy.

## Bắt đầu từ một mẫu

Mở **Kịch bản** ở cột bên trái.

1. Các kịch bản đang có. Công tắc ở góc thẻ bật hoặc tắt cả kịch bản.
2. Các mẫu để dùng ngay: người lạ ban đêm, lớp học, dùng điện thoại trong giờ làm, xe lạ vào cổng, khói hoặc lửa, chó leo lên ghế. **Tự vẽ** chỉ có sẵn khối Bắt đầu.
3. **Kịch bản mới** cũng mở một bản vẽ trống.

Dùng mẫu thì bạn cần làm thêm ba việc:

1. Bấm khối **Bắt đầu** và chọn camera.
2. Bấm từng khối có dấu cảnh báo và điền phần còn thiếu, ví dụ nhà cung cấp AI.
3. Bấm **Chạy thử**, rồi **Lưu** và bật kịch bản.

## Màn hình vẽ

1. **Các khối.** Kéo một khối thả lên dây hoặc nền, hoặc bấm vào khối để thêm vào cuối.
2. **Dấu +** hiện ra khi rê chuột vào một dây. Bấm vào để chèn khối ở giữa.
3. **Cài đặt của khối** đang chọn. **Dùng khối này** tắt riêng một khối mà không phải xoá: luồng bỏ qua khối đó và đi tiếp. Tắt khối sự kiện đứng ngay sau Bắt đầu thì sự kiện đó không làm kịch bản chạy nữa.
4. **Công tắc của cả kịch bản.**

Muốn nối hai khối, kéo từ chấm tròn dưới khối này tới khối kia. Một chấm nối được nhiều dây, và các nhánh đó cùng chạy. **Sắp xếp** xếp lại bản vẽ cho gọn.

### Khối làm kịch bản bắt đầu chạy

Khối đứng ngay sau **Bắt đầu** là sự kiện kích hoạt. Có thể đặt nhiều khối, sự kiện nào xảy ra thì chạy theo khối đó.

| Khối | Chạy khi |
|---|---|
| **Phát hiện** (Người, Xe, Chó...) | Camera thấy thứ đó. Danh sách lấy từ các model trên máy, nên [thêm model](ai-models.md) là có thêm khối. |
| **Hành vi** | Một quy tắc AI của camera xảy ra, ví dụ lảng vảng. |
| **Đọc được biển số** | Camera đọc xong biển số của một xe. |
| **Camera báo** | Mất hình, che camera hoặc chuyển động, do camera hay đầu ghi báo về. |
| **Theo chu kỳ** | Cứ mỗi 1 phút đến 1 giờ. Hợp với câu hỏi cho AI, như "có khói không?". |

### Khối kiểm tra và rẽ nhánh

Mỗi kết quả đi một nhánh riêng.

| Khối | Các nhánh |
|---|---|
| **Nhận diện người** | Người quen, Người lạ, Không rõ mặt. Khuôn mặt chỉ được so trên máy này. |
| **Hỏi AI** | Có, Không, Không chắc. Ảnh được gửi tới nhà cung cấp AI bạn chọn. |
| **Biển số trong danh sách** | Có, Không. Danh sách xe nằm ở **Giám sát › Phương tiện**. |
| **Theo giờ** | Có, Không. |
| **Phát hiện** đặt ở giữa luồng | Có, Không: lúc này camera có thấy thứ đó không. |

### Khối làm việc

- **Chụp ảnh**: toàn khung hình hoặc cận cảnh, từ camera đã thấy hoặc một camera khác.
- **Gửi Zalo**, **Gửi Telegram**: liên kết cuộc trò chuyện trước ở **Cài đặt › Thông báo**.
- **Báo trong app**: hiện thông báo, có thể kèm âm thanh.
- **Phát ra loa**: đọc câu bạn viết qua loa của **Máy này**, hoặc gửi câu đó tới loa ở nơi khác bằng **API hoặc webhook**. Bấm **Nghe thử** để nghe trước.
- **Gọi hệ thống khác**: gửi nội dung và ảnh tới n8n, Home Assistant hoặc phần mềm của bạn.
- **Lưu vào Sự kiện**: hiện ở trang Sự kiện kèm ảnh.

### Điền thông tin vào câu

Dưới ô nhập câu có các nút **Camera**, **Thời gian**, **Tên người**, **Biển số**, **AI trả lời**. Bấm để chèn, VNVR thay bằng thông tin thật khi chạy. Ví dụ: "Xe lạ {Biển số} ở {Camera}, {Thời gian}".

Camera cần một chút thời gian để đọc biển số. Câu có `{Biển số}` sẽ chờ tối đa 15 giây khi có xe vào hình, hoặc 5 giây với sự kiện khác. Không đọc được thì câu ghi "chưa đọc được biển số". Camera phải bật đọc biển số.

## Giờ chạy và khoảng nghỉ

Bấm khối **Bắt đầu** để đặt:

- **Khi nào**: cả ngày, hoặc theo giờ. Khung giờ qua nửa đêm cũng được, như 22:00 đến 06:00.
- **Nghỉ giữa hai lần chạy**: tính riêng từng camera, để một người đứng lâu không tạo ra hàng loạt tin nhắn.
- **Khi có sự kiện mới lúc đang chạy**: bỏ qua, chờ rồi chạy, hoặc chạy song song.

## Chạy thử

1. **Chạy thật** làm mọi việc một lần: phát loa, gửi tin. Kịch bản đang tắt vẫn chạy thử được. Nếu có gì gửi ra khỏi máy, VNVR hỏi trước. **Mô phỏng** chỉ cho xem đường đi, không gửi và không phát gì.
2. Khi mô phỏng, bạn chọn kết quả của từng khối kiểm tra.
3. Đường đã đi có màu xanh. Khối xong có dấu tích, khối lỗi có dấu đỏ.
4. Kết quả. Lúc đang chạy, ở đây có nút **Dừng**.

Nút **Chạy thử** trên thanh đầu trang chạy theo cách đang chọn ở đây. Mặc định là **Chạy thật**.

Thẻ **Đã chạy** giữ những lần chạy gần đây. Bấm một lần để xem luồng đã đi nhánh nào và lỗi ở khối nào.

## Bật kịch bản

1. Những việc VNVR sẽ tự làm mà không hỏi lại.
2. Những thứ gửi ra khỏi máy, và gửi tới đâu.
3. Những mục AI của camera được bật thêm vì kịch bản cần. Tắt kịch bản thì các mục này vẫn bật.

Phần **Bạn còn phải tự làm** hiện khi còn thiếu gì đó, ví dụ chưa liên kết Zalo. Khi chưa làm, khối đó không có tác dụng.

## Kịch bản và giám sát khác nhau thế nào

[AI của camera](events-and-ai.md) quyết định camera **nhìn thấy gì**. Kịch bản quyết định **làm gì tiếp theo**.

- Tắt AI của camera, hoặc tạm ngừng giám sát, thì các khối phát hiện không chạy nữa. Khi tạm ngừng giám sát, không kịch bản nào tự chạy.
- Cảnh báo bạn đặt ở camera vẫn gửi riêng. Nếu cảnh báo và kịch bản cùng gửi vào một cuộc trò chuyện, bạn nhận hai tin.

## Dùng cho đúng

- AI có thể nhầm. Đừng để kịch bản tự kết luận về một người: hãy gửi ảnh cho người phụ trách xem. Câu phát ra loa nên nhắc chung, không chỉ đích danh ai.
- Báo cho những người có thể bị ghi hình, nhất là ở lớp học và nơi làm việc, và làm đúng quy định nơi bạn ở.
- Kịch bản khói hoặc lửa không thay được thiết bị báo cháy.
- Kịch bản và cài đặt AI được mã hoá trên máy này. Bản [sao lưu VNVR](backup.md) có kèm theo.

Mỗi máy có tối đa 50 kịch bản, mỗi kịch bản tối đa 60 khối. VNVR chưa phát được qua loa của camera và chưa phát được file âm thanh.

## Khi gặp lỗi

| Thấy | Làm gì |
|---|---|
| Kịch bản đang bật nhưng không chạy | Xem khối Bắt đầu có báo AI đang tắt không, giám sát có đang tạm ngừng không, và khung giờ có đúng không. |
| **Có camera chưa sẵn sàng** | Bấm vào dòng đó để bật những mục camera còn thiếu. |
| Biển số luôn trống | Bật đọc biển số cho camera. Camera phải nhìn rõ biển và đặt gần đường xe đi. |
| Loa không phát | Bấm **Nghe thử** trong khối. Kiểm tra âm lượng của máy chạy VNVR, không phải máy bạn đang xem từ xa. |
| Không nhận được tin Zalo hoặc Telegram | Gửi thử ở **Cài đặt › Thông báo**, rồi xem lỗi trong **Đã chạy**. |
| Nhận quá nhiều tin | Tăng **Nghỉ giữa hai lần chạy** hoặc **Thấy trong bao lâu**. |
