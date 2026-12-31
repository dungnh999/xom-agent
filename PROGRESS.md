# Progress xóm Agent V1

## Phase 00 — Đủ điều kiện cho MVP một worker

Owner cung cấp kết quả từ VPS Ubuntu 24.04 LTS. MVP sử dụng **một tài khoản ChatGPT, một worker thực thi và sáu vai trò Agent**. Kiến trúc giữ worker 02 để mở rộng.

| Hạng mục | Bằng chứng trên VPS |
| --- | --- |
| Go backend và SQLite | PASS |
| Native sandbox worker 01 và 02 | PASS sau reboot |
| Worker 01 đăng nhập ChatGPT và check | PASS · check 52 ms |
| Worker 01 JSONL smoke | PASS · 11014 ms |
| Worker 01 resume | PASS · 5280 ms |
| Worker 02 chưa đăng nhập | Trả `chatgpt_login_required` đúng yêu cầu |
| Timeout | `timed_out/deadline` · 3003 ms |
| Khóa concurrency | Worker 02 trả HTTP 409 `busy` |
| Cancellation | `cancelled/cancel_requested` · 2316 ms, khóa được giải phóng |
| Tài nguyên đã ghi nhận | VPS RAM 3,8 GiB, available 3,4 GiB, swap 0 B. App RAM 11,47 MiB. Worker 01 MemoryPeak 280408064 byte |

### Bằng chứng còn thiếu

- **Worker 02** chưa xác thực ChatGPT. Login, check ở trạng thái đã đăng nhập, smoke và resume của chính tài khoản đó còn PENDING. Nghiệm thu hai worker đã đăng nhập chưa hoàn tất.
- **Journal audit** cần đối chiếu sự kiện worker theo ID job, tài khoản và kết quả, đồng thời kiểm tra các log chia sẻ đã che secret.
- **Tài nguyên trong tác vụ thực tế** cần số đo CPU và RAM trước, trong và sau một tác vụ đại diện. Các số đã ghi nhận là baseline hiện có.

### Hồ sơ trước nghiệm thu

Docker hello-world và build CLI 0.180.0 đã PASS trên VPS. Bubblewrap trong Docker gặp lỗi namespace, worker chuyển sang native systemd. Kiểm tra AppArmor preflight phiên bản `6445c75` PASS bảy fixture local. Docker Desktop đã kiểm tra UI shell 25 route tại 1440×960, 834×1112 và 390×844. [Runbook VPS](docs/PHASE_00_VPS.md), [runbook DSM lịch sử](docs/PHASE_00_NAS.md).

## Phase 01 — PASS cho phạm vi Foundation

Foundation giữ cùng app shell và SQLite WAL. Phạm vi checkpoint gồm SQLite migrations, bootstrap và xác thực Owner, quản lý phiên, CSRF và audit xác thực. Queue, workflow và thực thi Agent thuộc các mốc tiếp theo.

- Migration v1 nâng database Phase 00 và tạo schema Owner, bootstrap code, session, giới hạn đăng nhập và auth audit.
- Initial Setup và Login nối Go API. Lấy mã bootstrap có hạn dùng qua CLI trong container app. Logout thu hồi phiên hiện tại. Activity & Audit Logs đọc metadata xác thực qua API có kiểm tra phiên.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, `npm run build`, kiểm tra Compose cơ sở và overlay VPS, build image app. Go tests bao phủ nâng database cũ, chạy lại migration, bootstrap đồng thời, hạn phiên, CSRF, khóa đăng nhập và thu hồi phiên.
- Playwright trên Edge/Docker Desktop đã kiểm tra bootstrap, cookie bảo mật, login/logout, audit riêng tư, dữ liệu và phiên sau restart. 23 route workspace không cuộn ngang toàn trang tại 1440×960, 834×1112 và 390×844. Login và Initial Setup nghiệm thu theo trạng thái phiên.
- Owner báo VPS chạy commit `9adb5c5` tại `https://agent.xomcoding.me`, qua Nginx HTTPS và Cloudflare Access. Initial Setup, Login và restart container app đều PASS. Dữ liệu SQLite và phiên đăng nhập được giữ sau restart.
- Đối chiếu tiêu chí Foundation: đường truy cập HTTPS, thiết lập Owner, đăng nhập và persistence đã có bằng chứng VPS. Migration database cũ, logout, hạn phiên, CSRF, khóa đăng nhập, audit xác thực riêng tư và shell responsive đã có bằng chứng local.
- Chưa có bằng chứng chạy lại logout, CSRF và audit xác thực trực tiếp trên VPS. Kiểm tra backup/restore thuộc Phase 06. Audit journal của worker và tài nguyên trong tác vụ thực tế vẫn là các mục riêng của Phase 00.

## Phase 02 — Luồng thực thi MVP PASS trên VPS, SSE reconnect PENDING

