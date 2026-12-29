# Progress xóm Agent V1

## Phase 00 — PARTIAL / NAS VALIDATION PENDING

Mục tiêu nghiệm thu là Synology DS220+ RAM 10 GB, DSM 7.4.1. Owner đã build image Codex trên DSM. Lượt thử đầu dừng ở bước tạo container do Docker từ chối CPU CFS quota.

| Hạng mục | Docker Desktop / local | Synology DS220+ |
| --- | --- | --- |
| Build image Codex CLI 0.180.0 | PASS | PASS · Owner xác nhận build thành công |
| Khởi động container Codex Linux x64 UID 1000 | PASS | BLOCKED ở lần thử đầu · Docker từ chối `NanoCPUs`. Chờ thử Compose đã sửa |
| Hai named volume `CODEX_HOME` riêng | PASS về cấu hình và khởi động trên volume mới | PENDING kiểm tra phiên đăng nhập độc lập |
| Sandbox read-only | FAIL · Bubblewrap không tạo được namespace, exit 1 | PENDING · lệnh sandbox chưa được thực thi |
| ChatGPT device login và status từng tài khoản | PENDING | PENDING · chỉ chạy khi sandbox PASS |
| `exec --json`, `turn.completed` và kết quả smoke | PENDING · đã xác nhận cờ CLI và có script kiểm tra kết quả | PENDING |
| Workspace read/write và cách ly project | PENDING · bài thử read-only gặp lỗi namespace | PENDING |
| Timeout, thu hồi tiến trình, resume và số đo CPU/RAM | PENDING · smoke đặt giới hạn chờ 120 giây; chưa có bằng chứng hành vi thực tế | PENDING |
| Go/SQLite WAL và `GET /api/health` | PASS · build và JSON `{"sqlite":"available"}` tại loopback 18080 | PENDING |
| App shell V1 và 25 route | PASS · Playwright/Edge ở 1440×960, 834×1112, 390×844 | PENDING |

### Lệnh và bằng chứng

- `docker compose --profile phase00 config --quiet` và `node --check runtime/phase00.mjs` đạt.
- `docker compose --env-file .env.example --profile phase00 config --quiet` đạt. Đã tạo thử gói NAS và kiểm tra 34 mục trong tar, cùng đối chiếu 25 route với Design Spec.
- Đã kiểm tra cú pháp chín khối shell trong runbook bằng `bash -n` và cú pháp fixture JavaScript. Bằng chứng thực thi các lệnh đó trên DSM còn PENDING.
- `docker compose -p xom-agent-phase00-check --profile phase00 run --rm --no-deps -T codex-01 sandbox` trả exit 1 khi kiểm tra lại local. Chưa thực hiện login hoặc smoke có xác thực.
- Đã đối chiếu Compose trước và sau sửa cho app và cả hai account. Thay đổi duy nhất trong cấu hình render là bỏ CPU quota. Docker Desktop tạo container kiểm thử với `NanoCpus=0`, `CpuQuota=0`, RAM 2 GB, PID limit 128 và các cơ chế bảo mật hiện có. Probe chạy đến Bubblewrap, trả exit 1 vì lỗi namespace local. Frontend build đạt sau khi cập nhật nhãn giới hạn RAM.
- `GET http://127.0.0.1:18080/api/health` trả `{"sqlite":"available"}` khi kiểm tra lại local.
- Checkpoint browser trước đó kiểm tra 25 route, theme, tìm màn hình, Kanban/Danh sách, menu mobile, không cuộn ngang cả trang và live health. Ảnh Dashboard ba viewport và ảnh HTML đối chiếu có trong `test-results/` của workspace local.
- Lệnh đồng bộ source, thu kết quả DSM và điều kiện dừng có trong [runbook NAS](docs/PHASE_00_NAS.md).

### Blocker

Lỗi DSM hiện tại xảy ra trước khi Codex chạy. Compose đã bỏ `cpus` cho cả app và Codex. RAM, PID limit và các cơ chế bảo mật vẫn giữ nguyên. Checklist tiếp tục chạy một agent mỗi lượt.

Chạy lại sandbox trên DSM với Compose mới. Nếu FAIL, ghi kernel, phiên bản Docker/Compose, lỗi và exit code rồi dừng trước bước đăng nhập. Lỗi namespace của Bubblewrap là kết quả riêng trên Docker Desktop. Phase 02 vẫn chờ nghiệm thu phase 00 trên NAS.

## Phase 01 — IN PROGRESS

| Đã có | Còn thiếu |
| --- | --- |
| `frontend/` với React/Vite, Tailwind/shadcn và 25 route shell | Layout nghiệp vụ đầy đủ, dữ liệu thật, bản dịch English và tìm dự án/task |
| `backend/main.go` mở SQLite WAL và phục vụ health | Migrations versioned, schema nghiệp vụ và API ngoài health |
| `Dockerfile`, `compose.yaml` và `.env.example` cho app loopback | Owner setup/login, session/CSRF và triển khai production |
| Build chạy được trong workspace hiện tại, repository có Git | Tích hợp Git cho workspace từng project thuộc Phase 05 |

Foundation có thể tiếp tục với migrations và xác thực Owner trong khi chờ DSM. Queue, SSE, AI accounts có xác thực, task execution và số liệu runtime thuộc Phase 02 trở đi.
