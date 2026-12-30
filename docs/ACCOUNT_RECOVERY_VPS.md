# Account Manager và khôi phục quota trên VPS

Mặc định sáu Agent và task cũ vẫn thuộc Worker 01. Worker 02 ở trạng thái Disabled cho đến khi Owner cho phép. Quyền gán dự án ưu tiên hơn tài khoản mặc định của Agent và chỉ áp dụng khi tạo task. Mỗi lượt được lưu tài khoản trong SQLite. Worker chạy dưới Linux user, socket, `CODEX_HOME` và thư mục riêng. Khóa chung của Worker và hàng đợi SQLite giữ concurrency ở 1.

## Cập nhật

Chọn lúc Live Logs không có task đang chạy. Giữ nguyên Compose project, volume và credential. Khối lệnh kiểm tra sandbox cả hai worker trước khi chạy lại app.

```sh
(
  set -eu
  cd /opt/xom-agent
  git pull --ff-only
  dc() {
    docker compose -p xom-agent-phase00 --env-file /etc/xom-agent/compose.env \
      -f compose.yaml -f compose.vps.yaml "$@"
  }
  dc config --quiet
  dc build app
  dc stop app
  sudo systemctl stop xom-agent-worker@01.socket xom-agent-worker@02.socket
  sudo systemctl stop xom-agent-worker@01.service xom-agent-worker@02.service
  sudo bash scripts/setup-vps.sh
  phase() { dc run --rm --no-deps -T app phase00 "$@"; }
  for account in 01 02; do
    job=$(phase "$account" sandbox | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
    phase "$account" wait "$job"
  done
  dc up --no-build -d app
  curl --fail --retry 5 --retry-connrefused http://127.0.0.1:8080/api/health
)
```

## Nghiệm thu trong trình duyệt Codex

1. Mở **AI Accounts**. Kiểm tra Worker 01, Worker 02 mặc định đã tắt và trạng thái sandbox. Đăng nhập riêng cho Worker 02 theo [Phase 00](PHASE_00_VPS.md), rồi bấm **Bật tài khoản → Kiểm tra**. Nếu Owner chưa cấp tài khoản thứ hai, giữ tắt và ghi PENDING cho bài thử thực thi với Worker 02. Giữ device code và credential trong phiên terminal riêng của Owner.
2. Tạo hai task văn bản ngắn đã được phân công từ trước cho hai tài khoản. Xác nhận chỉ một task chạy tại mỗi thời điểm. Đối chiếu ID lượt chạy trong journal của từng worker và metadata ở Live Logs. Restart riêng container app trong một lượt thử. Khi app lên, cùng lượt chạy phải tiếp tục được đối soát.
3. Với một account thử đang rảnh, dừng socket rồi dừng service của account đó. Sau chu kỳ kiểm tra, **AI Accounts** hiện Ngoại tuyến. Task mới đã gán vào account đó chờ. Bật lại socket, chạy sandbox theo bước trên và quan sát phục hồi. Nếu mất RPC giữa lượt chạy, đợi Worker xác nhận kết quả của chính lượt đó. Chỉ khi Task Detail báo Worker đã gián đoạn và Owner đã gán một account khác đủ quyền, dùng **Chạy trên tài khoản mới đã phân công**.
4. Khi thực tế nhận `usage_limited`, ghi ID task và thời điểm từ Live Logs. Xác nhận trạng thái Hết quota và lý do chờ trong Pipeline. Restart app và kiểm tra task, cổng duyệt và hàng đợi vẫn còn. Nếu chưa có sự kiện hết quota thực tế, ghi PENDING và dùng kết quả Go test riêng để kiểm tra logic.
5. Xác nhận hạn mức hoặc credits theo tài khoản trong giao diện chính thức. Với tài khoản workspace, Owner/admin xác nhận quyền Codex, số dư và mức chi của thành viên trước khi tiếp tục. Trong **AI Accounts**, bấm **Kiểm tra** để xác nhận đăng nhập và sandbox, chọn ô xác nhận rồi bấm **Tiếp tục hàng đợi**. Kiểm tra chỉ có một lượt mới của cùng task và giữ nguyên tài khoản. [Hạn mức Codex](https://help.openai.com/en/articles/11369540-using-codex-with-your-chatgpt-plan) · [Workspace credits](https://help.openai.com/en/articles/11481834-chatgpt-rate-card-for-enterprise-and-edu-credit-based-pricing).
6. Mở lại PRD, kết quả Designer và mockup đã lưu, gồm quyết định duyệt nếu có. Kiểm tra Audit Logs của Worker và Live Logs xác nhận các sự kiện kiểm tra, phân công, pause, resume và chuyển lượt chỉ ghi metadata.

`codex exec --json` của bản Worker đang ghim chưa có luồng xác nhận quota phục hồi đã được nghiệm thu. Thời gian reset hiện chưa có dữ liệu xác minh, do đó hàng đợi đợi Owner. Workspace credits và ngân sách thực thi theo quyền cấu hình trong ChatGPT/Codex. App không mua credits, không tự tăng ngân sách và giữ paid API fallback tắt.