- Worker 01 nhận task văn bản qua Unix RPC, dùng Codex native, một tài khoản ChatGPT và sandbox read-only. Sáu vai trò có instruction mặc định và sửa được. Task Board lưu hàng đợi SQLite v2, từng lượt có ID để đối soát sau restart, mỗi lúc một job. Owner có thể hủy và chạy lại task. Hết quota hoặc thiếu xác thực sẽ tạm dừng hàng đợi.
- Live Logs phát metadata qua SSE và hỗ trợ nối tiếp bằng Last-Event-ID. Task Detail hiển thị kết quả. AI Accounts hiển thị trạng thái đăng nhập do worker kiểm tra. Task thao tác source và project workspace thuộc Phase 05.
- Local PASS: toàn bộ Go tests với SQLite, npm ci/build, build image app và binary worker amd64, Compose cơ sở và overlay, kiểm tra AppArmor fixture và cú pháp runbook. Go tests bao phủ migration giữ Owner/session, chặn ghi cross-origin, SSE replay, mất phản hồi RPC, restart, quota và khóa khi hủy.
- Playwright PASS trên Docker Desktop với Unix RPC fixture: Owner setup, sáu Agent, lưu instruction, submit/run, kết quả, SSE, restart app và cancellation. 23 route workspace ở 1440×960, 834×1112 và 390×844 đều đạt kiểm tra viewport. Fixture không gọi model thật.
- Log VPS do Owner cung cấp xác nhận build binary worker và image app, khởi động container `xom-agent-phase00-app-1` và health `{"sqlite":"available"}`. Sandbox worker 01 sau cập nhật PASS, `code=ok`, 310 ms, job `7c4508a90a883a407228e44cbffa3829`.
- Owner xác nhận task trên VPS đã chuyển sang **Hoàn tất** (`passed`). Đường chạy này yêu cầu Worker 01 xác nhận phiên ChatGPT, Codex hoàn thành và worker đọc được kết quả JSONL.
- Ảnh Live Logs do Owner cung cấp hiển thị **Đã kết nối** và đủ bốn trạng thái của task `43c9bce9`: Chờ chạy → Đang chuyển → Đang chạy lúc 13:12:20, rồi Hoàn tất · `ok` lúc 13:12:40. Đã xác nhận giao diện nhận và hiển thị chuỗi sự kiện.
- Ảnh Task Detail do Owner cung cấp xác nhận task Leader **Viết checklist**, lượt 1, ở trạng thái **Hoàn tất**. Mục **Kết quả** hiển thị checklist nghiệm thu landing page gồm đúng năm bước. Tiêu chí hiển thị kết quả trên VPS PASS.
- Log do Owner cung cấp xác nhận hai lượt bổ sung trên VPS đều Hoàn tất · `ok`: `68ae492b` chạy 13:28:07–13:28:37 và `41ce05db` chạy 13:28:53–13:29:05.
- Hàng đợi một worker trên VPS PASS theo log Owner cung cấp: `be6195e9` bắt đầu lúc 13:41:49, `0dd37802` vào Chờ chạy lúc 13:41:50. Sau khi task đầu Hoàn tất · `ok` lúc 13:42:22, task thứ hai mới Đang chạy lúc 13:42:23 và Hoàn tất · `ok` lúc 13:42:34.
- Hủy task đang chạy và nhả hàng đợi trên VPS PASS theo log Owner cung cấp: `62392d99` bắt đầu lúc 13:44:20, `a1868a3d` vào Chờ chạy lúc 13:44:22. Task đầu chuyển Đang hủy → Đã hủy lúc 13:44:27 theo yêu cầu Owner. Task sau bắt đầu lúc 13:44:28 và Hoàn tất · `ok` lúc 13:44:38.
- Phục hồi task đang chạy sau restart app PASS theo Live Logs và Docker events do Owner gửi. Ngày 2026-12-30 (+0700), task `f6408928` Đang chạy lúc 13:46:39, app restart lúc 13:46:41 và 13:47:05, rồi cùng task Hoàn tất · `ok` lúc 13:47:12. Live Logs chỉ hiển thị một chuỗi thực thi. Lần restart lúc 13:47:16 xảy ra sau khi task hoàn tất.
- Journal audit của lượt phục hồi PASS theo trích xuất do Owner cung cấp. Worker 01, PID `11446`, ghi đúng một `started` và một `finished` cho job `f640892875a4352fd8db440f51bd677e`, kết quả `passed/ok`, `duration_ms=32831`. Hai dòng chứa metadata thực thi. Bằng chứng xác nhận job này không chạy trùng trong khoảng kiểm tra qua hai lần restart app.
- Baseline Worker 01 trên VPS lúc 13:49:46–13:50:01 (+0700): `MemoryCurrent=45010944` byte (~42,9 MiB), `MemoryPeak=116379648` byte (~111 MiB) và `CPUUsageNSec=8789722000` giữ nguyên qua bốn mẫu. VPS còn 3,3 GiB RAM khả dụng, swap dùng 0 B. Giá trị đỉnh là của unit tại thời điểm lấy mẫu. Chưa có task ID và mốc thực thi tương ứng với đợt đo này.
- Đo CPU/RAM trong task đại diện PASS. Journal xác nhận Worker 01 chạy `97e64d4a` từ 13:51:13 đến 13:51:45 (+0700), kết quả `passed/ok`, `duration_ms=31755`. Trong đợt đo 13:51:14–13:51:47, RAM lấy mẫu cao nhất 96911360 byte (~92,4 MiB) lúc 13:51:17 và còn 43474944 byte (~41,5 MiB) ở mẫu sau khi task kết thúc. `CPUUsageNSec` tăng 483650000 ns (~0,484 giây CPU) trong khoảng lấy mẫu. `MemoryPeak` của unit giữ ở 116379648 byte.
- Bản trích Live Logs mới hiển thị Đã kết nối và đủ trạng thái cho `97e64d4a`: Chờ chạy → Đang chuyển → Đang chạy lúc 13:51:13, rồi Hoàn tất · `ok` lúc 13:51:45, khớp journal. Còn PENDING xác nhận tab cập nhật mà không tải lại, nhất là trong lần app restart khi `f6408928` đang chạy. [Runbook Phase 02](docs/PHASE_02_VPS.md).

