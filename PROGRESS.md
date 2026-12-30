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

## Phase 01 — IN PROGRESS

Foundation giữ cùng app shell và SQLite WAL. Phạm vi checkpoint gồm SQLite migrations, bootstrap và xác thực Owner, quản lý phiên, CSRF và audit xác thực. Queue, workflow và thực thi Agent thuộc các mốc tiếp theo.

- Migration v1 nâng database Phase 00 và tạo schema Owner, bootstrap code, session, giới hạn đăng nhập và auth audit.
- Initial Setup và Login nối Go API. Lấy mã bootstrap có hạn dùng qua CLI trong container app. Logout thu hồi phiên hiện tại. Activity & Audit Logs đọc metadata xác thực qua API có kiểm tra phiên.
- Local PASS: `CGO_ENABLED=1 go test -tags libsqlite3 ./...`, `npm ci`, `npm run build`, kiểm tra Compose cơ sở và overlay VPS, build image app. Go tests bao phủ nâng database cũ, chạy lại migration, bootstrap đồng thời, hạn phiên, CSRF, khóa đăng nhập và thu hồi phiên.
- Playwright trên Edge/Docker Desktop đã kiểm tra bootstrap, cookie bảo mật, login/logout, audit riêng tư, dữ liệu và phiên sau restart. 23 route workspace không cuộn ngang toàn trang tại 1440×960, 834×1112 và 390×844. Login và Initial Setup nghiệm thu theo trạng thái phiên.
- Nghiệm thu Phase 01 trên VPS còn PENDING. Audit journal của worker thuộc checklist Phase 00 riêng.
