# Phase 00 trên VPS Ubuntu

Đích nghiệm thu là Ubuntu 24.04 amd64 KVM, kernel 6.8.0-31-generic, 2 vCPU, 4 GB RAM, SSD 50 GB và 2 GB swap. Source đặt tại `/opt/xom-agent`.

Owner đã xác nhận Docker hello-world, build image CLI 0.180.0 và Bubblewrap native non-root đạt. Bubblewrap trong Docker thất bại khi tạo namespace. AppArmor `bwrap-userns-restrict` đã nạp và `kernel.apparmor_restrict_unprivileged_userns=1`. Kết quả này là baseline, cần kiểm tra lại Codex sandbox qua worker systemd dưới đây.

## Kiến trúc và quyền

- Compose cơ sở chỉ chạy React, Go và SQLite. Overlay VPS thêm bind mount read-only của thư mục socket. App vẫn mở HTTP trên loopback mặc định và giữ volume SQLite hiện có khi dùng cùng tên project Compose.
- Hai systemd socket `01.sock` và `02.sock` thuộc `root:xom-agent-rpc`, quyền 0660. Nhóm RPC được cấp cho container app qua GID. Worker nhận socket từ systemd và không mở cổng TCP. Lệnh `xom-agent phase00` là đường vào từ Go trong container qua socket, với quyền quản trị Docker trên VPS.
- Hai tài khoản Linux `xom-codex01` và `xom-codex02` có state 0700 riêng tại `/var/lib/xom-agent-01` và `/var/lib/xom-agent-02`. Mỗi state chứa `codex/` và `workspace/` riêng. Root chỉ cài binary, users, group và units. Codex và worker chạy non-root, no-new-privileges, capability set rỗng.
- RPC chấp nhận các thao tác cố định `sandbox`, `check`, `smoke`, `resume`, `probe-timeout`, `probe-cancel`, `status` và `cancel`. Worker tự chọn CLI argv và cwd, xử lý JSONL tại chỗ và chỉ trả kết quả đã phân loại. Resume dùng thread ID từ smoke thành công gần nhất của chính account. Journal chỉ lưu mã job, account, thao tác, kết quả và thời gian.
- Hai worker dùng chung một khóa, giữ đến khi cgroup chứa job đã rỗng. Mỗi unit có giới hạn 2 GiB RAM và 128 tiến trình. Worker dùng cgroup v2 được systemd delegate để thu hồi tiến trình con khi hủy hay quá hạn. Nếu thu hồi không xác nhận được, worker giữ khóa và trả `containment_failed` cho operator xử lý. [systemd 255](https://www.freedesktop.org/software/systemd/man/255/systemd.resource-control.html#Delegate=), [Linux cgroup v2](https://docs.kernel.org/admin-guide/cgroup-v2.html).
- Codex dùng `/usr/bin/bwrap` qua PATH cố định. Setup kiểm tra cả `bwrap (enforce)` và `unpriv_bwrap (enforce)` trong danh sách profile AppArmor của kernel. [Tài liệu sandbox Codex](https://developers.openai.com/codex/concepts/sandboxing#prerequisites).

## 1. Đồng bộ source và cài đặt

Nếu chưa đưa source mới lên Git, có thể đồng bộ trực tiếp phần thay đổi từ PowerShell ở thư mục dự án trên Windows. Gói không cần frontend mới vì commit `7873d63` đã có giao diện hiện tại.

```powershell
$target = Read-Host 'SSH user@host của VPS'
$archive = Join-Path ([IO.Path]::GetTempPath()) 'xom-agent-phase00-vps.tar.gz'
tar.exe -czf $archive AGENTS.md ROADMAP.md PROGRESS.md README.md Dockerfile compose.yaml compose.vps.yaml backend runtime/systemd scripts/setup-vps.sh docs/MASTER_PROMPT.md docs/PHASE_00_NAS.md docs/PHASE_00_VPS.md
if ($LASTEXITCODE -ne 0) { throw 'Không tạo được gói source' }
scp.exe $archive "${target}:/tmp/xom-agent-phase00-vps.tar.gz"
if ($LASTEXITCODE -ne 0) { throw 'Không đồng bộ được gói source' }
```

Giải nén bằng tài khoản sở hữu checkout. Nếu VPS có thay đổi riêng, đối chiếu danh sách file trước khi ghi đè.

```sh
cd /opt/xom-agent &&
tar -tzf /tmp/xom-agent-phase00-vps.tar.gz &&
tar --no-same-owner -xzf /tmp/xom-agent-phase00-vps.tar.gz
```

Nếu thiếu dependency Ubuntu, cài các gói sau trước khi chạy setup.

```sh
sudo apt-get install ca-certificates curl git bubblewrap python3
cd /opt/xom-agent
sudo bash scripts/setup-vps.sh
```

Script pin CLI 0.180.0 theo SHA-256 của release, build worker bằng toolchain Docker rồi cài binary native. Chạy lại giữ users, credential và workspace. Socket được bật khi boot. Nếu cập nhật binary của worker đang chạy, hoàn tất hoặc hủy job trước rồi dừng hai service để lần gọi socket kế tiếp khởi động binary mới. Việc dừng service làm mất trạng thái job đang giữ trong RAM và yêu cầu chạy lại sandbox của account. Session resume đã ghi trên disk vẫn giữ.

Khởi động app với tên project Compose đang sở hữu volume SQLite. Ví dụ sau dùng tên từ Phase 00 trước đó. Giữ cùng một phiên SSH cho các hàm shell trong runbook.

```sh
cd /opt/xom-agent
dc() {
  docker compose -p xom-agent-phase00 --env-file /etc/xom-agent/compose.env \
    -f compose.yaml -f compose.vps.yaml "$@"
}
phase() { dc exec -T app /usr/local/bin/xom-agent phase00 "$@"; }
submit() { phase "$1" "$2" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])'; }

dc config --quiet &&
dc up --build -d app &&
curl --fail --retry 5 --retry-connrefused --retry-delay 1 http://127.0.0.1:8080/api/health
```

API phải trả `{"sqlite":"available"}`. Giữ app ở loopback hoặc mở qua SSH tunnel. Với bản Phase 01, xem [cách thiết lập Owner](../README.md#thiết-lập-owner-lần-đầu) để mở workspace trên trình duyệt.

## 2. Sandbox và tách account trước đăng nhập

```sh
job=$(submit 01 sandbox) && phase 01 wait "$job" &&
job=$(submit 02 sandbox) && phase 02 wait "$job"
```

Mỗi lượt phải trả `state=passed` và `code=ok`. Bài thử kiểm tra đúng CLI 0.180.0, đọc marker của chính account, từ chối đọc marker account kia, đọc file fixture trong sandbox, chặn ghi ở mode read-only và chỉ cho ghi trong thư mục hiện tại ở mode workspace-write.

**Nếu một lượt FAIL, dừng trước đăng nhập.** Ghi lại kết quả JSON và trạng thái systemd. Nếu lỗi là `containment_failed`, dừng cả hai lượt nghiệm thu và xem trạng thái unit trước khi thử lại.

```sh
sudo systemctl status xom-agent-worker@01.service xom-agent-worker@02.service --no-pager
sudo journalctl -u xom-agent-worker@01.service -u xom-agent-worker@02.service -n 40 --no-pager
sudo systemctl show xom-agent-worker@01.service xom-agent-worker@02.service \
  -p User -p NoNewPrivileges -p CapabilityBoundingSet -p ControlGroup -p MemoryMax
```

## 3. Device login, JSONL và resume

Đăng nhập lần lượt trong SSH. Dùng phiên trình duyệt đúng tài khoản ChatGPT cho từng lượt. Kiểm tra Account 02 trên state mới trước khi đăng nhập để xác nhận nó không nhận phiên của Account 01.

```sh
sudo -u xom-codex01 -- env -i HOME=/var/lib/xom-agent-01 CODEX_HOME=/var/lib/xom-agent-01/codex \
  PATH=/usr/bin:/bin LANG=C.UTF-8 /usr/local/libexec/xom-agent/codex login --device-auth

job=$(submit 01 check) && phase 01 wait "$job" &&
job=$(submit 01 smoke) && phase 01 wait "$job" &&
job=$(submit 01 resume) && phase 01 wait "$job"

job=$(submit 02 check) && phase 02 wait "$job"
```

Trên state mới, lượt check Account 02 phải trả `failed / chatgpt_login_required` trước khi đăng nhập Account 02. Giữ mã device, credential và thread ID tại VPS.

```sh
sudo -u xom-codex02 -- env -i HOME=/var/lib/xom-agent-02 CODEX_HOME=/var/lib/xom-agent-02/codex \
  PATH=/usr/bin:/bin LANG=C.UTF-8 /usr/local/libexec/xom-agent/codex login --device-auth

job=$(submit 02 check) && phase 02 wait "$job" &&
job=$(submit 02 smoke) && phase 02 wait "$job" &&
job=$(submit 02 resume) && phase 02 wait "$job"
```

Smoke và resume xác nhận `thread.started`, `turn.completed` và câu trả lời kiểm thử cố định. Resume yêu cầu cùng thread đã lưu. Nếu báo `usage_limited`, dừng lượt của tài khoản đó và ghi kết quả.

## 4. Timeout, cancellation và tài nguyên

Các probe dưới đây chạy lệnh cố định trong Codex sandbox, không gọi model. `phase wait` trả exit 1 cho job không kết thúc ở trạng thái `passed`, bao gồm timeout và hủy có chủ ý.

```sh
job=$(submit 01 probe-timeout) && phase 01 wait "$job"
```

Kết quả mong đợi là `timed_out / deadline` sau khoảng 3 giây và thời gian thu hồi. Tiếp theo thử khóa chung và hủy.

```sh
job=$(submit 01 probe-cancel)
sleep 2
phase 02 probe-cancel
phase 01 cancel "$job"
phase 01 wait "$job"
```

Lượt Account 02 phải trả `busy` khi Account 01 đang chạy. Lượt Account 01 phải trả `cancelled / cancel_requested` sau khi đã dọn cgroup. Chạy thêm `check` của Account 02 để xác nhận khóa được trả lại.

```sh
job=$(submit 02 check) && phase 02 wait "$job"
sudo systemctl show xom-agent-worker@01.service xom-agent-worker@02.service \
  -p MainPID -p ControlGroup -p CPUUsageNSec -p MemoryCurrent -p MemoryPeak -p TasksCurrent
sudo journalctl -u xom-agent-worker@01.service -u xom-agent-worker@02.service --no-pager -n 50
```

Ghi CPU/RAM trước và trong một lượt smoke, rồi đối chiếu journal để xác nhận submit, cancel và kết quả. Gửi phiên bản hệ thống, kết quả health, hai sandbox, tách account, JSONL, resume, timeout, hủy và số đo đã lọc. Phase 00 chỉ PASS khi có đủ bằng chứng trên VPS.