## Phase 03 — Projects và Task Board theo dự án

- SQLite migration v3 và API Projects có xác thực Owner đã nối Create Project, Projects List và Project Detail. Lưu ba loại dự án, URL tham khảo tùy chọn, yêu cầu và chế độ vận hành. Dự án mới bắt đầu ở Đang lập kế hoạch. Danh sách phân trang theo cursor.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, `npm run build`, kiểm tra cả hai cấu hình Compose và build image app. API tests kiểm tra quyền Owner, CSRF, URL không hợp lệ, tạo/xem dự án sau khi mở lại SQLite và phân trang khi timestamp trùng. Smoke qua HTTP loopback trên image vừa build tạo, liệt kê và xem chi tiết thành công cả ba loại dự án.
- VPS PASS cho thao tác tạo và mở chi tiết dự án theo ảnh Owner cung cấp. Dự án **Landing page aff vps hosting** hiển thị đúng yêu cầu đã nhập, loại **Build from Idea**, chế độ **Semi-auto** và trạng thái **Đang lập kế hoạch**.
- Migration SQLite v4 gắn task mới với dự án qua khóa ngoại tùy chọn. Tab **Tasks** mở bảng Kanban hoặc danh sách của dự án và gắn task tạo tại đó với đúng dự án. Task Board toàn hệ thống tiếp tục hiển thị cả task cũ và task theo dự án.
- Local PASS cho Task Board theo dự án. `CGO_ENABLED=1 go test -tags libsqlite3 ./...` trong Docker Desktop kiểm tra nâng SQLite v3 lên v4, giữ kết quả và sự kiện cũ, lọc hai dự án, từ chối dự án không tồn tại và đọc lại liên kết sau khi mở lại database. `npm ci` và `npm run build` PASS trên Windows. Cả hai cấu hình Compose, `docker compose build app` và health check image mới trong Compose project kiểm thử riêng đều PASS.
- VPS PASS cho luồng **Project Detail → Tasks → Hoàn tất** theo ảnh từ trình duyệt tích hợp Codex do Owner cung cấp. Task Board hiển thị đúng dự án **Landing page aff vps hosting** và task **Lập kế hoạch landing page VPS** của Leader trong cột **Done**.
- PENDING trên VPS: nội dung kết quả trong Task Detail, nút quay về bảng dự án từ Task Detail và đối chiếu giao diện ở 1440×960, 834×1112 và 390×844.
- SQLite migration v5 lưu các bước Pipeline và quyết định Owner theo phiên bản PRD. Dự án Semi-auto hoặc Auto build bắt đầu từ nút trong Pipeline. Leader phân tích, Research và Leader lập PRD chạy theo thứ tự trên hàng đợi hiện có. Owner có thể duyệt hoặc yêu cầu sửa PRD. Designer chỉ nhận việc sau khi Owner duyệt phiên bản hiện tại và trả đề xuất thiết kế dạng văn bản. Dự án Manual tiếp tục tạo task qua Task Board.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, `npm run build`, kiểm tra Compose cơ sở và overlay VPS, build image và `GET /api/health` trên Docker Desktop. Kiểm thử Go với worker giả lập xác nhận thứ tự, truyền kết quả giữa các bước, giữ cổng duyệt qua lần mở lại SQLite, CSRF, yêu cầu sửa, từ chối duyệt bản cũ, Designer nhận PRD đã duyệt và migration v5 giữ task cũ.
- VPS đạt phần kiểm tra thứ tự và chặn bước sau theo ảnh từ trình duyệt tích hợp Codex. **Phân tích yêu cầu** và **Nghiên cứu** hoàn tất, **Lập kế hoạch (PRD)** báo **Quá thời hạn**, **Đề xuất thiết kế** vẫn **Chờ bước trước**.
- Owner báo PRD lại quá thời hạn sau khi chọn **Chạy lại**. Chưa có log worker để đối chiếu thời gian thực tế. Bản sửa rút gọn yêu cầu PRD và tăng thời hạn thực thi của bước này từ 120 lên 300 giây khi dùng cấu hình Agent mặc định. Cấu hình Agent ngắn hơn vẫn được áp dụng.
- Bản sửa timeout PASS local với `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, `npm run build`, kiểm tra hai cấu hình Compose, build app, build Worker amd64 và health check. Test tái hiện PRD quá hạn, chạy lại cùng task với ID lượt chạy mới, giữ hai kết quả trước và giữ Designer ở trạng thái chờ duyệt. RPC chấp nhận tham số 300 giây, từ chối 301 giây và yêu cầu sandbox đạt trước khi chạy.
- Owner xác nhận trên VPS rằng PRD đã đến **Chờ duyệt** sau khi nhận bản sửa timeout. Ghi PASS cho luồng PRD đến cổng duyệt. Chưa có số đo thời gian của lượt thành công hoặc log xác minh sandbox sau cập nhật.
- VPS PASS cho Pipeline từ **Phân tích yêu cầu** đến **Đề xuất thiết kế** theo xác nhận của Owner. PRD dừng chờ duyệt. Sau khi Owner duyệt, Designer bắt đầu chạy và hoàn tất. Kiểm tra responsive tiếp tục PENDING.
- Pipeline nối **Xem mockup thiết kế** tới Product Preview. Owner có thể tạo mockup từ đề xuất Designer đã hoàn tất, xem Desktop, Tablet và Điện thoại, rồi duyệt đúng phiên bản. Worker trả dữ liệu có cấu trúc và React dựng bố cục, CTA minh họa, bảng so sánh và FAQ khi có trong dữ liệu. Migration v6 lưu quyết định duyệt. Task Detail đưa kết quả lên trước phần mô tả.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, `npm run build`, cả hai cấu hình Compose, build app và health check Docker Desktop. Test Go dùng Worker giả lập để kiểm tra dữ liệu sai, chạy lại, từ chối duyệt bản cũ và lưu quyết định qua lần mở lại SQLite. Trình duyệt tích hợp Codex kiểm tra giao diện bằng fixture riêng ở 1440×960, 834×1112 và 390×844, đổi thiết bị bằng bàn phím, kiểm tra trang không tràn ngang và duyệt mockup local.
- PENDING nghiệm thu tạo mockup thật bằng Worker 01 và duyệt trên VPS. Mốc tiếp theo là chuyển thiết kế đã duyệt cho Developer. Duyệt release, priority, pause/resume, phân công lại và vòng sửa QA còn lại trong Phase 03. SSE tự nối lại của Phase 02 vẫn được theo dõi riêng.

## Account Manager & Quota Recovery — Local PASS, VPS PENDING

- Migration v7 giữ dự án, task và quyết định duyệt, ghim các task hiện có vào Worker 01 và giữ Worker 02 ở trạng thái Disabled mặc định. Owner có thể phân công tài khoản cho Agent hoặc dự án. Phân công mới áp dụng khi tạo task. Hai Worker native có socket và thông tin xác thực riêng, dùng chung khóa concurrency 1.
- Go/SQLite lưu bước Pipeline và trạng thái khóa tài khoản khi có `usage_limited` hoặc yêu cầu đăng nhập. Sau restart, resume có xác nhận và đúng phiên bản khóa sẽ tạo một lượt trên cùng Worker. Lỗi RPC không rõ kết quả giữ lượt cũ để đối soát. Chỉ Worker xác nhận `worker_interrupted` mới cho phép Owner chuyển lượt sang tài khoản khác đã phân công và sẵn sàng. Live Logs lưu metadata trạng thái, phân công và khôi phục.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, build frontend, cả hai cấu hình Compose, build app, worker native amd64 và health check Docker Desktop. Bộ test Go dùng Worker giả lập để kiểm tra lỗi quota, restart SQLite, resume lặp, RPC mất kết nối, concurrency 1 và failover đủ quyền.
- Playwright trong trình duyệt Codex PASS trên database kiểm thử nâng từ v6. Kiểm tra AI Accounts ở 1440×960, 834×1112, 390×844, bật Worker 02 từ Disabled sang Offline, phân công dự án và tải lại, audit qua Live Logs, mở mockup và giữ quyết định duyệt sau migration.
- Owner gửi bằng chứng VPS cho lần triển khai Account Manager: sandbox job `7e99024afa7f840be4b0f3cb87282dd1` trả `passed/ok` sau 334 ms, app khởi động và health trả `sqlite: available`. Trích đoạn không ghi số Worker của job này. Nghiệm thu Worker 02 bằng tài khoản riêng và quota thực tế vẫn PENDING.

### Quota App Server

- CLI 0.180.0 trên Docker Desktop sinh được schema cho RPC đọc và thông báo quota. Handshake stdio thành công, `account/rateLimits/read` trả lỗi `-32600` trong container không đăng nhập. Schema của đúng phiên bản có `ordinaryUsageAllowed`, nullable, dùng làm căn cứ tự resume sau khi nhận phản hồi mới trên cùng Worker. Không suy ra phục hồi từ countdown hoặc phần trăm.
- Migration v8 lưu thời điểm khóa quota để loại dữ liệu cũ. Worker đọc qua stdio dưới Linux user và `CODEX_HOME` riêng, dùng khóa chung và cleanup cgroup. AI Accounts hiển thị các cửa sổ trả về cùng countdown giờ Việt Nam, hoặc **Unknown** khi thiếu dữ liệu. [Runbook VPS](docs/ACCOUNT_RECOVERY_VPS.md#kiểm-tra-quota-app-server-trên-worker-01).
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, build frontend, hai cấu hình Compose, build app và Worker amd64, health check SQLite sau nâng v7 lên v8. Go tests xác nhận dữ liệu giảm hoặc giờ reset đã qua chưa đủ để resume, phản hồi trước khóa bị loại, Worker bận giữ trạng thái chờ và cùng một chứng cứ chỉ tạo một lượt mới. Playwright trong Codex kiểm tra dữ liệu fixture đa cửa sổ, countdown giờ Việt Nam, trường thiếu hiện Unknown và không tràn ngang ở 1440×960, 834×1112, 390×844.
- Ảnh Owner cung cấp xác nhận Worker 01 trên VPS nhận được cửa sổ Codex 300 phút (0% đã dùng) và 10.080 phút (16% đã dùng), cùng mốc reset giờ Việt Nam. Ghi PASS cho nhận và hiển thị dữ liệu thật. Ảnh cũng cho thấy nhãn Chính/Phụ dễ nhầm với tên gói và trạng thái Đang chạy có thể xuất hiện trong lượt đọc quota.
- Sửa hiển thị theo thời lượng API trả về, tách gói từ `planType` nếu có và hiện riêng trạng thái cập nhật quota. VPS PENDING đối chiếu tên gói, số liệu với Codex và một lượt tự resume sau khi quota thực sự phục hồi.
- Local PASS cho bản sửa nhãn: Go tests, npm ci/build, Compose config, build app và Worker amd64, health check. Playwright trong Codex dùng fixture Business với 300 và 10.080 phút để đối chiếu nhãn **5 giờ**, **7 ngày**, trạng thái **Đang cập nhật quota** và bố cục tại 1440×960, 834×1112, 390×844.

## Developer Workspace MVP — VPS PENDING

- Tạm chốt Account Manager theo yêu cầu Owner. Concurrency 1, phân công, quota và recovery tiếp tục dùng hàng đợi hiện tại.
- Migration v9 nối mockup đã duyệt với hai task Developer tuần tự cho Build from Idea. Worker nhận đúng yêu cầu, PRD, design system và mockup đã duyệt. Build tĩnh ghi bộ source đã kiểm tra trong sandbox workspace-write qua trình ghi cố định. App lưu checkpoint Git cục bộ, thư mục theo project và quyết định duyệt theo ID artifact.
- File/Source, Git diff/history, tiến độ, build log và preview HTML/CSS dùng dữ liệu thật. Preview dùng iframe sandbox riêng, bỏ tài nguyên ngoài, script, form và điều hướng. JS vẫn có trong source. Owner có thể yêu cầu sửa hoặc duyệt artifact để chuẩn bị bàn giao QA. Import repository, chạy JS trong preview và QA thực thi còn PENDING.
- Playwright local trong Codex với Worker giả lập đã kiểm tra hai task tạo source, Git diff thật, mở preview sandbox ở 1440×960, 834×1112, 390×844 bằng bàn phím và duyệt artifact sang bàn giao QA.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...` trong Docker có Git, `npm ci`, `npm run build`, cấu hình Compose cơ sở và VPS, build app/Worker amd64 và health SQLite. Go tests kiểm tra cổng duyệt, thứ tự task, restart, revision, từ chối duyệt bản cũ, truy cập chéo project, tên file vượt scope và symlink. Trình ghi Worker amd64 chạy thành công với UID 1000 trong container dùng filesystem read-only và thư mục đích tạm, tắt network. Bài thử này chưa xác nhận sandbox native của VPS.
- Nghiệm thu Worker native, tuyến ghi workspace-write và một website thật từ mockup trên VPS còn PENDING. [Runbook Workspace](docs/DEVELOPER_WORKSPACE_VPS.md).

