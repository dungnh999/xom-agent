# Phase 02 trên Ubuntu VPS

MVP dùng Worker 01 native với tài khoản ChatGPT đã nghiệm thu và tổng concurrency 1. Sáu vai trò có instruction Markdown mặc định và cấu hình trong Agent Team. Worker 02 giữ socket và state riêng cho mở rộng.

- Task Board nhận yêu cầu văn bản, chọn Agent và ghi hàng đợi SQLite. Scheduler giữ một task thực thi tại một thời điểm. Worker tái sử dụng sandbox, khóa chung và cleanup cgroup của Phase 00. Backend dùng mã lượt chạy để nối lại trạng thái sau restart app và tránh khởi chạy trùng nếu mất phản hồi RPC.
- Task Phase 02 trả kết quả văn bản. Worker gọi Codex qua argv cố định, gửi yêu cầu qua stdin và bỏ shell tools, web search, user config, subagents và lưu session. Sandbox read-only dùng thư mục tạm riêng. Task không thực thi command tùy ý, sửa source project hoặc deploy. Quyền làm việc với source và artifacts thuộc mốc Developer Workspace.
- Khi quota hoặc xác thực chặn task, hàng đợi dừng ở trạng thái tạm dừng. Sau khi xử lý nguyên nhân, Owner có thể chọn chạy lại hoặc hủy task. Mỗi task có tối đa ba lượt chạy lại do Owner yêu cầu. Khi worker bị gián đoạn, app giữ task và ghi kết quả gián đoạn để Owner quyết định chạy lại.
- Account 01 hiển thị kiểm tra ChatGPT từ Codex CLI và giữ quota ở Unknown. Đăng nhập hoặc đăng xuất thực hiện dưới Linux user của worker theo [runbook Phase 00](PHASE_00_VPS.md). Live Logs dùng SSE để hiển thị metadata trạng thái và phát lại theo Last-Event-ID. Prompt, câu trả lời và thông tin xác thực không nằm trong stream sự kiện.

## Cập nhật VPS

Chọn thời điểm không có job đang chạy. Cập nhật app trên cùng dự án Compose và volume SQLite với Phase 01. Giữ Nginx HTTPS, Cloudflare Access và đường bind loopback hiện có.

```sh
cd /opt/xom-agent
git pull --ff-only
sudo systemctl stop xom-agent-worker@01.socket
sudo systemctl stop xom-agent-worker@01.service
sudo bash scripts/setup-vps.sh

dc() {
  docker compose -p xom-agent-phase00 --env-file /etc/xom-agent/compose.env \
    -f compose.yaml -f compose.vps.yaml "$@"
}
dc config --quiet &&
dc up --build -d app &&
curl --fail --retry 5 --retry-connrefused http://127.0.0.1:8080/api/health
```

Đổi `xom-agent-phase00` thành đúng tên project hiện hữu nếu khác. Dừng socket trước service để cuộc gọi trong lúc cập nhật không khởi động lại binary cũ. Setup bật socket trở lại. Migration v2 tự chạy khi app mở SQLite. Chạy lại sandbox Worker 01 sau khi cập nhật binary hoặc khi service khởi động lại. Dùng ID trả về để đợi kết quả.

```sh
phase() { dc exec -T app /usr/local/bin/xom-agent phase00 "$@"; }
job=$(phase 01 sandbox | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])') &&
phase 01 wait "$job"
```

Nếu sandbox FAIL, dừng trước khi tạo task. Worker sử dụng phiên ChatGPT 01 đã đăng nhập nếu còn hiệu lực.

## Cập nhật app và Worker cho thời hạn PRD

Lượt PRD dùng cấu hình Agent mặc định có thời hạn 300 giây. Cần cập nhật cả Worker 01 và app. Chạy khi Live Logs không có job đang chạy. Lệnh kiểm tra sandbox chạy qua container Compose dùng một lần trước khi bật lại app.

```sh
(
  set -eu
  cd /opt/xom-agent
  git pull --ff-only
  dc() {
    docker compose -p xom-agent-phase00 --env-file /etc/xom-agent/compose.env \
      -f compose.yaml -f compose.vps.yaml "$@"
  }
  dc build app
  dc stop app
  sudo systemctl stop xom-agent-worker@01.socket xom-agent-worker@01.service
  sudo bash scripts/setup-vps.sh
  phase() { dc run --rm --no-deps -T app phase00 "$@"; }
  job=$(phase 01 sandbox | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
  phase 01 wait "$job"
  dc up --no-build -d app
  curl --fail --retry 5 --retry-connrefused http://127.0.0.1:8080/api/health
)
```

Sau khi health trả SQLite khả dụng, mở **Pipeline → Lập kế hoạch (PRD) → Chạy lại**. PRD chạy lại ngay trên task cũ, dùng dữ liệu Phân tích và Nghiên cứu đã lưu.

## Nghiệm thu

1. Qua HTTPS, xác nhận Owner đăng nhập được, xem sáu vai trò và lưu lại một thay đổi instruction. Trong AI Accounts, bấm kiểm tra Account 01 và xác nhận trạng thái ChatGPT.
2. Mở Live Logs và tạo hai task văn bản lành tính trong Task Board. Kiểm tra thứ tự hàng đợi, mỗi lúc một job chạy, câu trả lời hiện ở Task Detail và SSE hiện trạng thái mới. Mở lại tab để kiểm tra phát lại trạng thái. Backend gửi `X-Accel-Buffering: no`; nếu log bị dồn, đối chiếu cấu hình proxy cho route SSE. [Nginx proxy buffering](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_buffering).
3. Tạo task chạy đủ lâu để thử hủy và kiểm tra task sau chỉ bắt đầu khi job trước kết thúc. Restart **app container**, để worker tiếp tục; đối chiếu ID job trong journal để xác nhận app nối lại đúng task và không chạy trùng.
4. Ghi journal audit theo ID job và số đo CPU/RAM trước, trong, sau một tác vụ đại diện. Chia sẻ metadata đã lọc. Lưu kết quả vào [PROGRESS.md](../PROGRESS.md) trước khi chốt Phase 02 PASS trên VPS.
