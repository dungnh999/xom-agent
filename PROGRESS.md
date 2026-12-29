# Progress xóm Agent V1

## Phase 00 — PARTIAL / NAS VALIDATION PENDING

Checkpoint 29/12/2026. Mục tiêu nghiệm thu là Synology DS220+ RAM 10 GB, DSM 7.4.1. Kết quả local dưới đây đến từ Docker Desktop; chưa có lượt chạy trên DSM.

| Hạng mục | Docker Desktop / local | Synology DS220+ |
| --- | --- | --- |
| Build image Codex CLI 0.180.0, khởi động Linux x64 UID 1000 | PASS | PENDING |
| Hai named volume `CODEX_HOME` riêng | PASS về cấu hình và khởi động trên volume mới | PENDING kiểm tra phiên đăng nhập độc lập |
| Sandbox read-only | FAIL · Bubblewrap không tạo được namespace, exit 1 | PENDING · bước kiểm tra đầu tiên |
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
- `GET http://127.0.0.1:18080/api/health` trả `{"sqlite":"available"}` khi kiểm tra lại local.
- Checkpoint browser trước đó kiểm tra 25 route, theme, tìm màn hình, Kanban/Danh sách, menu mobile, không cuộn ngang cả trang và live health. Ảnh Dashboard ba viewport và ảnh HTML đối chiếu có trong `test-results/` của workspace local.
- Lệnh đồng bộ source, thu kết quả DSM và điều kiện dừng có trong [runbook NAS](docs/PHASE_00_NAS.md).

### Blocker

Bubblewrap thất bại trên Docker Desktop. Tương thích DSM chưa xác định. Nếu kiểm tra trên DS220+ cũng FAIL, dừng Phase 00 ở sandbox, ghi kernel, phiên bản Docker/Compose, lỗi và exit code. Giữ Phase 02 bị chặn cho đến khi có phương án cách ly được đánh giá và kiểm thử trên NAS.

## Phase 01 — IN PROGRESS

| Đã có | Còn thiếu |
| --- | --- |
| `frontend/` với React/Vite, Tailwind/shadcn và 25 route shell | Layout nghiệp vụ đầy đủ, dữ liệu thật, bản dịch English và tìm dự án/task |
| `backend/main.go` mở SQLite WAL và phục vụ health | Migrations versioned, schema nghiệp vụ và API ngoài health |
| `Dockerfile`, `compose.yaml` và `.env.example` cho app loopback | Owner setup/login, session/CSRF và triển khai production |
| Build chạy được trong workspace hiện tại | Workspace chưa có metadata Git; tích hợp Git cho project thuộc Phase 05 |

Foundation có thể tiếp tục với migrations và xác thực Owner trong khi chờ DSM. Queue, SSE, AI accounts có xác thực, task execution và số liệu runtime thuộc Phase 02 trở đi.