## Designer Revision Workflow — Phase 03 và 05

- SQLite v10 lưu góp ý, ảnh tham khảo, liên kết đến mockup gốc, bản đang chọn và lịch sử quyết định. Mỗi lần sửa có task Designer riêng. Khi retry hoặc phục hồi quota, task giữ đầu vào và chỉ tạo phiên bản khi kết quả hợp lệ. Ảnh giới hạn 2 tệp PNG/JPEG, tối đa 320 KiB và 2048 × 2048 px mỗi tệp. Audit lưu metadata.
- Gửi yêu cầu sửa hoặc chọn phiên bản khác thu hồi duyệt và hủy các task Developer đang chờ hoặc tạm dừng của vòng trước. Khi Developer đang thực thi, Owner cần chờ task kết thúc hoặc hủy task trước khi đổi bản. Workspace giữ các checkpoint cũ. API bắt đầu triển khai kiểm tra ID phiên bản đã duyệt.
- macOS PASS với `npm ci --no-audit --no-fund`, `npm run build` trong frontend và `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/xom-revision-worker ./cmd/phase00-worker` trong backend. Chạy trực tiếp `go test ./...` trên macOS bị giới hạn bởi syscall cgroup của Linux ở worker.
- Docker Desktop Linux có Git PASS với `CGO_ENABLED=1 go test -tags libsqlite3 ./...`. Worker giả lập kiểm tra ảnh sai định dạng, chặn yêu cầu trùng, pause do quota, mở lại SQLite, resume kèm ảnh, bảo toàn bản trước, chọn lại và duyệt đúng bản trước khi Developer nhận việc. PASS cấu hình `docker compose config --quiet` và `XOM_WORKER_RPC_GID=1999 docker compose -f compose.yaml -f compose.vps.yaml config --quiet` với GID kiểm thử.
- Docker Desktop PASS với `docker compose build app` và `GET /api/health` trả SQLite available. Chrome/Playwright chạy `node /tmp/xom-revision-browser.6jvc37/check.cjs` trên image app, SQLite fixture riêng và API thật. PASS tại 1440×960, 834×1112 và 390×844 khi so sánh, chuyển thiết bị bằng bàn phím, trả focus sau Escape, cuộn riêng bảng trên điện thoại và kiểm tra tràn ngang. Đã đối chiếu ảnh với prototype và bốn board. PASS chọn bản cũ, duyệt, mở Workspace, gửi góp ý kèm PNG, từ chối truy cập ảnh ẩn danh và chặn bàn giao cũ với HTTP 409.
- VPS PENDING. Cần cập nhật cả app và worker amd64, xác nhận sandbox trước khi chạy, kiểm tra Worker 01 nhận ảnh qua Codex CLI, tạo bản sửa thật và bàn giao sau duyệt lại. Phục hồi quota thật vẫn chờ bằng chứng trên VPS.
- [Runbook Designer Revision VPS](docs/DESIGNER_REVISION_VPS.md) có lệnh cập nhật app và Worker, sao lưu volume trước migration, nghiệm thu CTA chỉ có trong ảnh và đối chiếu journal. Local PASS với `bash -n scripts/deploy-designer-revision-vps.sh`, `bash -n scripts/setup-vps.sh` và kiểm tra cú pháp các khối Bash trong runbook. Fixture lệnh Docker/systemd xác nhận app chỉ được bật khi cả hai sandbox đạt. Triển khai và nghiệm thu Codex thật trên VPS PENDING.

