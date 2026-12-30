# Roadmap xóm Agent V1

[Master Prompt](docs/MASTER_PROMPT.md) xác định phạm vi V1. [Progress](PROGRESS.md) ghi bằng chứng của từng checkpoint.

MVP mặc định dùng một tài khoản ChatGPT và sáu vai trò Agent. Owner có thể bật Worker 02 và phân công tài khoản cho task mới. Tổng concurrency vẫn là một.

| Phase | Trạng thái | Kết quả cần đạt |
| --- | --- | --- |
| 00 — Technical Validation | Đủ điều kiện cho MVP một worker | Worker 01 đạt login, smoke, resume, timeout và hủy trên VPS. Sandbox của cả hai worker đã đạt. Xác thực worker 02, kiểm tra journal audit và số đo tác vụ thực tế còn PENDING. |
| 01 — Foundation | PASS | Owner xác nhận setup, login và persistence trên VPS commit `9adb5c5`. Migration, CSRF và logout có kiểm thử local. |
| 02 — Agent Runtime | MVP thực thi PASS · SSE reconnect PENDING | VPS đã xác nhận thực thi Codex, hiển thị kết quả, hàng đợi tuần tự, hủy, phục hồi sau restart, journal và CPU/RAM. Live Logs hiển thị sự kiện. Còn xác minh tự nối lại khi mất kết nối. |
| 03 — Workflow | IN PROGRESS | VPS xác nhận Pipeline qua duyệt PRD đến hoàn tất đề xuất thiết kế. Mockup responsive và cổng duyệt thiết kế đã kiểm thử local, chờ nghiệm thu VPS. Tiếp theo chuyển thiết kế đã duyệt cho Developer. Các mốc còn lại gồm duyệt release, priority, pause/resume, phân công lại và tối đa ba vòng sửa QA mặc định. |
| Account Manager & Quota Recovery | Local PASS · VPS PENDING | Ưu tiên trước Developer Workspace. Hai tài khoản native, phân công task, lưu trạng thái quota qua restart, Owner resume cùng tài khoản và failover do Owner khởi tạo sau khi xác nhận lỗi hạ tầng. Tự resume theo reset cần nguồn xác nhận chính thức được nghiệm thu. |
| 04 — Full UI | PENDING | Hoàn thiện 25 layout theo thiết kế, nối API thật, tiếng Việt/English, trạng thái đầy đủ, tìm dự án/task và kiểm thử responsive. |
| 05 — Developer Workspace | PENDING | Cách ly source/docs/artifacts/logs/previews theo project, file/source viewer, Git diff/history/checkpoint, xterm.js và preview an toàn. |
| 06 — Production Hardening | PENDING | Security, audit, giới hạn tài nguyên đo được, backup/restore, unit/integration/E2E và kiểm tra đường dẫn, log, quyền. |
| 07 — Deployment | PENDING | Production image, Compose, health checks và hướng dẫn triển khai tại `/opt/xom-agent` trên Ubuntu VPS. |
| 08 — Real Product Validation | PENDING | Một Micro SaaS nhỏ đi từ yêu cầu đến release approval qua workflow thật. |

## Điều kiện chuyển tiếp

1. Worker 01 là tài khoản mặc định. Chỉ kích hoạt Worker 02 sau khi nghiệm thu sandbox và phiên ChatGPT riêng theo [runbook Account Manager](docs/ACCOUNT_RECOVERY_VPS.md).
2. Tiếp tục vòng đời dự án ở Phase 03 trên luồng thực thi đã nghiệm thu. Giữ SSE tự nối lại ở trạng thái PENDING cho đến khi có bằng chứng riêng trên VPS.
3. Giữ các thư mục đang build được như hiện tại. Khi thêm package mới, dùng ranh giới chức năng trong Master Prompt. `compose.yaml` tiếp tục là file Compose đang sử dụng.
