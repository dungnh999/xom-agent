# Developer Workspace MVP trên VPS

## Triển khai

Chạy khối [cập nhật app và hai Worker cho Designer Revision](DESIGNER_REVISION_VPS.md#cập-nhật-app-và-worker) khi không có task đang chạy. Giữ nguyên Compose project và volume SQLite. Workspace dùng migration v9. Migration v10 bổ sung lịch sử thiết kế và cổng duyệt theo phiên bản. Lượt sandbox của mỗi Worker kiểm tra thêm trình ghi HTML tĩnh chạy dưới `workspace-write`. Nếu sandbox FAIL, dừng trước khi tạo task.

## Nghiệm thu một dự án thật

1. Dùng dự án **Build from Idea** đã duyệt PRD. Trong **Preview**, tạo hoặc mở Designer Mockup rồi duyệt đúng bản cần dùng. Mở **Developer Workspace → Bắt đầu triển khai** một lần.
2. Trong Pipeline, xác nhận **Triển khai trang tĩnh** chạy trước **Hoàn thiện và build preview**. Giữ tổng concurrency 1 và đối chiếu Worker theo tài khoản được phân công. Nếu Worker bị giới hạn quota, xử lý trong AI Accounts theo [runbook quota](ACCOUNT_RECOVERY_VPS.md). Source của checkpoint đã hoàn tất vẫn mở được.
3. Khi bản build cuối hoàn tất, mở **Files → Source** để xem `index.html` và CSS. Mở **Git** để kiểm tra SHA, diff và phiên bản trong danh sách. **Artifact** và **Build Logs** hiển thị ID lượt build và kết quả kiểm tra source tĩnh.
4. Mở **Product Preview** trong trình duyệt Codex. Kiểm tra Desktop, Tablet và Điện thoại. Mở cùng mục từ dự án khác và xác nhận danh sách phiên bản chỉ chứa artifact của dự án đó. Với kiểm tra phục hồi, restart riêng app rồi mở lại đúng SHA.
5. Chọn **Yêu cầu chỉnh sửa** nếu cần tạo một checkpoint kế tiếp, hoặc **Duyệt bản build** để lưu ID chính xác cho bước bàn giao QA. Ghi SHA và trạng thái vào tiến độ. Không đăng các nội dung PRD, source riêng hoặc cookie phiên lên chat.

## Phạm vi thực thi

- Native Codex nhận nguyên văn yêu cầu, PRD, đề xuất design system và dữ liệu mockup đã duyệt, cộng source của checkpoint trước trong bước phụ thuộc. Chỉ chấp nhận một bundle dữ liệu gồm `index.html`, CSS và JS tùy chọn, tối đa 28 KiB. Vòng sinh nội dung dùng sandbox read-only, vô hiệu shell, unified exec, web search và subagents. Worker chạy trình ghi cố định trong một thư mục mới với `workspace-write` và tắt network của sandbox. Build kiểm tra dữ liệu và đọc lại tệp đã ghi. Không có lệnh build từ repository, lifecycle script hoặc cài dependency.
- Checkpoint đã qua kiểm tra được lưu theo project trong volume app tại `/data/workspaces/<project-id>/`, gồm `source/`, `docs/`, `artifacts/`, `logs/`, `previews/` và Git cục bộ. SQLite lưu liên kết task, phiên bản và quyết định duyệt. Phần chưa hoàn tất của một run bị ngắt không trở thành checkpoint.
- Preview dùng HTML/CSS đã lọc của bản build, qua API Owner, trong iframe sandbox với origin riêng. JavaScript lưu để xem source. Preview không chạy JS, gửi form, tải tài nguyên ngoài hoặc mở link affiliate. Không có URL preview công khai, Git remote, push hoặc bước deploy.
- Existing Project giữ URL repository để chuẩn bị luồng import. Fetch/clone có Owner duyệt và luồng QA thực thi là các bước tiếp theo. Trạng thái **Sẵn sàng bàn giao QA** chỉ xác nhận artifact đã được Owner duyệt.
