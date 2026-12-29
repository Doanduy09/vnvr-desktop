[English](scenarios.md) · **Tiếng Việt**

# Kịch bản

Kịch bản là một bản vẽ: Bắt đầu, một sự kiện, rồi các khối kiểm tra rẽ nhánh và các hành động. Mã nguồn: `core/internal/flows` (bộ chạy), `core/internal/app/flows.go` (camera, lưu trữ, RPC), `ui/src/lib/flows` và `ui/src/components/flows` (màn hình vẽ).

## Cách hoạt động

```
camera ── vnvr-ai ── ai.Manager ──┬─ FlowAppear   có vật vào hình, có ảnh rõ hơn, đã rời đi
                                  ├─ FlowTracks   biển số đọc được khi xe còn trong hình
                                  ├─ flowPlate    biển số cuối cùng
                                  └─ flowFace     người quen, người lạ
sự kiện từ camera / đầu ghi ──────── flowEvent
Engine.Tick ──────────────────────── thời gian giữ, chu kỳ
                                         │
                                    flows.Engine: khớp khối sự kiện, giãn cách, khung giờ, đang bận
                                         │
                                    một lượt chạy: từng khối một, các nhánh chạy song song
                                         │
                                    flows.Deps (core/internal/app/flows.go): ảnh, nhà cung cấp AI, chat, loa, webhook, sự kiện
```

- **Bộ chạy không biết camera, mạng hay cơ sở dữ liệu.** Mọi thứ bên ngoài đi qua `flows.Deps`, nên test chạy được với bản giả và đồng hồ giả.
- **Core và trình vẽ đều biết các khối.** `blocks` trong `flow.go` và `SHAPES` trong `graph.ts` liệt kê đầu ra của từng khối và phải khớp nhau. Core quyết định cuối cùng: kịch bản được kiểm tra lại khi lưu và khi bật.
- **Hai công tắc.** Công tắc AI của camera quyết định có nhìn hay không: khi tắt, camera không được phân tích và các câu hỏi riêng của camera gửi nhà cung cấp AI cũng dừng. Công tắc của kịch bản quyết định làm gì với kết quả. Khi bật kịch bản, app đề nghị bật những gì camera còn thiếu (`needs`); khi tắt thì các mục đó vẫn bật.
- **Chạy thử là chạy thật.** `flows.run` dùng đúng đoạn mã của sự kiện thật, với ảnh chụp ngay lúc đó. Chỉ `flows.try` là không làm gì.

| Ở đâu | Nội dung |
|---|---|
| `core/internal/flows/flow.go` | Định dạng, giới hạn, `Normalize`, `Problems` |
| `core/internal/flows/engine.go` | Sự kiện, lượt chạy, chờ khuôn mặt và biển số, tiến độ |
| `core/internal/speech` | Đọc thành tiếng trên từng hệ điều hành |
| `core/internal/app/flows.go` | Lưu trữ, RPC, `Deps`, `needs` và `sends`, lịch sử |
| `ui/src/lib/flows/graph.ts` | Bản vẽ: nối, chèn, sắp xếp, các bước kiểm tra cho trình vẽ |
| `ui/src/lib/flows/blocks.ts` | Tên, biểu tượng và dòng mô tả của khối |
| `ui/src/lib/flows/flows.svelte.ts` | Trạng thái trình vẽ, hoàn tác, lưu, theo dõi lượt chạy |
| `ui/src/lib/flows/templates.ts` | Kịch bản mẫu |
| `ui/src/lib/flows/share.ts` | Kịch bản dưới dạng tệp để chia sẻ |
| `ui/src/components/flows/` | Trang, bản vẽ, danh sách khối, cài đặt của khối |
| `ui/src/core/mock/flows.ts` | Core giả lập (`pnpm dev:mock`) |

## Thêm một khối