## Designer Revision — xác nhận của Owner sau 3a3af4e

- VPS PASS theo Owner cho thao tác chỉnh sửa mockup. Chưa có bằng chứng riêng về đọc CTA từ ảnh, từng kích thước màn hình, duyệt lại, bàn giao Developer hay phục hồi quota thật. Các mục đó tiếp tục PENDING.

## Phase 05 — Developer Workspace Advanced

- Migration v11 giữ checkpoint, source và quyết định cũ. Snapshot mới hỗ trợ 512 file, tổng 4 MiB JSON, tối đa 1 MiB mỗi file. Worker đọc thêm file theo tên, ghi các file thay đổi và giữ phần còn lại. Git tạo nhánh cục bộ theo lượt, lưu diff và cho phép khôi phục thành phiên bản mới phải duyệt lại. Import repository GitHub công khai theo SHA cần xác nhận Owner. Duyệt QA gắn với đúng artifact.
- Build và preview dùng container tạm offline, không mount thư mục host hoặc Docker socket. systemd nhận dữ liệu qua Unix socket và dùng chung khóa với Worker. Artifact gồm web đã build và binary API Go nén nếu có. Firefox xử lý JavaScript bên trong phiên riêng. API Owner truyền khung hình và thao tác. [Runbook triển khai, backup và nghiệm thu](docs/DEVELOPER_WORKSPACE_VPS.md).
- Local macOS PASS với `CGO_ENABLED=1 go test -tags libsqlite3 ./internal/... .`, `CGO_ENABLED=1 go test -race -tags libsqlite3 ./internal/agentruntime ./internal/workspace`, `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/xom-advanced-worker ./cmd/phase00-worker`, `npm ci --no-audit --no-fund`, `npm run build`, `bash scripts/tests/setup-vps-apparmor.sh` và kiểm tra cú pháp script. Test dùng Worker và socket fixture kiểm tra ảnh, hết quota giữa revision, restart, resume giữ source, chống duyệt cũ, rollback, truy cập chéo dự án và ZIP không hợp lệ.
- Docker Desktop PASS với `CGO_ENABLED=1 go test -tags libsqlite3 ./...` trong Linux có Git, `docker compose config --quiet`, `XOM_WORKER_RPC_GID=1999 docker compose -f compose.yaml -f compose.vps.yaml config --quiet` (GID thử), `docker compose build app` amd64 và health SQLite. Runner local Linux arm64 PASS với `docker build -f runtime/project/Dockerfile -t xom-project:local .` và `python3 scripts/tests/project-runner.py`. Đã chạy Node test quyền non-root, filesystem, network, socket, storage và cookie trống, React/TS/Vite, upload, chỉnh ảnh, xuất PNG, Go test migration/ghi đọc SQLite và mở API health bằng Firefox. Một mẫu build Go local khoảng 277 MiB trên giới hạn 1280 MiB.
- Chrome Playwright local PASS với `node /tmp/xom-revision-browser.6jvc37/advanced.cjs`, app Go dùng đường dẫn tạm, SQLite fixture có checkpoint đã build và cầu nối Unix socket tới Docker. Đã kiểm tra Files, Git, đổi thiết bị bằng bàn phím và trang không tràn ngang ở 1440×960, 834×1112, 390×844. Upload PNG 200×200, kênh đỏ thay đổi 100 → 148 → 156, Before 100, After 156. Đã đọc lại file tải xuống đúng 200×200 và giá trị 156.
- VPS PASS riêng cho đo nền qua `ssh xom-agent-monitor`, `nproc`, `free -m`, `vmstat 2 11`, `ps -C xom-agent`, `systemctl show xom-agent-worker@01.service`. Ngày 2026-12-30 khoảng 21:05 (+07), 2 vCPU, RAM 3915 MiB, available 3311 MiB, swap 0/2047 MiB, CPU idle 98–100% trong 10 khoảng 2 giây. App RSS 15776 KiB, Worker 01 MemoryCurrent 5681152 byte và MemoryPeak 60133376 byte. Đây là dịch vụ hiện hữu trước khi cập nhật.
- PENDING trên VPS cho deployment v11, systemd runner, ứng dụng do Codex thật tạo, đo tải khi build/preview và quota thật. Alias được cấp chỉ có quyền giám sát. Import từ GitHub thật còn PENDING, kiểm thử local dùng archive fixture. Cần Owner triển khai theo runbook sau khi duyệt release, rồi ghi kết quả từng bài kiểm tra.
- Local PASS với bash -n cho các khối Bash của runbook và mô phỏng scripts/deploy-workspace-vps.sh bằng lệnh giả lập. Đã kiểm tra archive có SQLite, lỗi sandbox 01 hoặc 02 đều chặn bật app, cả hai đạt mới chạy Compose up. Chưa thực hiện backup hoặc restore trên VPS.

