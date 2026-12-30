# Roadmap xóm Agent V1

[Master Prompt](docs/MASTER_PROMPT.md) xác định phạm vi V1. [Progress](PROGRESS.md) ghi bằng chứng của từng checkpoint.

MVP dùng một tài khoản ChatGPT, một worker thực thi và sáu vai trò Agent. Worker 02 giữ trong kiến trúc để mở rộng.

| Phase | Trạng thái | Kết quả cần đạt |
| --- | --- | --- |
| 00 — Technical Validation | Đủ điều kiện cho MVP một worker | Worker 01 đạt login, smoke, resume, timeout và hủy trên VPS. Sandbox của cả hai worker đã đạt. Xác thực worker 02, kiểm tra journal audit và số đo tác vụ thực tế còn PENDING. |
| 01 — Foundation | IN PROGRESS | Giữ shell 25 route, Go/SQLite WAL và Compose hiện có. Bổ sung migrations, single-owner auth, session/CSRF và setup thật. |
| 02 — Agent Runtime | PENDING | Process manager Go, một AI account và một worker cho MVP, sáu vai trò và instruction Markdown, queue persistent, SSE, parse events, giới hạn và thu hồi tiến trình. Giữ khả năng mở rộng worker 02. |
| 03 — Workflow | PENDING | Ba loại dự án, task dependencies, priority, retry, pause/resume, khôi phục sau restart, approval plan/design/release và tối đa ba vòng sửa mặc định. |
| 04 — Full UI | PENDING | Hoàn thiện 25 layout theo thiết kế, nối API thật, tiếng Việt/English, trạng thái đầy đủ, tìm dự án/task và kiểm thử responsive. |
| 05 — Developer Workspace | PENDING | Cách ly source/docs/artifacts/logs/previews theo project, file/source viewer, Git diff/history/checkpoint, xterm.js và preview an toàn. |
| 06 — Production Hardening | PENDING | Security, audit, giới hạn tài nguyên đo được, backup/restore, unit/integration/E2E và kiểm tra đường dẫn, log, quyền. |
| 07 — Deployment | PENDING | Production image, Compose, health checks và hướng dẫn triển khai tại `/opt/xom-agent` trên Ubuntu VPS. |
| 08 — Real Product Validation | PENDING | Một Micro SaaS nhỏ đi từ yêu cầu đến release approval qua workflow thật. |

## Điều kiện chuyển tiếp

1. Tiếp tục Phase 01 trên bằng chứng Phase 00 của worker 01. Chỉ mở rộng sang worker 02 sau khi nghiệm thu phiên ChatGPT riêng của worker đó theo [runbook VPS](docs/PHASE_00_VPS.md).
2. Kiểm thử Owner Authentication, migrations và core system trên VPS trước khi chốt Phase 01. Thu bổ sung journal audit và số đo trong tác vụ thực tế ở các lượt nghiệm thu runtime.
3. Giữ các thư mục đang build được như hiện tại. Khi thêm package mới, dùng ranh giới chức năng trong Master Prompt. `compose.yaml` tiếp tục là file Compose đang sử dụng.