1. `flow.go`: loại khối, mục trong `blocks`, các trường trong `Cfg`, giới hạn của chúng trong `Normalize` và `Problems`.
2. `engine.go`: việc khối làm, trong runner. Thứ gì nằm ngoài bộ chạy thì thêm một hàm vào `Deps` và viết ở `app/flows.go`.
3. Nếu khối gửi gì ra khỏi máy, thêm vào `flowSends` để app hỏi trước khi bật. Nếu camera phải bật sẵn thứ gì, thêm vào `flowNeeds`.
4. `types.ts`, rồi `SHAPES`, `blocks.ts`, biểu mẫu trong `FlowBlockForm.svelte`, `FIELDS` trong `share.ts` và core giả lập.
5. Test trong `flows_test.go` và `flows.spec.ts`, bảng bên dưới, và `ui/locales/vi.json`.

## Định dạng

`Flow {id, name (≤ 60), icon?, on, nodes: [{id, type, x, y, cfg}], edges: [{id, from, port, to}], updated}`. Tối đa 50 kịch bản, mỗi kịch bản 60 khối và 120 dây, câu chữ ≤ 1000 ký tự. Đúng một `start`, không có vòng lặp. Một đầu ra có thể nối nhiều dây: tất cả đều chạy.

| `type` | `cfg` | Đầu ra | Tác dụng |
|---|---|---|---|
| `start` | `cams` (≤ 64), `rest` s, `busy: skip\|queue\|both`, `from`, `to` | out | Điểm bắt đầu duy nhất. `rest` tính riêng từng camera; không có giờ là cả ngày |
| `see` | `class`, `zone?`, `hold` s | yes, no | Ngay sau Bắt đầu: là sự kiện (chỉ `yes`). Ở phía sau: lúc này có thấy không? |
| `behave` | `rule`, `zone?` | yes | Sự kiện: một quy tắc AI của camera: `loiter`, `line_cross`, `crowd`, `parked`, `left_zone`, `near_vehicle`. `zone` là vùng hoặc vạch của quy tắc |
| `plate` |  | yes | Sự kiện: đọc được biển số |
| `device` | `kind: loss\|tamper\|motion` | yes | Sự kiện do camera hoặc đầu ghi báo |
| `clock` | `every` s (60–86400) | yes | Sự kiện: theo chu kỳ |
| `face` | `people?`, `wait` s (≤ 120) | known, stranger, unsure | So sánh trên máy này; `unsure` khi hết giờ mà chưa thấy rõ mặt |
| `ask` | `service`, `question`, `fail` | yes, no, unsure | Gửi ảnh tới nhà cung cấp AI; `fail` là nhánh đi khi lỗi hoặc hết lượt trong ngày |
| `list` | `group?` | yes, no | Biển số có trong danh sách xe không? |
| `hours` | `from`, `to` | yes, no | Giờ địa phương, có thể qua nửa đêm |
| `snap` | `cam?`, `object` | out | Chụp ảnh cho các khối sau dùng |
| `zalo`, `tele` | `chats?` (none: every linked chat), `text`, `picture` | out | Gửi tin nhắn |
| `notice` | `text`, `loud` | out | Báo trong app |
| `hook` | `url`, `text?`, `picture` | out | Webhook `vnvr.scenario` |
| `mark` | `label` | out | Lưu sự kiện `other` kèm ảnh; sự kiện này không làm kịch bản nào chạy |
| `speak` | `where: computer\|remote`, `url`, `text`, `volume` %, `voice?`, `rate?` (50–200 %) | out | Loa của máy này, đọc bằng giọng đã chọn (xem mục Giọng đọc), hoặc webhook `vnvr.scenario` có `speak: true` |
| `once` | `gap` s (10–86400) | yes, no | Mỗi camera chỉ đi `yes` một lần trong `gap`, còn lại đi `no`. Đếm trong bộ nhớ: khởi động lại thì đếm lại từ đầu. Chạy thử luôn đi `yes` và không tính |
| `wait` | `secs` (1–3600) | out | Lượt chạy đứng chờ rồi đi tiếp |
| `end` |  |  | Kết thúc nhánh; không bắt buộc |

Khối gọi ra ngoài (`ask`, `snap`, `zalo`, `tele`, `hook`, `speak` với `remote`) có thêm `limit`, số giây tối đa cho một lần thử (≤ 120; 0: theo giới hạn của dịch vụ), và `retry`, số lần thử lại khi lỗi (≤ 3, cách nhau 3 giây). Tin nhắn có phản hồi quá chậm có thể bị gửi hai lần.

