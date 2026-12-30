# xóm Agent

App shell dùng React, TypeScript, Tailwind CSS và shadcn/ui. Container app phục vụ giao diện và API kiểm tra SQLite từ Go. Codex CLI chạy native qua hai worker systemd trên VPS Ubuntu. Xem [triển khai và nghiệm thu Phase 00 trên VPS](docs/PHASE_00_VPS.md).

MVP Phase 02 dùng Worker 01 để xử lý task văn bản, với sáu vai trò, hàng đợi SQLite và Live Logs qua SSE. [Triển khai và nghiệm thu Phase 02 trên VPS](docs/PHASE_02_VPS.md).

```sh
docker compose up --build -d app
curl --fail http://127.0.0.1:8080/api/health
```

Mở [http://127.0.0.1:8080](http://127.0.0.1:8080) trên máy chạy Docker. Các màn hình chưa có API hiển thị trạng thái trống hoặc chưa khả dụng.

## Thiết lập Owner lần đầu

Sau khi cập nhật và khởi động app trên cùng volume SQLite, tạo mã thiết lập từ terminal có quyền quản trị Docker.

```sh
docker compose exec -T app /usr/local/bin/xom-agent owner setup-token
```

Trên VPS, dùng cùng dự án Compose và overlay như lúc khởi động app. Nếu đang dùng hàm `dc` trong runbook, chạy `dc exec -T app /usr/local/bin/xom-agent owner setup-token`. Mở ứng dụng qua localhost hoặc HTTPS và nhập mã vào màn hình Initial Setup. Với SSH tunnel, kết nối đến loopback của VPS và mở localhost trên máy cá nhân.

Mã có hiệu lực 30 phút, dùng một lần. Tạo mã mới sẽ thay mã cũ. Giữ mã trong terminal riêng. Sau khi đã thiết lập Owner, dùng màn hình Login để đăng nhập. Activity & Audit Logs hiển thị nhật ký xác thực của ứng dụng.

App áp dụng SQLite migrations trước khi nhận HTTP. Mật khẩu dùng Argon2id, phiên hết hạn sau 12 giờ và được truyền qua cookie `Secure`, `HttpOnly`, `SameSite=Strict`. Reverse proxy HTTPS cần giữ HTTP Host của trình duyệt để kiểm tra origin. [OWASP Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html), [Go CrossOriginProtection](https://pkg.go.dev/net/http#CrossOriginProtection).

## Full UI Kit v1.0

Prototype HTML/CSS/JS offline, thiết kế theo 4 ảnh đã duyệt của xóm Agent — Personal AI Software Factory.

## Xem giao diện ngay

- Mở `xom-agent-full-ui.html` bằng Chrome, Edge, Safari hoặc Firefox. Tất cả 25 layout dùng hash routing trong một file duy nhất, không cần CDN, internet hoặc server.
- Hoặc mở `docs/design/prototype/index.html` để xem các trang HTML riêng. Để localStorage chia sẻ nhất quán giữa các trang, nên dùng HTTP server local:

```bash
cd docs/design/prototype
python3 -m http.server 8080
```

Mở http://127.0.0.1:8080. Không public prototype ra Internet. Không nhập token/mật khẩu thật.

## Bàn giao cho Codex

Giải nén ZIP, copy toàn bộ thư mục `docs/design/` vào repository xom-agent.
- `references/`: 4 ảnh thiết kế gốc.
- `prototype/`: 25 layout riêng, index, CSS, JS, data mẫu.
- `DESIGN_SPEC.md`: design system, responsive và quy tắc chuyển sang React.
- `CODEX_UI_HANDOFF.md`: prompt gọn để Codex bám sát UI khi triển khai.

Tất cả trạng thái runtime là demo. Không chạy AI, không kết nối NAS, không có auth thật, không gọi API trả phí. Thao tác local sử dụng localStorage khi trình duyệt cho phép. Các bộ lọc runtime và số liệu thống kê/biểu đồ là mẫu; dự án mới chỉ lưu thông tin cơ bản, chưa có workflow thật. English là tùy chọn mẫu, nội dung chính vẫn tiếng Việt.

## Kiểm tra

Đã xác minh cú pháp JavaScript, cả 25 layout HTML, các đường dẫn route và asset, không trùng ID trong bản standalone. Chưa hoàn thành kiểm thử trực quan hoặc tương tác trên browser vì Chromium local thiếu binary và cloud browser không mở được localhost. Cần chạy browser QA trên máy của anh/Codex trước khi nghiệm thu pixel.

Những màn hình không được mô tả chi tiết trong ảnh gốc (ví dụ login, setup, backup, notifications, detail screens) được mở rộng theo cùng design system.

Lucide icon license: docs/design/prototype/assets/LUCIDE-LICENSE.txt.
