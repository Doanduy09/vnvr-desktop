# Chọn AI cho từng camera

Bật AI cho một camera là dùng được ngay: VNVR nhận diện **người và xe** bằng model có sẵn **YOLOX-s 416**, bạn không phải cài đặt gì. Trang này dành cho lúc bạn muốn phát hiện thêm thứ khác, hoặc muốn mỗi camera dùng một model riêng.

## Camera này cần phát hiện gì?

Mở **Giám sát › Camera**, bấm nút cài đặt AI của camera.

Công tắc trên cùng bật AI cho camera này. Khi tắt, phần cài đặt bên dưới được ẩn nhưng vẫn giữ nguyên.

1. Ba thẻ: cần phát hiện gì, vùng và đường đếm, quy tắc.
2. Những gì camera báo. Bấm vào một mục để tắt hoặc bật lại.
3. Model đang dùng. Muốn đổi thì chọn model khác ở đây.
4. **Phát hiện thêm thứ khác** mở danh sách bên dưới.

1. Gõ thứ bạn cần tìm, ví dụ "điện thoại" hoặc "chó".
2. **Người và vật**: model trên máy theo dõi liên tục. Thứ nào chưa có model thì ghi **Từ thư viện** kèm dung lượng. Bấm vào để xem và cài, VNVR tự gắn model vào camera.
3. **Tình huống**: model của nhà cung cấp AI xem một ảnh theo chu kỳ và trả lời câu hỏi, ví dụ có ai đang ngủ không. Cần khoá API của nhà cung cấp đó.

Xong thì bấm **Lưu**. Nhiều model chạy cùng lúc được trên một camera, tối đa 4 model và 4 câu hỏi.

## Giao mỗi vùng cho một model

1. Trong thẻ **Vùng và đường đếm**, bấm **Thêm vùng** rồi vẽ và đặt tên.
2. Quay lại thẻ **Cần phát hiện gì**. Ở từng model, chọn **Toàn khung hình** hoặc các vùng model đó phụ trách.

Ví dụ: YOLOX-s xem toàn khung hình để thấy người và xe, còn model tìm điện thoại chỉ xem vùng "Bàn làm việc". Model được giao vùng nhận ảnh phóng to của vùng đó, nên thấy vật nhỏ rõ hơn.

Vật quá nhỏ, như điện thoại trên tay, cần bật thêm **Nhìn vật nhỏ**: VNVR phân tích luồng chính nét hơn của camera, tốn thêm CPU và mạng.

Nếu bạn xoá vùng duy nhất của một model, model đó bị bỏ khỏi camera. Nó không tự chuyển sang xem toàn khung hình.

Muốn VNVR tự làm gì đó khi phát hiện, như phát ra loa hoặc gửi Zalo: xem [Kịch bản](scenarios.md).

## Các model trên máy này

**AI › Model trên máy** liệt kê mọi model và số camera đang dùng.

1. **Thêm model** từ thư viện, từ máy hoặc từ đường dẫn.
2. **Cập nhật** khi thư viện có bản mới. VNVR không tự cập nhật.
3. Nhà cung cấp AI nằm ở **AI › Nhà cung cấp AI**.

Hai model có sẵn:

| Model | Khi nào dùng |
|---|---|
| **YOLOX-s 416** | Mặc định. Nhìn rõ hơn, nhất là ban đêm và vật ở xa. |
| **YOLOX-Nano 416** | Nhẹ hơn nhiều khi chạy bằng CPU, nhưng dễ bỏ sót hơn. Máy chỉ có CPU thì mặc định tự chuyển sang model này. |

**Dùng làm mặc định** đổi model cho mọi camera chưa chọn riêng.

## Thêm model từ thư viện

