# Roadmap xóm Agent V1

[Master Prompt](docs/MASTER_PROMPT.md) xác định phạm vi V1. [Progress](PROGRESS.md) ghi bằng chứng của từng checkpoint.

MVP mặc định dùng một tài khoản ChatGPT và sáu vai trò Agent. Owner có thể bật Worker 02 và phân công tài khoản cho task mới. Tổng concurrency vẫn là một.

| Phase | Trạng thái | Kết quả cần đạt |
| --- | --- | --- |
| 00 — Technical Validation | Đủ điều kiện cho MVP một worker | Worker 01 đạt login, smoke, resume, timeout và hủy trên VPS. Sandbox của cả hai worker đã đạt. Xác thực worker 02, kiểm tra journal audit và số đo tác vụ thực tế còn PENDING. |
| 01 — Foundation | PASS | Owner xác nhận setup, login và persistence trên VPS commit `9adb5c5`. Migration, CSRF và logout có kiểm thử local. |
| 02 — Agent Runtime | MVP thực thi PASS · SSE reconnect PENDING | VPS đã xác nhận thực thi Codex, hiển thị kết quả, hàng đợi tuần tự, hủy, phục hồi sau restart, journal và CPU/RAM. Live Logs hiển thị sự kiện. Còn xác minh tự nối lại khi mất kết nối. |
| 03 — Workflow | IN PROGRESS | VPS xác nhận Pipeline qua duyệt PRD đến hoàn tất đề xuất thiết kế. Owner xác nhận chỉnh sửa mockup hoạt động trên VPS. Kiểm tra ảnh tham khảo, duyệt lại và bàn giao Developer trên VPS còn PENDING. Các mốc còn lại gồm duyệt release, priority, pause/resume, phân công lại và tối đa ba vòng sửa QA mặc định. |
| Account Manager & Quota Recovery | Tạm chốt · Auto-resume VPS PENDING | Worker 01 đã hiển thị hai cửa sổ quota thật. Theo dõi phần đối chiếu tên gói và tự resume khi có bằng chứng VPS. |
| 04 — Full UI | PENDING | Hoàn thiện 25 layout theo thiết kế, nối API thật, tiếng Việt/English, trạng thái đầy đủ, tìm dự án/task và kiểm thử responsive. |
| 05 — Developer Workspace | Advanced · Local PASS theo phạm vi kiểm thử · VPS PENDING | Source nhiều file, Git cục bộ, rollback, import GitHub công khai theo SHA, revision kèm ảnh, build/test offline, Firefox và API theo phiên. Cần nghiệm thu [trên VPS](docs/DEVELOPER_WORKSPACE_VPS.md) với Worker thật, import GitHub, đo tải và quota. QA thực thi vẫn thuộc giai đoạn sau. |
| Product Review Studio | VPS PENDING | Toàn màn hình và tab Owner riêng, tương tác Firefox, zoom, truyền tệp, góp ý kèm ảnh và đối chiếu build. Nghiệm thu thời hạn phiên và hàng đợi theo [runbook VPS](docs/DEVELOPER_WORKSPACE_VPS.md). |
| 06 — Production Hardening | PENDING | Security, audit, giới hạn tài nguyên đo được, backup/restore, unit/integration/E2E và kiểm tra đường dẫn, log, quyền. |
| 07 — Deployment | PENDING | Production image, Compose, health checks và hướng dẫn triển khai tại `/opt/xom-agent` trên Ubuntu VPS. |
| 08 — Real Product Validation | PENDING | Một Micro SaaS nhỏ đi từ yêu cầu đến release approval qua workflow thật. |

## Điều kiện chuyển tiếp

1. Worker 01 là tài khoản mặc định. Chỉ kích hoạt Worker 02 sau khi nghiệm thu sandbox và phiên ChatGPT riêng theo [runbook Account Manager](docs/ACCOUNT_RECOVERY_VPS.md).
2. Tiếp tục vòng đời dự án ở Phase 03 trên luồng thực thi đã nghiệm thu. Giữ SSE tự nối lại ở trạng thái PENDING cho đến khi có bằng chứng riêng trên VPS.
3. Giữ các thư mục đang build được như hiện tại. Khi thêm package mới, dùng ranh giới chức năng trong Master Prompt. `compose.yaml` tiếp tục là file Compose đang sử dụng.
