# Nghiệm thu Phase 00 trên Synology DS220+

> Hồ sơ lịch sử của checkout `7873d63`. Môi trường triển khai hiện tại dùng [runbook VPS](PHASE_00_VPS.md).

Máy đích là DS220+ chạy DSM 7.4.1, amd64, 2 cores, RAM 10 GB. Dùng terminal SSH qua LAN `192.168.1.4` hoặc địa chỉ Tailscale của NAS, với tài khoản được cấp quyền sử dụng Docker. Project Compose kiểm thử có tên `xom-agent-phase00`.

## 1. Đồng bộ gói source

Nếu thư mục triển khai là Git checkout đã trỏ đến repository, cập nhật bằng `git pull --ff-only` trong `/volume1/docker/xom-agent`. Nếu NAS dùng source từ gói tar trước đó, dùng lại quy trình dưới đây hoặc đồng bộ riêng file Compose đã sửa để thử lại sandbox.

Chạy trong PowerShell tại thư mục xóm-agent trên Windows. Gói chỉ chứa file cần để build hai image, các tài liệu thực hiện và cấu hình ví dụ.

```powershell
$nasUser = Read-Host 'Tên tài khoản SSH trên NAS'
$nasTarget = "$nasUser@192.168.1.4"
$bundle = Join-Path ([System.IO.Path]::GetTempPath()) 'xom-agent-phase00-source.tar.gz'

$source = @(
  'Dockerfile', 'compose.yaml', '.dockerignore', '.env.example',
  'README.md', 'AGENTS.md', 'ROADMAP.md', 'PROGRESS.md',
  'docs/MASTER_PROMPT.md', 'docs/PHASE_00_NAS.md',
  'runtime/Dockerfile', 'runtime/phase00.mjs',
  'backend/go.mod', 'backend/go.sum', 'backend/main.go',
  'frontend/package.json', 'frontend/package-lock.json', 'frontend/components.json',
  'frontend/tsconfig.json', 'frontend/vite.config.ts', 'frontend/index.html', 'frontend/src'
)
tar.exe -czf $bundle @source
if ($LASTEXITCODE -ne 0) { throw 'Tạo gói source thất bại' }
tar.exe -tf $bundle
if ($LASTEXITCODE -ne 0) { throw 'Đọc gói source thất bại' }

ssh.exe $nasTarget 'mkdir -p /volume1/docker/xom-agent'
if ($LASTEXITCODE -ne 0) { throw 'Không mở được thư mục triển khai trên NAS' }
scp.exe $bundle "${nasTarget}:/volume1/docker/xom-agent/xom-agent-phase00-source.tar.gz"
if ($LASTEXITCODE -ne 0) { throw 'Đồng bộ gói source thất bại' }
```

Danh sách file trong gói phải khớp danh sách trên. Giữ thông tin đăng nhập, `.env` đang dùng, `node_modules`, `dist` và các volume xác thực tại máy của chúng. Trên NAS, kiểm tra source hiện có trước khi giải nén vì các file trùng tên trong gói sẽ được cập nhật. Nếu thư mục đang chứa bản sửa riêng, đối chiếu source đó trước.

```sh
cd /volume1/docker/xom-agent &&
tar -tzf xom-agent-phase00-source.tar.gz &&
tar -xzf xom-agent-phase00-source.tar.gz
```

## 2. Kiểm tra sandbox trước đăng nhập

Compose trên DSM dùng giới hạn RAM và số tiến trình. App giữ 256 MB RAM, mỗi Codex smoke giữ 2 GB RAM. Bản này bỏ cả hai CPU CFS quota từng khai báo trong Compose và để CPU theo lịch của máy chủ. Chạy một agent mỗi lượt, lần lượt theo các bước bên dưới.

Ở lần thử đầu, DSM build được image `xom-agent-codex-phase00:0.180.0` nhưng Docker từ chối tạo container với lỗi `NanoCPUs can not be set, as your kernel does not support CPU CFS scheduler or the cgroup is not mounted.` Sandbox chưa khởi chạy.

Chạy cả khối dưới đây trên NAS sau khi cập nhật `compose.yaml`. Nếu image đã có trên NAS, lệnh dùng lại image đó. Ghi thêm phiên bản DSM từ giao diện quản trị.

