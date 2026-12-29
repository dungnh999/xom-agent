# xóm Agent V1

## Nguồn yêu cầu

- Đọc [Master Prompt](docs/MASTER_PROMPT.md), [Roadmap](ROADMAP.md) và [Progress](PROGRESS.md) trước khi sửa.
- Dùng [UI handoff](docs/design/CODEX_UI_HANDOFF.md), [Design Spec](docs/design/DESIGN_SPEC.md), HTML trong `docs/design/prototype/` và bốn board trong `docs/design/references/` làm chuẩn giao diện. Giữ 25 route, gồm Login và Initial Setup riêng, cùng bố cục, token và breakpoint đã duyệt.
- Giữ source đã hoạt động. Entry point hiện tại là `frontend/`, `backend/`, `runtime/`, `Dockerfile` và `compose.yaml`. Mở rộng cấu trúc modular monolith theo tính năng khi cần.

## Phạm vi triển khai

- Synology DS220+, DSM 7.4.1, Linux amd64, 2 cores, RAM 10 GB. Đường dẫn triển khai là `/volume1/docker/xom-agent`. Dùng Docker Compose và truy cập riêng qua LAN hoặc Tailscale.
- Stack V1 gồm React, TypeScript, Vite, Tailwind CSS, shadcn/ui, Lucide, Go, SQLite WAL, SSE, xterm.js, Git và Codex CLI. Giữ hệ thống gọn và chạy trên NAS.
- Dùng API thật cho trạng thái nghiệp vụ. Khi thiếu dữ liệu, hiển thị trống, đang tải, lỗi, offline hoặc chưa hỗ trợ. Tiếng Việt và English, bàn phím, focus rõ và các chế độ Dark, Light, System thuộc phạm vi V1.
- Mặc định runtime V1 chạy một agent, tối đa hai agent cấu hình được, 4 GB RAM, ba lần thử lại và tự khởi động lại. Mục tiêu 1.5 cores chỉ áp dụng trên nền tảng hỗ trợ CPU quota. Compose trên DSM giữ giới hạn 2 GB RAM riêng cho mỗi Codex smoke và chạy từng lượt tuần tự.

## Ranh giới thực thi

- [Bài thử NAS](docs/PHASE_00_NAS.md) kiểm tra sandbox trước đăng nhập. Nếu thất bại, dừng các tác vụ phụ thuộc runtime, ghi lỗi và chỉ tiếp tục Foundation độc lập. Phase 00 chỉ PASS với bằng chứng trên DSM.
- Agent chạy non-root, không privileged, không mount Docker socket hoặc toàn bộ filesystem NAS. Giới hạn truy cập project theo workspace được cấp. Go truyền đối số trực tiếp khi chạy CLI. Bảo vệ đường dẫn và che secret trước khi lưu hoặc trả log.
- Dùng tối đa hai tài khoản ChatGPT được Owner cho phép, mỗi tài khoản một `CODEX_HOME`. Dừng task và thông báo khi hết hạn mức. Giữ paid API fallback tắt và yêu cầu Owner duyệt kế hoạch, thiết kế và release trước khi thực hiện bước tương ứng.
- Bảo vệ ứng dụng bằng single-owner auth, secure session cookies và CSRF trước khi mở truy cập theo phạm vi cho phép. Preview chỉ phục vụ trong mạng được phép. Giữ CLI và credential ngoài giao diện công khai.

## Kiểm chứng

- Kiểm tra config bằng `docker compose --profile phase00 config --quiet`. Build frontend bằng `npm ci` và `npm run build` trong `frontend/` khi sửa Web. Build app bằng `docker compose build app` khi sửa Go hoặc Compose.
- Khi sửa UI, kiểm tra browser ở 1440×960, 834×1112 và 390×844. Đối chiếu với board và prototype. Kiểm tra điều hướng, bàn phím và vùng cuộn độc lập của bảng hoặc Kanban.
- Sau mỗi checkpoint, ghi lệnh, môi trường, kết quả PASS/FAIL/PENDING và điều kiện tiếp theo trong `PROGRESS.md`. Giữ kết quả Docker Desktop và DSM tách biệt.