## Timeout theo loại task và đồng hồ Worker — schema v12

- Đối chiếu mã 356615f. Research dùng mặc định 120 giây, trần Agent Team và SQLite là 120. PRD, mockup và Developer có nhánh riêng nâng mặc định lên 300. RPC giới hạn trường timeout ở 300 giây. Client và HTTP Worker dùng 5 giây mỗi request bất đồng bộ. Native Worker tính cả bước check tài khoản trong hạn task.
- VPS PENDING đối chiếu từng lượt. Qua ssh xom-agent-monitor, systemctl show xom-agent-worker@01.service xác nhận RuntimeMaxUSec=infinity, TimeoutStopUSec=10s. journalctl -u xom-agent-worker@01.service cảnh báo không có quyền đọc journal hệ thống. Chưa xác nhận duration_ms của dự án chỉnh ảnh. Không triển khai trên VPS.
- v12 áp dụng 300 giây cho Leader và Research, 600 cho Designer, Mockup và QA, 900 cho Developer, giữ Growth 120. Giá trị cũ dưới 120 được giữ, 120 được coi là mặc định. Chốt khi lấy task khỏi hàng đợi, giữ qua restart. Lượt mới sau retry nhận cấu hình mới. Task Detail dùng mốc giờ, thời lượng và Job ID từ lượt Worker. Giữ khóa dùng chung, cancellation, kiểm tra containment và tối đa bốn lượt, không tự retry timeout.
- Local PASS với CGO_ENABLED=1 go test -tags libsqlite3 ./internal/... . và go test -race -tags libsqlite3 ./internal/agentruntime ./internal/storage, cross-build Worker linux/amd64, npm ci --no-audit --no-fund và npm run build. Test migration v11, retry, restart, timeout, cancellation, ưu tiên containment_failed và Mockup riêng. Playwright Chrome với app Go và SQLite fixture qua node /tmp/xom-revision-browser.6jvc37/clock.cjs PASS tại 1440×960, 834×1112, 390×844 cho lưu bằng bàn phím, reload, deadline, đồng hồ chạy và kiểm tra tràn ngang.
- Docker Desktop PASS với go test -tags libsqlite3 ./... trên Linux, docker compose config --quiet bản cơ sở và overlay VPS với XOM_WORKER_RPC_GID=1999, docker compose build app và health SQLite trên image amd64. bash -n scripts/deploy-workspace-vps.sh PASS. [Runbook v12](docs/DEVELOPER_WORKSPACE_VPS.md) hướng dẫn cập nhật cả app và Worker, đối chiếu journal và kiểm tra Codex thật cùng cgroup trên VPS.

