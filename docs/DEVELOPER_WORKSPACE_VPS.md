# Developer Workspace Advanced trên VPS

## Phục hồi riêng cho app e75cde5 đã dừng ở migration 012

Nếu log báo `disk I/O error: permission denied` và app đã dừng, giữ nguyên container và volume. Dùng tài khoản Docker trên VPS. Xác nhận tên Compose project trong `docker compose ls -a`. Mặc định là `xom-agent-phase00`, có thể đặt `XOM_COMPOSE_PROJECT` nếu khác. Giữ cấu hình bind và port hiện hữu. Kiểm tra thư mục backup đủ chỗ cho toàn bộ /data. Giữ cả bản sao trước deploy.

```bash
(
  set -eu
  cd /opt/xom-agent
  test "$(git branch --show-current)" = main
  test -z "$(git status --porcelain)"
  git pull --ff-only origin main
  bash scripts/recover-sqlite-vps.sh
)
```

Script dùng `/etc/xom-agent/compose.env`, sao lưu /data của container đã dừng vào `$HOME/xom-agent-recovery.XXXXXXXX/data.tar` gồm SQLite và các file WAL nếu có. Có thể đặt `XOM_BACKUP_DIR` tới thư mục riêng đã có sẵn. Script tạo lại riêng app, đối chiếu ID image và tên volume, tạm ngăn vòng restart và chỉ bật lại chính sách restart khi health báo SQLite available. Không chạy script deploy đầy đủ trong bước này. Nếu health lỗi, giữ app dừng, xem log theo ID script in ra và bảo toàn bản sao. Không xóa volume, file WAL hay đổi quyền toàn bộ /data.

Kiểm tra trang Projects, task Research, checkpoint và bản duyệt cũ. SQLite dùng `SQLITE_TMPDIR=/tmp` trên tmpfs riêng 64 MiB, uid/gid 1000, mode 0700, nosuid, nodev, noexec. Root filesystem vẫn chỉ đọc. Lệnh thử local sau `docker compose build app` là `python3 scripts/tests/sqlite-recovery.py` với Python 3.12+ và Docker Compose. Bài thử dùng dữ liệu giả và project Docker riêng.

## Phạm vi và quyền

Dành cho Ubuntu 24.04 amd64 có app và hai socket Worker tại `/opt/xom-agent`. Người triển khai cần Git, Docker Compose, sudo và quyền ghi bản sao. Tài khoản giám sát chỉ dùng để đo. Owner duyệt trước khi cập nhật máy chủ. Đóng preview và chờ Task Board, Live Logs và hai Worker rảnh. Kiểm tra dung lượng cho bản sao toàn bộ volume app và image có Firefox, Node, Go, GCC.

```bash
cd /opt/xom-agent
docker compose ls -a
df -h "$HOME" /opt/xom-agent /var/lib/docker
git status --short --branch
```

Mặc định dùng project `xom-agent-phase00` và `/etc/xom-agent/compose.env`. Nếu cài đặt khác, xuất đúng `XOM_COMPOSE_PROJECT`, `XOM_BIND_IP`, `XOM_PORT` của dịch vụ hiện hành. Xác nhận SHA đã duyệt trước khi chạy. Lệnh dưới đây lấy main và yêu cầu working tree sạch.

```bash
(
  set -eu
  cd /opt/xom-agent
  test "$(git branch --show-current)" = main
  test -z "$(git status --porcelain)"
  git fetch origin main
  git merge --ff-only origin/main
  test "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)"
  git log -1 --oneline
  bash scripts/deploy-workspace-vps.sh
)
```

[Script](../scripts/deploy-workspace-vps.sh) kiểm tra Compose cơ sở và overlay, build app và runner, kiểm tra AppArmor, Seccomp và chạy fixture cách ly. Script dừng app, chép `/data` gồm SQLite WAL, source và Git vào `$HOME/xom-agent-pre-v13.XXXXXXXX/data.tar`, kiểm tra có SQLite, cập nhật Worker native, cài socket runner và kiểm tra hai sandbox. Sau khi kiểm tra JS qua socket đạt, app mở lại cùng volume và chạy migration v13. Cần thấy `passed/ok` cho sandbox 01 và 02, `PASS` của runner và health `{"sqlite":"available"}`. Giữ Worker 02 tắt trong Accounts nếu Owner chưa cấp phép.