Câu chữ dùng được `{camera}`, `{time}`, `{person}`, `{plate}`, `{answer}`.

Khi luồng không bắt đầu bằng sự kiện `plate`, khối `list` và câu có `{plate}` sẽ chờ camera đọc biển số: tối đa 15 giây sau khi xe vào hình, 5 giây với sự kiện khác (không chờ với `clock`). Biển của xe đỗ sẵn không bị nhận nhầm là xe vừa đến. Khi đó `needs` có thêm `plates`. Biển số hoặc người không rõ được ghi là “chưa đọc được biển số” hoặc “người chưa nhận ra”. `speak` đọc biển số từng ký tự.

Khối có thể có `off: true` (trừ Bắt đầu và Kết thúc). Khối sự kiện đang tắt thì không kích hoạt gì. Khối khác bị bỏ qua: luồng đi tiếp theo đầu ra thứ nhất (`face`: `stranger`, `list`: `no`), và bước đó có `skip: true`. Khối đang tắt không tính vào `needs` và `sends`.

Kịch bản chưa xong vẫn lưu được nhưng không bật được. `problems` có `{node?, code, field?, port?, warning?}`: `no_camera`, `no_event`, `not_an_event`, `event_inside`, `unreachable`, `empty`, `zone_many_cameras` (chọn vùng thì chỉ được một camera), `event_off` (mọi khối có thể kích hoạt đều đang tắt), `no_action`, `open_branch` (chỉ cảnh báo).

## Khi chạy

- Cùng lúc tối đa 80 lượt chạy; sự kiện đến thêm bị bỏ. Trong đó 16 khối làm việc cùng lúc, không tính `wait`. Mỗi lượt tối đa 15 phút cộng thời gian của các khối `wait`.
- Tắt hoặc xoá kịch bản thì các lượt đang chạy dừng lại, trừ lượt chạy thử.
- `busy` quyết định sự kiện mới trên cùng camera lúc đang chạy: bỏ qua, chờ, hoặc chạy song song.
- AI đang tạm dừng thì không kịch bản nào bắt đầu, trừ `flows.run`.
- Kết quả phát hiện lấy từ cài đặt AI của chính camera, kịch bản không thêm bộ phát hiện riêng. Cảnh báo của camera và kịch bản cùng làm việc trên một lần phát hiện.
- Hành động lỗi được ghi vào lịch sử; các khối sau vẫn chạy.
- Mỗi bước có `from` (khối trước nó), `data` (`camera`, `time`, `class`, `rule`, `person`, `plate`, `answer`, và `text` là nội dung đã gửi, mỗi mục tối đa 300 ký tự; không bao giờ có địa chỉ) và `picture: true` khi có ảnh. Ảnh của 20 lượt gần nhất chỉ giữ trong bộ nhớ, lấy bằng `flows.picture`.
- `needs` cho biết camera còn thiếu gì: `ai`, `model`, `kind`, `rule`, `plates`, `people`, `camera`, hoặc `module` (đang tắt cho cả máy, không có `cam`).

## RPC (chỉ trong máy này)

| Phương thức | Tham số → kết quả |
|---|---|
| `flows.list` | → `{flows: FlowState[], paused, sealed}`; `FlowState` là kịch bản kèm `problems`, `needs`, `sends`, `lastRun?` |
| `flows.save` | `{flow, accept?}` → `FlowState`; không có `id` là tạo mới |
| `flows.turn` | `{id, on, accept?}` |
| `flows.remove` / `flows.runs` | `{id}` / `{id}` → `{runs}`, mới nhất trước |
| `flows.try` | `{flow, event?, answers?}` → `{steps}`: đi thử theo bản vẽ, không làm gì thật |
| `flows.run` | `{flow, event?, cam?, plate?, accept?, assume?}` → `{run}`: chạy một lần ngay trên `cam`, dù kịch bản bật hay tắt, đã lưu hay chưa. Các khối làm việc thật. Khối `see` ngay sau Bắt đầu sẽ nhìn qua camera tối đa 30 giây và dừng lượt chạy nếu không thấy; `assume: true` là coi như đã thấy. Sự kiện khác coi như vừa xảy ra. Bị từ chối ngay nếu AI của camera chưa thể phát hiện thứ đó |
| `flows.picture` | `{run, node}` → `{jpeg?}`: ảnh mà khối dùng để đi tiếp, rộng tối đa 960; không có khi không còn giữ |
| `flows.stop` | `{run}`; việc đã làm thì không hoàn lại |
| `flows.speak` | `{text, volume, voice?, rate?}`: đọc ngay trên máy này. `{instead?}`: lý do giọng của máy đọc thay (`key`, `nokey`, `service`) |
| `speech.get`, `speech.set` | `{voice, rate}` dùng chung cho cả app |
| `speech.key.set` | `{service: azure\|google, key, region?, accept}`: thử trước rồi cất vào vault; khoá rỗng là gỡ |
| `speech.voices` | `{service}`: các giọng cho ngôn ngữ của app |