[Thư viện model](https://github.com/vnvr-app/vnvr-market) là nơi mọi người chia sẻ model. Model ở đây đã được chạy thử, có người duyệt, và giấy phép cho dùng trong công việc.

1. Bốn cách thêm model.
2. Tìm theo tên hoặc theo thứ model phát hiện.
3. Bấm vào một model để đọc trước khi cài.

1. Phiên bản, dung lượng, giấy phép và tác giả. Phần dữ liệu train và điểm yếu cũng nằm ở trang này.
2. Đọc và đánh dấu ô chịu trách nhiệm.
3. **Cài model này**. VNVR tải về, so mã kiểm tra, chạy thử rồi mới lưu.

Thư viện chỉ xác nhận model chạy được, không đo model nhận diện đúng đến đâu. Hãy thử trên một camera trước.

## Thêm model của bạn

Bạn chỉ cần file model dạng `.onnx`. VNVR chạy model **phát hiện vật thể** loại YOLOX, YOLOv5, YOLOv8 và YOLO11.

1. Thả file `.onnx` vào, hoặc bấm **Chọn file**. File nằm trên mạng thì mở thẻ **Từ đường dẫn** và dán địa chỉ `https://` tải thẳng file, tối đa 500 MB.
2. Đã có sẵn gói model thì chọn file `.zip` hoặc thư mục của gói.

VNVR đọc tên lớp, loại model và cỡ ảnh ghi trong file, rồi hỏi phần còn thiếu.

1. Đặt tên và kiểm tra loại model. Nếu file không ghi tên các lớp, hãy nhập mỗi dòng một tên **đúng thứ tự khi train**, hoặc đọc từ file `.txt`, `data.yaml`.
2. Chọn những thứ cần phát hiện.
3. Thử trên ảnh của một camera hoặc ảnh của bạn. Khung phải nằm đúng trên vật thể.
4. Kéo **Độ tin cậy tối thiểu** lên nếu có nhiều khung nhầm, xuống nếu bỏ sót.

Đánh dấu ô chịu trách nhiệm rồi bấm **Thêm model này**.

Nếu không thấy khung nào hoặc khung lệch hẳn, thường là sai loại model: chọn loại khác rồi bấm **Thử lại trên ảnh này**. Mục **Nâng cao** chỉ cần khi model được xuất theo cách khác thường.

### Xuất model sang ONNX

File `.pt` phải xuất sang ONNX trước, trên máy bạn dùng để train:

| Model | Lệnh |
|---|---|
| YOLOv8, YOLO11 (Ultralytics) | `yolo export model=best.pt format=onnx` |
| YOLOv5 | `python export.py --weights best.pt --include onnx` |
| YOLOX | `python tools/export_onnx.py -f exp.py -c best.pth --output-name model.onnx` |

Đừng bật `nms`, `half` hay `int8`: VNVR không đọc được các bản đó. Model phân đoạn, phân loại và tư thế cũng chưa dùng được.

### Lưu thành gói

Ở **AI › Model trên máy**, bấm **Lưu thành gói** để có một file `.zip` gồm model và mọi thông tin bạn đã điền. Thêm file này vào VNVR trên máy khác là dùng được, không phải điền lại. Muốn tự viết file mô tả thì xem [tài liệu kỹ thuật](../../reference/ai-detectors.vi.md).

### Bạn chịu trách nhiệm về model mình thêm

Gồm giấy phép, nguồn gốc, những gì model phát hiện và cách dùng kết quả. Nhiều model YOLO dùng giấy phép AGPL-3.0, có điều kiện riêng khi dùng trong kinh doanh. Chỉ thêm model từ nơi bạn tin tưởng. Nếu theo dõi nhân viên, hãy báo cho họ và làm đúng quy định nơi bạn ở.

## Đóng góp model vào thư viện

1. Bấm **Lưu thành gói** để có sẵn file mô tả, điền thêm giấy phép và nguồn, rồi đặt file `.onnx` ở một địa chỉ `https://` lâu dài, ví dụ GitHub Release hoặc Hugging Face.
2. Fork [vnvr-market](https://github.com/vnvr-app/vnvr-market), thêm thư mục `models/<id>/` với `vnvr-model.json`, `market.json` và `README.md`. Chép một model có sẵn ra làm mẫu.
3. Mở pull request. Hệ thống tự tải model, so mã kiểm tra và chạy thử, sai chỗ nào ghi rõ chỗ đó.
4. Người duyệt đọc rồi merge. Vài phút sau model có trong app của mọi người.

Thư viện chỉ nhận giấy phép cho dùng trong kinh doanh như Apache-2.0 hoặc MIT, không nhận AGPL, GPL hay phi thương mại. Yêu cầu đầy đủ nằm trong [hướng dẫn của thư viện](https://github.com/vnvr-app/vnvr-market/blob/main/README.vi.md).

## Hỏi nhà cung cấp AI

Một số tình huống khó train thành model: ngủ trong giờ làm, cửa để mở, người nằm dưới đất. Model của nhà cung cấp AI như Claude hoặc Gemini trả lời được bằng một câu hỏi. Model này **xem từng ảnh theo chu kỳ, không theo dõi video**, nên chuyện xảy ra giữa hai lần hỏi sẽ bị bỏ lỡ.

### Thêm nhà cung cấp AI

1. Chọn nhà cung cấp: **Claude**, **Google Gemini**, **Gemini Decisions**, **OpenAI**, **OpenRouter**, **Google Cloud Vision**, hoặc máy chủ riêng tương thích OpenAI như Ollama và LM Studio.
2. Dán khoá API. **Lấy khoá** mở đúng trang của nhà cung cấp. Khoá được khoá trên máy này.
3. Số ảnh tối đa mỗi ngày, tính chung mọi camera. Hết số này thì VNVR dừng hỏi tới ngày hôm sau, để chi phí không vượt dự tính.

Ở ô **Model**, bấm một gợi ý hoặc nhập mã của bất kỳ model nào đọc được ảnh, kể cả model mới ra sau này. Với Claude, Haiku rẻ nhất, Opus nhìn kỹ nhất và đắt nhất, Sonnet ở giữa.

**Gemini Decisions** của Google chỉ trả lời có hoặc không, kèm độ tin cậy, nên rẻ và hợp với việc hỏi thường xuyên. Dưới 70% thì VNVR ghi là "không chắc" và không tạo sự kiện. Dùng khoá API lấy ở Google AI Studio. Google có gói miễn phí giới hạn theo ngày; ở gói này, Google dùng dữ liệu bạn gửi để cải thiện sản phẩm của họ, nên với hình ảnh có người, hãy cân nhắc gói trả phí.

Google Cloud Vision chỉ tìm vật theo tên tiếng Anh, không trả lời câu hỏi.

### Đặt câu hỏi cho camera

Trong cài đặt AI của camera, bấm **Phát hiện thêm thứ khác** rồi chọn một mục ở **Tình huống**, hoặc **Câu hỏi của bạn**.

1. Câu hỏi mẫu. Bạn sửa lại được, miễn "có" là điều bạn muốn được báo.
2. Tên sự kiện, tần suất, giờ hỏi và phần ảnh được gửi.
3. **Gửi một ảnh để thử** cho xem câu trả lời trước khi lưu.

Bấm **Tiếp tục**, đọc phần ảnh nào được gửi đi đâu, bấm **Đồng ý**, rồi **Lưu** cài đặt của camera.

Câu trả lời "có" tạo một sự kiện kèm ảnh. Trong lúc câu trả lời vẫn là "có", VNVR không tạo thêm sự kiện mới. AI có thể trả lời sai, nên hãy xem ảnh trước khi kết luận.

### Ảnh đi đâu

Ảnh chỉ rời máy ở những camera và khung giờ bạn đặt câu hỏi. Tắt AI của camera thì câu hỏi của camera đó cũng dừng. Nhà cung cấp giữ ảnh bao lâu và tính tiền thế nào là theo điều khoản của họ. Chọn chỉ một vùng thì chỉ phần đó được gửi. Các model chạy trên máy không gửi gì ra ngoài.

## Máy chạy được bao nhiêu

Mỗi model trên mỗi camera tính là một phần tải: camera có 2 model được tính như 2 camera. Trang **Giám sát** cảnh báo khi vượt mức máy nên chạy. Model chỉ tìm thứ khác người và xe được chạy khoảng 2 đến 3 lần mỗi giây để giảm tải. Câu hỏi gửi nhà cung cấp AI gần như không tốn sức máy.

Nếu một model hỏng hoặc trả lời chậm, các model khác vẫn chạy. Lỗi hiện dưới tên camera, và VNVR tự thử lại.

## Xoá model

Bấm thùng rác ở **AI › Model trên máy**. Model đang là mặc định hoặc đang được camera dùng thì phải chọn model khác ở đó trước. Sự kiện và ảnh cũ được giữ lại.

## Khi gặp lỗi

| Thấy | Làm gì |
|---|---|
| Không mở được thư viện model | Kiểm tra internet. VNVR vẫn hiện danh sách lần trước. |
| Model không nạp được | Đọc lý do trong thông báo. Thường là file không phải model phát hiện vật thể, hoặc được xuất kèm `nms`, `half` hay `int8`. |
| Model chạy nhưng không thấy gì | Chọn loại model khác rồi thử lại trên cùng ảnh, và kiểm tra thứ tự tên lớp. |
| Nhà cung cấp AI từ chối, mã 401 hoặc 403 | Khoá sai hoặc hết hạn. Bấm **Thay đổi** ở nhà cung cấp và dán khoá mới. |
| Hết số ảnh trong ngày | Hỏi thưa hơn, thu hẹp giờ, hoặc tăng số ảnh tối đa. |
| Báo nhầm nhiều | Hạ **Độ nhạy**, giới hạn vào một vùng, hoặc viết câu hỏi cụ thể hơn. |