Nếu preflight hoặc sandbox lỗi, dừng nghiệm thu. Ghi code, job ID, thời điểm và kiểm tra [Phase 00](PHASE_00_VPS.md). Kiểm tra `systemctl status xom-project.socket` và các unit Worker. Nếu lỗi sau khi dừng app, xử lý nguyên nhân rồi chạy lại script. Giữ riêng bản sao đầu tiên. Khi cần quay về phiên bản trước, phục hồi archive trước nâng cấp vào volume mới với app và Worker ở cùng SHA cũ. Đối soát dữ liệu phát sinh sau backup trước khi đổi volume. Rollback trong tab Git chỉ khôi phục source và artifact của dự án.

## Chính sách thực thi

- Worker 01 và 02 dùng chung khóa với runner, tổng concurrency 1. Worker nhận source đúng dự án qua RPC. Codex đọc ngữ cảnh và có thể yêu cầu thêm file theo đường dẫn trong snapshot. Worker ghép các file thay đổi, giữ các file khác và ghi vào thư mục riêng bằng trình ghi cố định trong sandbox. Giới hạn 4 MiB JSON mỗi snapshot, tối đa 512 file, mỗi file 1 MiB kể cả base64, tối đa 12 cấp thư mục. Các checkpoint tích lũy trong volume, cần theo dõi dung lượng đĩa.
- Stage build image tải các gói đã khai báo trong [Dockerfile runner](../runtime/project/Dockerfile). Chính sách mặc định chỉ dùng toolchain được đóng gói sẵn, React 19, TypeScript, Vite, Go 1.25 và go-sqlite3 v1.14.32. Owner kiểm tra thay đổi dependency trước khi rebuild image. Môi trường dự án offline, bỏ qua npm lifecycle và Vite config của repository. Dùng `index.html` tại root hoặc `frontend/`, module TSX qua Vite, test Node `*.test.mjs`, Go package main tại root hoặc `backend/` có go.mod, go.sum và `*_test.go`.
- App chỉ kết nối Unix socket. systemd gọi lệnh Docker cố định, mỗi lần một container UID 1000, không mount host, không Docker socket, network none, rootfs read-only, bỏ capabilities, no-new-privileges, Seccomp và AppArmor mặc định. CPU 1 core, RAM 1280 MiB, tmpfs 512 MiB, 192 PID, 300 giây tối đa. Worker native giới hạn CPU 150%, RAM 2 GiB mỗi unit. Hạn RPC build 150 giây. Log runner giữ 8192 ký tự cuối, diff tối đa 256 KiB. Nếu thiếu runner hoặc build/test lỗi, kiểm tra Build Logs và sửa trước khi duyệt.
- Firefox chạy riêng trong container preview. Studio nhận ảnh JPEG và gửi thao tác qua API Owner có CSRF. Click, phím, cuộn và kéo thả được chuyển tới Firefox. Thao tác kéo trong ứng dụng được gửi khi nhả chuột. JavaScript, tệp, storage và API thử nghiệm nằm trong phiên riêng. Dùng `127.0.0.1:8090`, route `/api/*`, bao gồm `/api/health` cho Go. SQLite runtime nằm trong tmpfs và được xóa theo phiên. Preview dùng đúng checkpoint. Phiên đóng sau 120 giây rảnh hoặc tối đa 15 phút và cảnh báo trong 20 giây cuối. Dừng preview để nhả hàng đợi. Artifact v9/v10 vẫn dùng HTML đã lọc đến khi tạo build mới.
- GitHub cho phép nhập một lần repository công khai theo `owner/repo` và SHA 40 ký tự từ codeload.github.com sau khi Owner xác nhận. Chỉ nhập trước task Developer đầu tiên. Giới hạn ZIP 4 MiB, từ chối đường dẫn bất hợp lệ, symlink, thông tin xác thực theo tên file, submodule ngoài snapshot và file vượt giới hạn. Kiểm tra source trước khi cho phép gửi tới Developer. Mỗi checkpoint có nhánh cục bộ `workspace/<run-id>`. Không có remote ghi, push, merge hoặc deploy sản phẩm tự động.

## Nghiệm thu tự động trong container

Chạy trên VPS khi Worker rảnh sau khi sandbox đạt. Lệnh gửi fixture qua đúng socket của systemd và dùng khóa chung. Mỗi fixture chạy trong container mới.

```bash
cd /opt/xom-agent
sudo python3 scripts/tests/project-runner.py --socket
```