Kịch bản đang bật mà gửi gì ra ngoài (`sends`: `ask`, `zalo`, `tele`, `hook`, `speak` với `remote` hoặc giọng trực tuyến) thì phải có `accept: true`, nếu không trả `1200`. Nhà cung cấp AI đang được kịch bản dùng thì không xoá được. Thông báo: `flows.changed {id}`, và `flows.progress {run, flow, cam, test?, node?, step?, end?, done?}` khi một khối bắt đầu (`node`), xong (`node`, `step`) và khi cả lượt kết thúc (`end`).

## Chia sẻ

Kịch bản được chuyển cho nhau dưới dạng JSON: `{vnvr: "scenario", version: 1, name, icon, nodes, edges}`. `ui/src/lib/flows/share.ts` ghi và đọc tệp này, và biết mỗi khối được phép có gì trong tệp. Camera, vùng, người, nhóm xe, nhà cung cấp AI, cuộc trò chuyện và địa chỉ thuộc về từng máy: không ghi ra và cũng không đọc vào, nên tệp của người lạ không thể khiến kịch bản gửi gì tới địa chỉ của họ. Kịch bản nhập vào ở trạng thái tắt và chưa lưu. Khối của phiên bản VNVR mới hơn bị từ chối kèm lý do đó.

## Mã hoá

Các cài đặt có khoá bắt đầu bằng `ai.` hoặc `flows.` được lưu bằng AES-GCM; khoá `settings/key` nằm trong kho khoá của hệ điều hành và đi kèm bản sao lưu VNVR. Phiên bản cũ hơn không đọc được. File model không được mã hoá.

## Test

```bash
cd core && go test -race ./internal/flows ./internal/speech && go test -run Flow ./internal/app
cd ui && pnpm vitest run src/lib/flows src/core/mock/flows.spec.ts
```

## Giọng đọc

`core/internal/speech`. Một giọng là `computer` (macOS `say`, giọng của Windows, `spd-say` trên Linux), `azure:<tên>` hoặc `google:<tên>`; hai loại sau dùng khoá của chính người dùng. Khi chưa chọn, giọng là Hoài My của Azure (`vi-VN-HoaiMyNeural`; tiếng Anh: Ava) nếu đã có khoá Azure, không thì `computer`. Âm thanh trả về là WAV; 24 câu gần nhất được giữ trong bộ nhớ. Dịch vụ lỗi thì giọng của máy đọc thay.

Microsoft Edge đọc trang web bằng đúng các giọng này, nhưng dịch vụ đó chỉ mở cho Edge, nên VNVR dùng Azure Speech.

## Giới hạn

- `speak` chỉ đọc câu chữ, chưa phát file âm thanh. Khi cả giọng trực tuyến lẫn giọng của máy đều không đọc được ngôn ngữ đó, bước này báo lỗi và ghi rõ lý do.
- `left_zone` không phân biệt được chủ xe với kẻ trộm: chỉ khối `face` làm được, khi nhìn rõ mặt. Các xe đỗ sát nhau có thể bị nhận lẫn. Xe biến mất mà không thấy ai ở gần thì không báo.
- Chưa có khối cho loa của camera, còi, đèn, đếm và lưu video. Có thể làm qua hệ thống khác bằng webhook.
- Gửi vào nhóm Zalo được hay không tuỳ Zalo cho phép bot làm gì; chưa thử với nhóm thật.
- Đọc thành tiếng trên Windows và Linux mới chỉ có unit test.
