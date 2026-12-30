# Progress xóm Agent V1

## Phase 00 — PARTIAL / VPS VALIDATION PENDING

Môi trường hiện tại là VPS Ubuntu 24.04 LTS, amd64 KVM, 2 vCPU, RAM 4 GB, SSD 50 GB, swap 2 GB, kernel 6.8.0-31-generic. Owner báo Docker 29.10.2, Compose 5.8.1 và checkout `7873d63` tại `/opt/xom-agent` trước khi đồng bộ bản native.

| Hạng mục | Kết quả | Nghiệm thu trên VPS |
| --- | --- | --- |
| Docker hello-world và build image CLI 0.180.0 | Owner báo PASS trên VPS | Baseline |
| Bubblewrap native non-root | Owner báo PASS, exit 0 | Codex sandbox qua systemd còn PENDING |
| Bubblewrap trong Docker | Owner báo FAIL khi tạo namespace dưới docker-default enforce, NoNewPrivs=1, Seccomp=2 và CapEff=0 | Bản runtime triển khai chuyển sang native |
| Cấu hình, build app và binary worker amd64 | PASS local | Chạy setup và Docker app trên VPS còn PENDING |
| Hai users, hai state riêng, Unix RPC và khóa tổng concurrency 1 | Code và Go tests kiểm tra allowlist, lock và job còn sót sau khi supervisor thoát | E2E trên systemd VPS còn PENDING |
| Codex read-only, workspace-write và cách ly marker giữa hai UID | Có probe thực thi qua CLI native | PENDING |
| Device login của hai tài khoản, JSONL smoke và resume cùng thread | Có lệnh nghiệm thu và kiểm tra parse event local | PENDING |
| Timeout, cancel, cgroup thu hồi tiến trình và audit | Có probe và điều kiện chờ cgroup rỗng | PENDING |
| CPU/RAM thực tế | Worker giới hạn 2 GiB, app giữ 256 MiB | PENDING số đo |
| UI shell 25 route và SQLite WAL | Checkpoint trước đó PASS local. Bản native giữ nguyên giao diện | Health trên VPS còn PENDING |

### Kiểm tra local

- `docker compose config --quiet` và `docker compose -f compose.yaml -f compose.vps.yaml config --quiet` với GID fixture.
- `docker compose build app` và `docker build --platform linux/amd64 --target worker-export --output type=local,dest=...` trên Docker Desktop.
- Image app chạy local với `GET /api/health` trả `{"sqlite":"available"}`; đường dẫn RPC worker qua HTTP app trả 404.
- `go test ./cmd/phase00-worker ./internal/phase00` trên Linux amd64. Các test kiểm tra RPC input, parse JSONL, giới hạn output và khóa tài nguyên.
- `bash -n scripts/setup-vps.sh` và cú pháp các khối shell trong runbook. Đã xác minh checksum và tên binary trong tarball chính thức của Codex 0.180.0.
- Sửa preflight để yêu cầu cả `bwrap (enforce)` và `unpriv_bwrap (enforce)`. `bash scripts/tests/setup-vps-apparmor.sh` PASS cả bảy ca fixture. Chờ chạy lại setup trên VPS.
- `systemd-analyze verify` trên Ubuntu 24.04 local chấp nhận unit socket và service. Chưa chạy các unit đó trên Ubuntu VPS đích.
- Đã tạo thử gói source VPS và xác nhận có worker, units, Compose overlay và setup. Bài thử local giữ nguyên AppArmor/Seccomp và không dùng quyền privileged.

### Điều kiện tiếp theo

Chạy [runbook VPS](docs/PHASE_00_VPS.md) từ bước setup. Sandbox FAIL chặn login, smoke và Phase 02. Nghiệm thu Phase 00 cần bằng chứng đủ trên VPS, bao gồm cleanup cgroup, audit và số đo tài nguyên. Giữ nguyên kernel, AppArmor và Seccomp hiện tại.

### Hồ sơ trước khi chuyển VPS

Checkpoint Docker Desktop xác nhận Go/SQLite, UI 25 route ở 1440×960, 834×1112 và 390×844. Trên DSM, Owner build được image nhưng Docker từ chối `NanoCPUs` trước khi chạy sandbox. Commit `7873d63` bỏ CPU CFS quota khỏi Compose. [Runbook DSM lịch sử](docs/PHASE_00_NAS.md).

## Phase 01 — IN PROGRESS

Giữ React/Vite, Tailwind/shadcn, Go/SQLite WAL và app health hiện có. Migrations nghiệp vụ, Owner setup/login, session/CSRF, SSE, queue và workflow thuộc các mốc đã định trong Roadmap. Checkpoint này chỉ triển khai Phase 00.