## Research Pipeline trên dự án hiện hữu — schema v13

- VPS xác nhận lỗi qua journal do Owner cung cấp. Hai lượt Research trả timed_out/deadline sau 120016 ms và 120032 ms. Qua ssh xom-agent-monitor, systemctl show xác nhận cả hai Worker có RuntimeMaxUSec=infinity và WatchdogUSec=0. Mốc 120 giây trong runPhase00 chỉ áp dụng chẩn đoán. Pipeline dùng deadline theo timeout scheduler gửi qua RPC.
- Growth mặc định 300 giây như Research và Leader. Giữ Designer, Mockup và QA & Security 600, Developer 900. Migration nâng Growth 120 lên 300. Giữ nguyên task và project. Owner chọn Chạy lại cho Research cũ. Nếu bước 2 đã hết lượt thứ tư ở timed_out/deadline 120 giây khi nâng cấp, chỉ cấp thêm một lượt thủ công, lưu Job ID cũ và chặn lặp.
- Local PASS với CGO_ENABLED=1 go test -tags libsqlite3 ./internal/... . và go test -race -tags libsqlite3 ./internal/agentruntime ./internal/storage, cross-build Worker linux/amd64, npm ci --no-audit --no-fund và npm run build. Chrome Playwright qua node /tmp/xom-revision-browser.6jvc37/research.cjs PASS trên app Go, SQLite fixture nâng từ v10, ba kích thước 1440×960, 834×1112, 390×844. Đã lưu Growth bằng bàn phím, kiểm tra đồng hồ, bấm Chạy lại và xác nhận cùng project, cùng task, lượt 5 queued với 300 giây. Worker giả lập kiểm tra dispatch đúng một lần.
- Docker Desktop PASS với go test -tags libsqlite3 ./... trong Linux gồm test native mô phỏng giây 121, kiểm tra deadline và cancel. Compose config cơ sở và overlay VPS với GID thử 1999, docker compose build app và health SQLite amd64 PASS. bash -n scripts/deploy-workspace-vps.sh và mô phỏng chặn runtime/watchdog override PASS.
- VPS PENDING cho triển khai và chạy lại Research với Codex thật theo [runbook](docs/DEVELOPER_WORKSPACE_VPS.md). Chỉ dùng quyền giám sát.