Kỳ vọng `JS_OK 0 0` cho JS tĩnh, test isolation đạt, Vite build thành công, log canvas thay đổi khi chỉnh sáng và tương phản, Before trở về giá trị ban đầu, After khôi phục giá trị đã chỉnh và xuất được PNG. Go test thực hiện migration và đọc ghi SQLite, Firefox nhận `SQLite ready` từ API. Fixture dùng [source kiểm thử](../scripts/tests/projects), tách biệt với bài thử Codex thật.

## Nghiệm thu bằng Codex và Owner

1. Sau khi sandbox đạt, vào **AI Accounts → Account 01 → Kiểm tra**. Kiểm tra phiên ChatGPT và quota. Tạo **Build from Idea**, chọn Semi-auto, giao Worker 01 và nhập yêu cầu sau.

   > Tạo ứng dụng React TypeScript Vite sửa ảnh trong trình duyệt. Cho chọn ảnh PNG/JPEG, chỉnh sáng và tương phản bằng thanh trượt, chuyển Before/After, xuất PNG theo đúng kích thước. Dùng canvas, có trạng thái lỗi, test và hướng dẫn. Hỗ trợ desktop, tablet và mobile.

2. Chạy Pipeline, Owner duyệt PRD và đúng mockup. Chọn **Developer Workspace → Bắt đầu triển khai**. Đối chiếu Worker, hai task lần lượt, Build Logs, source nhiều file, branch, SHA và diff. Kiểm tra phiên bản cũ vẫn xem được. Kiểm tra dự án khác không đọc được checkpoint hoặc điều khiển phiên này.
3. Mở **Product Preview → Chạy preview**. Chọn **Toàn màn hình** và thử **Mở tab review** sau khi dừng phiên cũ. Xác nhận sidebar được ẩn và tab vẫn yêu cầu phiên Owner. Thử **Vừa khung**, **100%** và zoom lớn hơn. Thử Desktop 1440×960, Tablet 834×1112 và Điện thoại 390×844. Click, kéo thanh trượt, dùng phím mũi tên, Tab và cuộn trong sản phẩm. Escape thoát điều khiển bàn phím.
   - Dùng **Gửi tệp** hoặc kéo tệp vào khung (tối đa 320 KiB). Thử Before/After rồi xuất PNG. Chọn **Tải** khi tệp xuất xuất hiện (tối đa 4 MiB). Thử **Làm mới** nếu ứng dụng xuất tệp chậm.
   - Chọn **Chụp để góp ý**, ghi phản hồi rồi gửi yêu cầu chỉnh sửa. Xác nhận ảnh được gắn vào đúng phiên bản. Với hai build, giữ ảnh đầu làm bản đối chiếu, chọn phiên bản thứ hai và chụp ở cùng kích thước. Xác nhận nhãn commit trên hai ảnh. Runner chỉ chạy một phiên tại một thời điểm.
   - Chờ cảnh báo và đóng sau 120 giây không thao tác. Mở lại, tiếp tục thao tác trong 15 phút và xác nhận cảnh báo giới hạn phiên. Kiểm tra Live Logs để xác nhận hàng đợi tiếp tục sau khi đóng.
4. Gửi phản hồi kèm ảnh qua **Yêu cầu chỉnh sửa**. Yêu cầu bổ sung nút đặt lại, kiểm tra chức năng cũ, diff và phiên bản mới. Chọn bản cũ trong **Git → Khôi phục thành phiên bản mới**. Xác nhận SHA mới, nội dung đã khôi phục, quyết định cũ được giữ, chỉ bản hiện hành được duyệt để chuyển QA.
5. Tạo dự án Go với yêu cầu sau và đi qua cùng các cổng duyệt.

   > Viết API Go 1.25 + SQLite, dùng github.com/mattn/go-sqlite3 v1.14.32, tạo bảng notes bằng migration, test insert/select và phục vụ GET /api/health ở 127.0.0.1:8090 trả JSON số ghi chú. Lưu DB ở /tmp. Thêm frontend gọi /api/health và hiển thị kết quả.

