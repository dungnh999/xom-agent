# Designer Revision Workflow trên VPS

## Cập nhật app và Worker

Từ migration v11, dùng [runbook Developer Workspace Advanced](DEVELOPER_WORKSPACE_VPS.md) để cài cả runner. Lệnh cũ bên dưới gọi cùng script cập nhật.

Dùng cho VPS Ubuntu 24.04 amd64 đã chạy MVP tại `/opt/xom-agent`. Trong Live Logs và Task Board, chờ hết task đang chạy và hàng đợi trống. Kiểm tra dung lượng cho bản sao toàn bộ volume app. Dùng tài khoản triển khai có Docker, Git và sudo.

```bash
cd /opt/xom-agent
docker compose ls -a
df -h "$HOME" /opt/xom-agent
```

Tên Compose project mặc định là `xom-agent-phase00`. Nếu khác, đặt `export XOM_COMPOSE_PROJECT=tên-project-hiện-hữu` trước khi chạy. Dùng đúng biến `XOM_PORT` và `XOM_BIND_IP` của cài đặt hiện tại nếu đã tùy chỉnh. Health check mặc định gọi loopback cổng 8080.

```bash
(
  set -eu
  cd /opt/xom-agent
  test "$(git branch --show-current)" = main
  test -z "$(git status --porcelain)"
  git fetch origin main
  git merge --ff-only origin/main
  test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"
  bash scripts/deploy-designer-revision-vps.sh
)
```

[Script cập nhật](../scripts/deploy-designer-revision-vps.sh) kiểm tra cả hai cấu hình Compose và container cũ, build app rồi dừng app để sao lưu `/data` vào `$HOME/xom-agent-pre-v11.XXXXXXXX/data.tar`. Giữ bản sao riêng tư tại VPS vì có dữ liệu Owner, ảnh và workspace. Script dừng socket trước service, chạy `scripts/setup-vps.sh` để build và cài binary native amd64, sau đó kiểm tra sandbox 01 và 02 tuần tự. Worker 02 vẫn theo cấu hình tài khoản của Owner. App mở lại volume cũ, tự nâng SQLite lên v11 và giữ các quyết định duyệt trước đó.

Cần hai kết quả sandbox `passed/ok` và health `{"sqlite":"available"}`. Nếu sandbox lỗi, script dừng trước khi bật app. Ghi account, job ID, code và thời điểm. Xử lý theo [Phase 00](PHASE_00_VPS.md) và chạy lại khối cập nhật. Nếu health lỗi, kiểm tra log app, project và volume trước khi tiếp tục. Khi cần quay về bản trước, dùng app và Worker cùng bản cũ với bản sao dữ liệu trước nâng cấp trong volume phục hồi riêng. Giữ volume hiện hành để đối soát các thay đổi sau nâng cấp.

## Nghiệm thu bằng Codex thật

1. Sau khi cả hai sandbox đạt, mở **AI Accounts → Account 01 → Kiểm tra**. Xác nhận phiên ChatGPT và quota sẵn sàng. Nếu cần đăng nhập lại, dùng terminal riêng theo [Phase 00](PHASE_00_VPS.md). Gán dự án thử cho Worker 01. Mở dự án **Build from Idea** đã duyệt PRD và có đề xuất Designer. Trong **Pipeline → Xem mockup thiết kế**, tạo bản đầu nếu cần. Ghi số phiên bản, CTA và màu hiện có.
2. Chuẩn bị ảnh PNG/JPEG có một nút với nhãn riêng dễ nhận biết và màu khác bản đầu, thuộc một trong các màu indigo, teal, blue, amber. Chỉ đặt nhãn mới trong ảnh. Dùng tối đa 2 ảnh, mỗi ảnh tối đa 320 KiB, mỗi chiều tối đa 2048 px. Chọn **Yêu cầu chỉnh sửa mockup**, đính kèm ảnh và gửi góp ý sau.

   > Đổi CTA thành đúng chữ trên nút trong ảnh tham khảo, dùng màu nút trong ảnh làm accent. Giữ nguyên tiêu đề và các hàng trong bảng so sánh. Kiểm tra bố cục trên Desktop, Tablet và Mobile.

3. Trong **Live Logs**, đối chiếu task Designer với Worker 01. Khi đang chờ hoặc đang chạy, xác nhận bản gốc vẫn xem được, nút duyệt bị khóa và Developer chưa thể bắt đầu. Mở **Lịch sử thiết kế** để xem góp ý, ảnh và task. Khi hoàn tất, kiểm tra bản mới có đúng nhãn chỉ xuất hiện trong ảnh, màu tương ứng và nội dung cần giữ. Nếu ảnh bị bỏ qua, ghi FAIL cho bài thử ảnh dù task báo Hoàn tất.
4. Dùng **So sánh với** ở 1440×960, 834×1112 và 390×844. Đổi thiết bị bằng bàn phím, kiểm tra hai bản và cuộn bảng riêng. Xem lại bản cũ, chọn **Chọn phiên bản …**, rồi duyệt đúng số bản đó. Mở Workspace ở tab thứ hai, giữ nút **Bắt đầu triển khai** để kiểm tra cổng duyệt.
5. Trở lại Preview, chọn phiên bản khác hoặc gửi yêu cầu sửa sau duyệt. Kiểm tra lịch sử ghi hủy hiệu lực duyệt. Workspace phải mất nút bắt đầu sau khi cập nhật. Nếu tab cũ gửi yêu cầu với ID cũ, API phải trả 409 và không tạo task. Task Developer đang chạy cần hoàn tất hoặc được Owner hủy trước khi đổi bản. Task đang chờ hoặc tạm dừng của vòng cũ sẽ bị hủy.
6. Duyệt bản có CTA mới, chọn **Mở Developer Workspace → Bắt đầu triển khai**. Đối chiếu mockup trong mô tả task Developer với bản vừa duyệt. Kiểm tra CTA, Git và preview theo [runbook Workspace](DEVELOPER_WORKSPACE_VPS.md). Khi hàng đợi rảnh, restart app theo lệnh dưới đây, rồi kiểm tra lại phiên bản, ảnh, lịch sử, quyết định và checkpoint.
7. Khi có `usage_limited` thật, dừng và ghi task ID, account, lượt chạy. Theo [runbook quota](ACCOUNT_RECOVERY_VPS.md) để xác nhận phục hồi. Kiểm tra cùng task, cùng Worker, lượt mới giữ góp ý và ảnh, chỉ thêm một phiên bản khi thành công. Ghi PENDING nếu chưa gặp giới hạn thật.

```bash
cd /opt/xom-agent
docker compose -p "${XOM_COMPOSE_PROJECT:-xom-agent-phase00}" --env-file /etc/xom-agent/compose.env \
  -f compose.yaml -f compose.vps.yaml restart app
curl -fsS --retry 8 --retry-delay 2 --retry-all-errors "http://${XOM_BIND_IP:-127.0.0.1}:${XOM_PORT:-8080}/api/health"
git rev-parse --short HEAD
sudo journalctl -u xom-agent-worker@01.service --since '1 hour ago' --no-pager |
  grep -F 'worker audit' | tail -n 40
```

Ghi PASS/FAIL/PENDING theo từng mục trong `PROGRESS.md` cùng SHA, thời điểm, thiết bị, số bản, job ID, account và mã kết quả. Journal cần có cặp `started` và `finished` theo job, chỉ gồm metadata. Giữ prompt, ảnh, source, cookie và credential trong môi trường riêng.
