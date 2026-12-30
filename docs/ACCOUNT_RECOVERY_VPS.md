# Account Manager và khôi phục quota trên VPS

Mặc định sáu Agent và task cũ vẫn thuộc Worker 01. Worker 02 ở trạng thái Disabled cho đến khi Owner cho phép. Quyền gán dự án ưu tiên hơn tài khoản mặc định của Agent và chỉ áp dụng khi tạo task. Mỗi lượt được lưu tài khoản trong SQLite. Worker chạy dưới Linux user, socket, `CODEX_HOME` và thư mục riêng. Khóa chung của Worker và hàng đợi SQLite giữ concurrency ở 1.

## Cập nhật

Từ migration v11, chạy [script cập nhật Workspace Advanced](DEVELOPER_WORKSPACE_VPS.md) để cài runner và sao lưu trước migration. Khối dưới đây dành cho các bản cũ.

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

## Kiểm tra quota App Server trên Worker 01

1. Chạy khối cập nhật ở trên để cài cả app và binary Worker mới. Ở terminal VPS, chạy `/usr/local/libexec/xom-agent/codex --version`. Kết quả dự kiến là `codex-cli 0.180.0`.
2. Mở **AI Accounts → ChatGPT Account 01 → Kiểm tra** trong trình duyệt Codex khi Worker rảnh. Sau khi xác thực và sandbox sẵn sàng, chờ dữ liệu quota tự xuất hiện. Đối chiếu cửa sổ, mức đã dùng và thời điểm reset theo giờ Việt Nam với tài khoản đó trong Codex. Nếu App Server không cung cấp dữ liệu, chụp trạng thái **Unknown** và ghi PENDING cho bài thử đọc quota thực tế.
3. Đối chiếu nhật ký metadata trên VPS. Kết quả `action=quota state=passed code=ok` xác nhận phiên đọc đã trả dữ liệu sử dụng hoặc tín hiệu quyền. Kiểm tra UI có cửa sổ thật trước khi đánh dấu phần hiển thị PASS.

```sh
sudo journalctl -u xom-agent-worker@01.service --since '10 minutes ago' --no-pager |
  grep -F 'action=quota' | tail -n 12
```

4. Khi gặp hết quota tự nhiên, ghi task ID, tài khoản và trạng thái chờ. Đợi giới hạn phục hồi trên chính tài khoản đó. Kỳ vọng Live Logs có **Đã tự tiếp tục sau xác nhận quota** và chỉ một lượt mới cho task. Nếu chỉ thấy đồng hồ về 0 hoặc chưa nhận được quyền tiếp tục, hàng đợi vẫn chờ. Ghi PENDING nếu chưa có lượt hết quota và phục hồi thật.

Worker dùng App Server qua stdio với `CODEX_HOME` của chính Worker. Mỗi phiên chỉ khởi tạo kết nối, đọc `account/rateLimits/read` và nhận `account/rateLimits/updated` trong thời gian đọc. Worker cache dữ liệu tối đa hai phút, đọc lại sau 90 giây khi sẵn sàng và tăng giãn cách khi lỗi từ 30 giây tới 10 phút. Resume tự động yêu cầu một phản hồi đọc mới hơn lần khóa quota, có `ordinaryUsageAllowed=true`, sandbox đạt, xác thực ChatGPT và Worker rảnh. Khi tín hiệu vắng mặt, Owner có thể tiếp tục theo bước xác nhận thủ công. Workspace credits và ngân sách thực thi theo quyền cấu hình trong ChatGPT/Codex. [Codex App Server](https://developers.openai.com/codex/app-server/) · [App Server của CLI 0.180.0](https://github.com/openai/codex/tree/rust-v0.180.0/codex-rs/app-server)