6. Với **Existing Project**, nhập một commit công khai đã được Owner cho phép trong Workspace. Đối chiếu SHA nguồn, sửa một file, kiểm tra diff so với lần nhập. Thử một project mới tương tự. Không nhập dự án có bí mật.
7. Khi restart riêng app giữa lượt Codex, đối chiếu cùng job trong journal và lịch sử. Nếu gặp `usage_limited` thật, làm theo [runbook quota](ACCOUNT_RECOVERY_VPS.md), xác nhận cùng task, account, nguồn, ảnh, chỉ một bản mới khi kết thúc. Ghi PENDING nếu chưa gặp quota thật. Thử một test lỗi có chủ ý trong dự án thử, kiểm tra không có artifact mới để duyệt, sau đó dùng **Chạy lại** để Developer nhận chẩn đoán và source lỗi.

## Đo trên VPS

Từ máy giám sát, lấy mẫu trước, trong và sau build/preview. Chạy lại theo từng giai đoạn và ghi job ID, SHA, thời gian, RAM available, swap, CPU idle và memory peak. RSS app tính bằng KiB. Peak của unit tính từ khi khởi động.

```bash
ssh xom-agent-monitor 'date -Is; nproc; free -m; ps -C xom-agent -o comm,rss,pcpu; systemctl show xom-agent-worker@01.service -p MemoryCurrent -p MemoryPeak -p CPUUsageNSec; vmstat 2 11'
```

Ở terminal có Docker trên VPS, chạy lệnh sau khi container đang thực thi để ghi riêng tải runner. Ghi PASS/FAIL/PENDING vào PROGRESS theo nguồn bằng chứng và chỉ chia sẻ metadata.

```bash
docker stats --no-stream --format '{{.Name}} {{.CPUPerc}} {{.MemUsage}} {{.PIDs}}' xom-project-active
sudo journalctl -u xom-agent-worker@01.service --since '1 hour ago' --no-pager | grep -F 'worker audit' | tail -n 40
```

## Kiểm tra timeout Pipeline từ v13

Cập nhật đồng thời app và Worker theo script trên. Worker cũ từ chối timeout trên 300 giây. Trong Agent Team, mở cấu hình vai trò và nhập 15 đến 1800 giây. Leader và Research mặc định 300, Designer và QA 600, Developer 900, Growth 300. Designer có thêm ô riêng 600 giây cho tạo và sửa mockup. Migration giữ các giá trị tùy chỉnh dưới 120 giây. Giá trị đúng 120 trước đây được xem là mặc định.

1. Mở dự án chỉnh sửa ảnh, chọn Research trong Task Board. Ghi lại Job ID trước khi chạy lại. Task cũ có thể thiếu giờ bắt đầu vì Worker cũ không lưu trường này.
2. Chọn Chạy lại một lần và kiểm tra Task Detail hiện 05:00, thời gian đã chạy và thời hạn. Mỗi lần chạy lại lấy cấu hình mới khi rời hàng đợi. Đổi cấu hình sau khi nhận task không gia hạn lượt đang chạy. Chờ kết quả và kiểm tra PRD chỉ chạy sau khi Research đạt. Riêng Research bước 2 đã hết bốn lượt và đang ở timed_out/deadline với giới hạn 120 giây khi nâng cấp v13, Owner được chạy thêm đúng một lượt trên cùng task. Migration không tự chạy lại. Script kiểm tra RuntimeMaxUSec=infinity và WatchdogUSec=0 cho cả hai Worker trước khi mở hàng đợi. Nếu giá trị khác, kiểm tra systemctl cat và các drop-in trước khi tiếp tục.
3. Tài khoản đọc journal chạy lệnh dưới đây với Job ID của từng lượt. Đối chiếu account, event, state, code, duration_ms và timeout_seconds. Worker cũ chỉ có duration_ms. Không suy ra vai trò từ action=task nếu chưa khớp Job ID.

```bash
read -r -p "Job ID: " job
[[ "$job" =~ ^[0-9a-f]{32}$ ]] && sudo journalctl -u xom-agent-worker@01.service --no-pager | grep -F "job=$job "
```

4. Trên dự án thử, hủy một task khi đang chạy. Kiểm tra sự kiện cancel_requested, kết quả cancelled và cgroup job đã được thu hồi theo [Phase 00](PHASE_00_VPS.md). Khi quá hạn phải thấy timed_out/deadline, không phát sinh lượt mới tự động. RPC chờ tối đa 5 giây mỗi yêu cầu. Worker tính cả bước kiểm tra tài khoản trong thời hạn, thời gian dọn dẹp có thể khiến duration_ms cao hơn một chút. Build trong container có thời hạn riêng.
