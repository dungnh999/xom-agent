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

## Phase 02 — MVP runtime đã kiểm thử local, chờ VPS

- Worker 01 nhận task văn bản qua Unix RPC, dùng Codex native, một tài khoản ChatGPT và sandbox read-only. Sáu vai trò có instruction mặc định và sửa được. Task Board lưu hàng đợi SQLite v2, từng lượt có ID để đối soát sau restart, mỗi lúc một job. Owner có thể hủy và chạy lại task. Hết quota hoặc thiếu xác thực sẽ tạm dừng hàng đợi.
- Live Logs phát metadata qua SSE và hỗ trợ nối tiếp bằng Last-Event-ID. Task Detail hiển thị kết quả. AI Accounts hiển thị trạng thái đăng nhập do worker kiểm tra. Task thao tác source và project workspace thuộc Phase 05.
- Local PASS: toàn bộ Go tests với SQLite, npm ci/build, build image app và binary worker amd64, Compose cơ sở và overlay, kiểm tra AppArmor fixture và cú pháp runbook. Go tests bao phủ migration giữ Owner/session, chặn ghi cross-origin, SSE replay, mất phản hồi RPC, restart, quota và khóa khi hủy.
- Playwright PASS trên Docker Desktop với Unix RPC fixture: Owner setup, sáu Agent, lưu instruction, submit/run, kết quả, SSE, restart app và cancellation. 23 route workspace ở 1440×960, 834×1112 và 390×844 đều đạt kiểm tra viewport. Fixture không gọi model thật.
- Chưa chạy bản Phase 02 qua Nginx/Cloudflare Access và Codex có xác thực trên VPS. Cần kiểm tra kết quả JSONL từ model, SSE qua proxy, queue/restart/cancel với worker native, journal và CPU/RAM trong task đại diện. [Runbook Phase 02](docs/PHASE_02_VPS.md).