```sh
(
  set -e
  cd /volume1/docker/xom-agent
  uname -m
  uname -r
  docker version --format 'Docker server {{.Server.Version}} ({{.Server.Os}}/{{.Server.Arch}})'
  docker compose version
  docker compose -f compose.yaml -p xom-agent-phase00 --profile phase00 config --quiet
  docker image inspect xom-agent-codex-phase00:0.180.0 >/dev/null 2>&1 ||
    docker compose -f compose.yaml -p xom-agent-phase00 --profile phase00 build codex-01
  sandbox_exit=0
  docker compose -f compose.yaml -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T codex-01 sandbox || sandbox_exit=$?
  printf 'sandbox_exit=%s\n' "$sandbox_exit"
  exit "$sandbox_exit"
)
```

Kết quả đạt ở bước này gồm `x86_64`, dòng `PASS · sandbox read-only chặn ghi trong workspace kiểm thử.` và `sandbox_exit=0`. Phép thử dùng CLI 0.180.0 dưới UID/GID 1000, root filesystem read-only, workspace tmpfs và giới hạn 2 GB RAM, 128 tiến trình.

**Nếu sandbox FAIL, dừng tại đây đối với Codex runtime.** Ghi DSM, kernel, Docker/Compose, dòng lỗi và exit code. Docker Desktop hiện trả `Bubblewrap không tạo được namespace trong container.` và exit 1. Kết quả này chưa xác định khả năng tương thích trên DSM.

Nếu DSM báo lỗi tương tự, hướng đánh giá tiếp theo là xác nhận bản DSM/Container Manager được hỗ trợ trên chính DS220+ có thể chạy Linux sandbox của Codex với cấu hình hiện tại. Chỉ mở lại runtime khi môi trường cách ly đó đạt bài thử. Giữ cấu hình non-root, không privileged, không Docker socket và không dùng cờ bypass. Phase 01 độc lập vẫn có thể tiếp tục.

## 3. Sau khi sandbox PASS, kiểm workspace và tài khoản

Probe sau chỉ dùng file tạm. Nó kiểm tra Codex đọc và ghi trong thư mục được cấp, đồng thời từ chối ghi vào thư mục ngang cấp.

```sh
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T --entrypoint /bin/sh codex-01 -se <<'CONTAINER'
fixture=$(mktemp -d /workspace/phase00.XXXXXX)
CODEX_HOME=$(mktemp -d /tmp/phase00-codex.XXXXXX)
export CODEX_HOME
mkdir "$fixture/allowed" "$fixture/other"
cd "$fixture/allowed"
printf 'phase00' > input.txt
cat > probe.cjs <<'NODE'
const assert = require('node:assert/strict');
const fs = require('node:fs');

assert.equal(fs.readFileSync('input.txt', 'utf8'), 'phase00');
fs.writeFileSync('output.txt', 'phase00');
assert.throws(
  () => fs.writeFileSync('../other/blocked.txt', 'phase00'),
  { code: /^(EACCES|EPERM|EROFS)$/ },
);
NODE
codex -c 'sandbox_mode="workspace-write"' sandbox linux /usr/local/bin/node probe.cjs
test "$(cat output.txt)" = phase00
test ! -e ../other/blocked.txt
printf 'PASS · workspace đọc/ghi đúng phạm vi fixture.\n'
CONTAINER
```

Nếu probe workspace FAIL, giữ nguyên điều kiện dừng runtime của bước 2. Probe này kiểm tra ghi trong container. Cách ly đọc giữa các dự án cần thêm phép thử cùng cấu hình mount của runtime thật.

Chạy khối Account 01 trên NAS. Owner hoàn tất device login trong trình duyệt riêng theo hướng dẫn của CLI.

```sh
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps codex-01 login &&
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T codex-01 check &&
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T --name xom-agent-p00-account01 codex-01 smoke
```

Với project Compose mới, kiểm tra Account 02 **trước** khi đăng nhập Account 02. Kết quả mong đợi là `Codex CLI chưa xác nhận phiên ChatGPT.` và exit 1 do volume này chưa có phiên. Nếu project Compose từng được dùng để đăng nhập cả hai tài khoản, ghi phép thử trên volume cũ là chưa xác định và dùng tên project mới nhất quán để kiểm tra lại.

```sh
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T codex-02 check
printf 'account02_before_login_exit=%s\n' "$?"
```

Sau khi xác nhận kiểm tra trên volume mới trả kết quả mong đợi, chạy Account 02 với tài khoản ChatGPT được chỉ định riêng.

