# xóm Agent V1

## Nguồn yêu cầu

- Đọc [Master Prompt](docs/MASTER_PROMPT.md), [Roadmap](ROADMAP.md) và [Progress](PROGRESS.md) trước khi sửa.
- Dùng [UI handoff](docs/design/CODEX_UI_HANDOFF.md), [Design Spec](docs/design/DESIGN_SPEC.md), HTML trong `docs/design/prototype/` và bốn board trong `docs/design/references/` làm chuẩn giao diện. Giữ 25 route, gồm Login và Initial Setup riêng, cùng bố cục, token và breakpoint đã duyệt.
- Giữ source đã hoạt động. Entry point hiện tại là `frontend/`, `backend/`, `runtime/`, `Dockerfile` và `compose.yaml`. Mở rộng cấu trúc modular monolith theo tính năng khi cần.

## Phạm vi triển khai

- Phase 00 nhắm đến VPS Ubuntu 24.04 LTS, amd64 KVM, 2 vCPU, RAM 4 GB và 2 GB swap. Source ở `/opt/xom-agent`. Docker Compose phục vụ React, Go và SQLite. Codex chạy native qua hai worker systemd.
- Stack V1 gồm React, TypeScript, Vite, Tailwind CSS, shadcn/ui, Lucide, Go, SQLite WAL, SSE, xterm.js, Git và Codex CLI. Giữ roadmap nghiệp vụ.
- Dùng API thật cho trạng thái nghiệp vụ. Khi thiếu dữ liệu, hiển thị trống, đang tải, lỗi, offline hoặc chưa hỗ trợ. Tiếng Việt và English, bàn phím, focus rõ và các chế độ Dark, Light, System thuộc phạm vi V1.
- Phase 00 giữ tổng concurrency là một. Hai worker có khóa chung và mỗi unit có giới hạn 2 GiB RAM. Mặc định và khả năng cấu hình runtime sản phẩm ở các phase sau theo Master Prompt, với ngân sách triển khai được kiểm tra trên VPS.

## Ranh giới thực thi

- [Bài thử VPS](docs/PHASE_00_VPS.md) kiểm tra sandbox trước đăng nhập. Nếu thất bại, dừng các tác vụ phụ thuộc runtime và ghi lỗi. Phase 00 chỉ PASS với bằng chứng trên VPS.
- Agent chạy non-root, không privileged, không SYS_ADMIN và không mount Docker socket. Giữ AppArmor và Seccomp. Phase 00 RPC dùng Unix socket với allowlist thao tác. Go truyền đối số cố định cho CLI và audit chỉ ghi metadata.
- Dùng tối đa hai tài khoản ChatGPT được Owner cho phép, mỗi tài khoản một `CODEX_HOME`. Dừng task và thông báo khi hết hạn mức. Giữ paid API fallback tắt và yêu cầu Owner duyệt kế hoạch, thiết kế và release trước khi thực hiện bước tương ứng.
- Bảo vệ ứng dụng bằng single-owner auth, secure session cookies và CSRF trước khi mở truy cập theo phạm vi cho phép. Preview chỉ phục vụ trong mạng được phép. Giữ CLI và credential ngoài giao diện công khai.

## Kiểm chứng

- Kiểm tra cả Compose cơ sở và overlay VPS theo runbook. Build frontend bằng `npm ci` và `npm run build` trong `frontend/` khi sửa Web. Build app bằng `docker compose build app` khi sửa Go hoặc Compose.
- Khi sửa UI, kiểm tra browser ở 1440×960, 834×1112 và 390×844. Đối chiếu với board và prototype. Kiểm tra điều hướng, bàn phím và vùng cuộn độc lập của bảng hoặc Kanban.
- Sau mỗi checkpoint, ghi lệnh, môi trường, kết quả PASS/FAIL/PENDING và điều kiện tiếp theo trong `PROGRESS.md`. Giữ kết quả local, Docker Desktop, DSM cũ và VPS tách biệt.
