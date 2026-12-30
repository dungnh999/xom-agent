# Roadmap xóm Agent V1

[Master Prompt](docs/MASTER_PROMPT.md) xác định phạm vi V1. [Progress](PROGRESS.md) ghi bằng chứng của từng checkpoint.

| Phase | Trạng thái | Kết quả cần đạt |
| --- | --- | --- |
| 00 — Technical Validation | PARTIAL / VPS VALIDATION PENDING | Hai worker Codex native trên Ubuntu VPS, sandbox, hai phiên ChatGPT riêng, JSONL, workspace, timeout, hủy, resume nếu hỗ trợ và số đo tài nguyên. |
| 01 — Foundation | IN PROGRESS | Giữ shell 25 route, Go/SQLite WAL và Compose hiện có. Bổ sung migrations, single-owner auth, session/CSRF và setup thật. |
| 02 — Agent Runtime | Chờ Phase 00 PASS | Process manager Go, hai AI accounts, sáu agent và instruction Markdown, queue persistent, SSE, parse events, giới hạn và thu hồi tiến trình. |
| 03 — Workflow | PENDING | Ba loại dự án, task dependencies, priority, retry, pause/resume, khôi phục sau restart, approval plan/design/release và tối đa ba vòng sửa mặc định. |
| 04 — Full UI | PENDING | Hoàn thiện 25 layout theo thiết kế, nối API thật, tiếng Việt/English, trạng thái đầy đủ, tìm dự án/task và kiểm thử responsive. |
| 05 — Developer Workspace | PENDING | Cách ly source/docs/artifacts/logs/previews theo project, file/source viewer, Git diff/history/checkpoint, xterm.js và preview an toàn. |
| 06 — Production Hardening | PENDING | Security, audit, giới hạn tài nguyên đo được, backup/restore, unit/integration/E2E và kiểm tra đường dẫn, log, quyền. |
| 07 — Deployment | PENDING | Production image, Compose, health checks và hướng dẫn triển khai tại `/opt/xom-agent` trên Ubuntu VPS. |
| 08 — Real Product Validation | PENDING | Một Micro SaaS nhỏ đi từ yêu cầu đến release approval qua workflow thật. |

## Điều kiện chuyển tiếp

1. Owner chạy [kiểm tra VPS](docs/PHASE_00_VPS.md). Sandbox FAIL chặn đăng nhập thử, smoke và Phase 02. Nếu sandbox PASS, nghiệm thu từng tài khoản riêng và thu bằng chứng cho các tiêu chí còn lại.
2. Phần Foundation độc lập giữ nguyên checkpoint. Công việc hiện tại tập trung nghiệm thu Phase 00.
3. Giữ các thư mục đang build được như hiện tại. Khi thêm package mới, dùng ranh giới chức năng trong Master Prompt. `compose.yaml` tiếp tục là file Compose đang sử dụng.