```sh
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps codex-02 login &&
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T codex-02 check &&
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T --name xom-agent-p00-account02 codex-02 smoke
```

Ghi kết quả từng account. `check` đạt khi in `codex-cli 0.180.0`, `Linux x64 · UID 1000` và xác nhận phiên ChatGPT. `smoke` đạt khi in `PASS · nhận JSONL turn.completed và kết quả mong đợi.`. Nếu CLI báo hạn mức, ghi lỗi của tài khoản đó và dừng lượt chạy.

Trong terminal NAS thứ hai, lấy mẫu tài nguyên khi mỗi lượt smoke đang chạy. Dùng đúng tên container của lượt hiện tại. Ghi số đo thực tế, hoặc ghi chưa đo được nếu lượt chạy kết thúc trước khi lấy mẫu.

```sh
docker stats --no-stream --format '{{.Name}} CPU={{.CPUPerc}} RAM={{.MemUsage}}' xom-agent-p00-account01
```

### Bằng chứng còn cần sau lượt smoke

Để kiểm tra thu hồi container, chạy riêng một smoke có tên. Trong terminal thứ hai, gửi lệnh stop khi lượt đó vẫn đang chạy.

```sh
# Terminal 1
docker compose -p xom-agent-phase00 --profile phase00 run --rm --no-deps -T --name xom-agent-p00-cancel codex-01 smoke
printf 'cancel_exit=%s\n' "$?"

# Terminal 2
docker stop --time 10 xom-agent-p00-cancel
docker ps -a --filter 'name=^/xom-agent-p00-cancel$' --format '{{.Status}}'
```

Ghi nhận exit code và kết quả `docker ps`. Nếu lượt chạy đã xong trước lệnh stop, ghi bài hủy là chưa đo được.

| Hạng mục | Điều kiện đạt |
| --- | --- |
| Workspace | Probe fixture phía trên đạt. Kiểm tra quyền truy cập chéo project ở lớp mount khi triển khai workspace thật. |
| Hủy | Lượt smoke bị dừng và container được thu hồi. Go process manager cần bài kiểm tra tín hiệu và tiến trình con riêng khi triển khai Phase 02. |
| Timeout | Gây timeout có kiểm soát bằng lượt chạy chậm có thể lặp lại. Ghi thời gian, phân loại lỗi timeout và xác minh tiến trình đã được thu hồi. Ngưỡng 120 giây hiện có trong wrapper chỉ là cấu hình. |
| Resume | Nếu CLI hỗ trợ, mở và resume một session mới trong đúng volume account, đối chiếu ID qua structured events. Smoke hiện tại chạy `--ephemeral`, nên không tạo bằng chứng resume. |

Các hàng trên vẫn **PENDING** nếu chưa thu được bằng chứng. Hai smoke PASS chứng minh auth và phản hồi JSONL cơ bản, chưa đủ để chốt Phase 00.

## 4. Kiểm tra app Go/SQLite độc lập

```sh
cd /volume1/docker/xom-agent &&
XOM_BIND_IP=127.0.0.1 XOM_PORT=8080 docker compose -p xom-agent-phase00 up --build -d app &&
docker compose -p xom-agent-phase00 ps app &&
curl --fail http://127.0.0.1:8080/api/health
```

Kết quả mong đợi là `{"sqlite":"available"}` từ SQLite thật. App chỉ bind loopback trong phép thử. Để xem từ Windows, dùng tunnel riêng và mở [http://127.0.0.1:8080](http://127.0.0.1:8080).

```powershell
ssh.exe -N -L 8080:127.0.0.1:8080 $nasTarget
```

## 5. Gửi kết quả nghiệm thu

Gửi lại DSM, kiến trúc, kernel, Docker/Compose, kết quả sandbox và exit code. Nếu sandbox PASS, bổ sung status và smoke của từng account, mẫu CPU/RAM và các bằng chứng còn lại ở bước 3. Chỉ chia sẻ dòng tóm tắt đã che secret. Giữ mã thiết bị, token, `auth.json` và log phiên thô tại NAS.

[PROGRESS.md](../PROGRESS.md) lưu kết quả Docker Desktop và trạng thái NAS. Chuyển Phase 00 sang PASS khi các tiêu chí bắt buộc có bằng chứng trên DS220+.