## Hotfix SQLite v11 → v13 sau e75cde5

- VPS theo báo cáo Owner, app đã dừng tại migration 012 với lỗi disk I/O error: permission denied. Alias giám sát không có quyền Docker. Chưa thay đổi app hoặc dữ liệu VPS.
- Docker Desktop linux/amd64 PASS tái hiện đúng lỗi trên database WAL v11 khoảng 14 MiB với /data writable, UID/GID 1000 và rootfs chỉ đọc. Cùng image và volume chạy được khi thêm tmpfs /tmp 64 MiB mode 0700 uid/gid 1000 nosuid,nodev,noexec và SQLITE_TMPDIR=/tmp. Giữ cap_drop ALL, no-new-privileges, RAM 256 MiB và PID 64. Không sửa SQL hoặc quyền database.
- Local PASS với docker compose config --quiet, XOM_WORKER_RPC_GID=1999 docker compose -f compose.yaml -f compose.vps.yaml config --quiet, docker compose build app, bash -n scripts/recover-sqlite-vps.sh và python3 scripts/tests/sqlite-recovery.py. Overlay thử dùng thư mục RPC trống, cổng loopback ngẫu nhiên và dữ liệu giả. Script sao lưu v11 từ container đã dừng, dùng lại image và volume, health SQLite đạt, schema v13, integrity_check ok, foreign_key_check trống. So sánh Owner, project, 257 task, sự kiện, source, artifact và quyết định duyệt với bản gốc đạt.
- VPS PASS cho phục hồi app theo log Owner cung cấp sau khi chạy `bash scripts/recover-sqlite-vps.sh` theo [runbook](docs/DEVELOPER_WORKSPACE_VPS.md). Script đã sao lưu `/data`, tái tạo container app trên volume gốc `xom-agent-phase00_app-data` và xác nhận SQLite khả dụng. Kiểm tra dự án, task và artifact cũ trong UI vẫn PENDING.

## Product Review Studio

- Mở toàn màn hình hoặc tab review trong phiên Owner. Studio gửi thao tác vào Firefox qua API xác thực, hỗ trợ zoom, tệp, ảnh góp ý và đối chiếu hai build bằng ảnh chụp lần lượt. Giới hạn rảnh 120 giây, tối đa 15 phút, cảnh báo 20 giây trước khi đóng. Giữ khóa thực thi chung, runner offline và các giới hạn tài nguyên hiện có.
- Docker Desktop linux/amd64 PASS cho `go test -tags libsqlite3 ./...`, kiểm tra Compose cơ sở và overlay VPS với GID thử, `docker compose build app` gồm npm ci, TypeScript và Vite, build image Firefox và health SQLite. npm ci trực tiếp trên Windows bị lỗi DNS trong sandbox.
- Ubuntu WSL và Docker Desktop PASS với `python3 scripts/tests/project-runner.py`. Firefox xác nhận nhập tiếng Việt, kéo thanh trượt, cuộn trực tiếp, upload tệp văn bản và tải về đúng tên/nội dung. Fixture ảnh và Go/SQLite cũng đạt. Lượt đầu chạy cùng các build khác chạm timeout 90 giây khi compile Go. Chạy lại đã đạt.
- Playwright trong trình duyệt Codex PASS cho fullscreen ở 1440×960, 834×1112 và 390×844, layout tab review ẩn sidebar, zoom 100% của khung 390×844, ảnh chụp đúng hai commit và lưu ảnh góp ý cùng yêu cầu sửa trong SQLite fixture. Firefox chạy thật qua socket fixture cục bộ. Đã thấy cảnh báo và phiên tự đóng sau khi rảnh 120 giây. API preview trả 401 khi thiếu phiên Owner.
- VPS PENDING cho nghiệm thu trên dự án thật, giới hạn 15 phút và nhả hàng đợi sau khi đóng preview. [Runbook VPS](docs/DEVELOPER_WORKSPACE_VPS.md).
