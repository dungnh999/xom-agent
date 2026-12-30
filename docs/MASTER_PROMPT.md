# xóm Agent — Personal AI Software Factory

> Cập nhật môi trường theo Owner. Phase 00 hiện triển khai trên VPS Ubuntu 24.04 LTS tại `/opt/xom-agent` với Codex native và app trong Docker. Các đoạn về DSM bên dưới ghi lại mục tiêu và checkpoint trước khi chuyển môi trường. Phạm vi nghiệp vụ V1 giữ nguyên. Xem [runbook VPS](PHASE_00_VPS.md).

Bạn là Senior Fullstack Engineer, Software Architect và UI/UX Engineer chịu trách nhiệm xây dựng hoàn chỉnh xóm Agent V1.

## 1. Mục tiêu

Xây dựng hệ thống quản lý đội AI Agent cá nhân có khả năng nghiên cứu, thiết kế, phát triển, kiểm thử và chuẩn bị thương mại hóa sản phẩm phần mềm.

Sử dụng Codex CLI làm AI runtime, ưu tiên sử dụng hạn mức ChatGPT hiện có, không tự phát sinh chi phí API.

Hệ thống phải hoạt động thực tế, không chỉ là dashboard mockup.

## 2. Hạ tầng thực tế

- NAS Synology DS220+.
- CPU Intel Celeron J4025, 2 cores, x86_64.
- RAM 10 GB.
- DSM 7.4.1.
- Container Manager / Docker Compose.
- NAS LAN: 192.168.1.4.
- Remote access: Tailscale.
- Deployment directory: /volume1/docker/xom-agent.
- Không yêu cầu VPS, MacBook hoặc Windows worker.
- Toàn bộ hệ thống chạy trên NAS.

## 3. Technology stack

- Frontend: React, TypeScript, Vite.
- UI: Tailwind CSS, shadcn/ui, Lucide Icons.
- Backend: Go.
- Database: SQLite WAL.
- Realtime: Server-Sent Events.
- AI runtime: Codex CLI.
- Terminal logs: xterm.js.
- Version control: Git.
- Deployment: Docker Compose.

Ưu tiên kiến trúc modular monolith, ít dependency, tiết kiệm CPU và RAM.

Không sử dụng Redis, PostgreSQL, Kubernetes hoặc microservices trong V1.

## 4. UI/UX — Yêu cầu bắt buộc

Đọc toàn bộ hình ảnh tham khảo trong docs/design/ trước khi xây dựng giao diện.

Bám sát thiết kế đã duyệt về màu sắc, bố cục, typography, spacing, sidebar, card, icon và visual hierarchy.

Không tự ý thay đổi phong cách giao diện.

Design system:

- Modern SaaS dashboard.
- Dark mode mặc định.
- Hỗ trợ Light Mode và System Mode.
- Indigo/Purple primary accent.
- Teal/Green cho trạng thái thành công.
- Sidebar có thể thu gọn.
- Topbar có global search, notification và profile.
- Responsive Desktop, iPad và Mobile.
- Hỗ trợ tiếng Việt và English.
- Có loading, skeleton, empty state, error state và offline state.
- Không sử dụng dữ liệu giả trong production.

## 5. Danh sách màn hình

Xây dựng đầy đủ:

1. Login và Initial Setup Wizard.
2. Dashboard Overview.
3. Projects List.
4. Create Project.
5. Project Detail.
6. Project Pipeline.
7. Agent Team.
8. Agent Detail và Instruction Editor.
9. Project Chat.
10. Task Board Kanban.
11. Task Detail.
12. Live Logs.
13. File Explorer.
14. Source Code Viewer.
15. Git Diff và Commit History.
16. Product Preview — Desktop, Tablet, Mobile.
17. Approval Center.
18. Approval Detail.
19. AI Accounts.
20. Runtime Monitoring.
21. Notifications.
22. System Settings.
23. Backup và Restore.
24. Activity và Audit Logs.

Mọi button, menu, form và action phải có chức năng thực tế hoặc hiển thị rõ trạng thái chưa hỗ trợ.

## 6. Đội Agent

Tạo 6 agent mặc định:

- Leader: phân tích yêu cầu, PRD, lập kế hoạch và điều phối.
- Research: nghiên cứu thị trường, đối thủ và cơ hội kinh doanh.
- Designer: UI/UX, design system, responsive layout.
- Developer: lập trình, build, migration, integration.
- QA & Security: kiểm thử, code review, security review.
- Growth: SEO, pricing, marketing và launch strategy.

Mỗi agent có:

- ID, tên, avatar, role.
- System instruction riêng.
- Workspace scope.
- Allowed tools.
- Timeout.
- Retry policy.
- Assigned AI account.
- Task history.
- Runtime status.
- Enable/disable.

Lưu instruction mặc định dưới dạng Markdown trong agents/.

## 7. Codex CLI Runtime

Thực hiện technical validation trước khi phát triển các tính năng phụ thuộc runtime.

Kiểm tra:

- Linux amd64 compatibility.
- Codex CLI installation.
- Supported ChatGPT login flow.
- codex exec --json.
- Sandbox compatibility trên Docker và DSM.
- Structured event parsing.
- Workspace read/write.
- Session resume nếu được phiên bản CLI hỗ trợ.
- Process cancellation.
- Timeout.
- CPU và RAM consumption.

Backend Go phải quản lý Codex process trực tiếp bằng argument arrays, không ghép chuỗi shell từ input người dùng.

Không expose Codex CLI ra Internet.

Không sử dụng --dangerously-bypass-approvals-and-sandbox làm giải pháp mặc định.

Nếu sandbox không tương thích, báo cáo blocker và đề xuất isolation an toàn trước khi tiếp tục.

## 8. Hai tài khoản ChatGPT

Hỗ trợ cấu hình tối đa 2 AI accounts trong V1.

Mỗi tài khoản có:

- Account ID.
- Display name.
- Authentication status.
- Isolated CODEX_HOME.
- Assigned agents.
- Active sessions.
- Last activity.
- Login/re-authentication action.
- Logout action.
- Usage limit status nếu CLI cung cấp.

Phân công mặc định:

Account 01:
- Leader.
- Developer.

Account 02:
- Research.
- Designer.
- QA & Security.
- Growth.

Cho phép người dùng thay đổi phân công.

Không chia sẻ credential giữa hai tài khoản.

Không tự động chuyển tài khoản nhằm vượt giới hạn sử dụng.

Khi gặp rate limit hoặc quota exhaustion, pause task liên quan và thông báo người dùng.

Không giả lập số token hoặc quota còn lại nếu Codex CLI không cung cấp dữ liệu.

Không bật paid API fallback.

## 9. Workflow Engine

Hỗ trợ ba loại project:

- Clone & Improve: phân tích sản phẩm tham khảo và xây dựng implementation độc lập.
- Build from Idea: phát triển từ ý tưởng.
- Existing Project: nâng cấp source code hiện có.

Workflow mặc định:

Owner Request
→ Leader Initial Analysis
→ Research
→ Leader PRD & Planning
→ Owner Plan Approval
→ Designer
→ Owner Design Approval
→ Developer
→ QA & Security
→ Developer Fix Loop
→ Growth
→ Owner Release Approval
→ Release.

Giới hạn vòng lặp tự sửa lỗi mặc định: 3.

Hỗ trợ task dependencies, priority, cancellation, retry, pause, resume và manual reassignment.

Task queue phải persistent và có khả năng phục hồi sau khi container restart.

Không tự triển khai production khi chưa được Owner phê duyệt.

## 10. Project Workspace

Mỗi project có thư mục riêng:

workspaces/{project-id}/
- source/
- docs/
- artifacts/
- logs/
- previews/

Các artifact chính:

- PRD.md
- MARKET_RESEARCH.md
- ROADMAP.md
- TASKS.json
- DESIGN_SYSTEM.md
- ARCHITECTURE.md
- QA_REPORT.md
- SECURITY_REPORT.md
- GROWTH_PLAN.md
- RELEASE_NOTES.md

Tích hợp Git, diff, commit history và checkpoint.

Không cho phép agent truy cập workspace của project khác khi không được cấp quyền.

## 11. Runtime Configuration

Mặc định:

- max_concurrent_agents: 1
- maximum_configurable_agents: 2
- memory_limit: 4 GB
- cpu_limit: 1.5 cores
- max_retries: 3
- paid_api_fallback: false
- auto_restart: true

Cho phép điều chỉnh trong System Settings.

Theo dõi tài nguyên thực tế trước khi tăng concurrency.

Khi tài nguyên vượt ngưỡng an toàn, tạm dừng việc nhận task mới.

## 12. Security

- Single-owner authentication.
- Secure session cookies.
- CSRF protection.
- Input validation.
- Path traversal protection.
- Command injection protection.
- Credential isolation.
- Secret redaction trong logs.
- Audit logs.
- Không chạy agent bằng root.
- Không chạy privileged container.
- Không mount Docker socket vào agent runtime.
- Không mount toàn bộ filesystem NAS.
- Preview chỉ truy cập trong mạng được phép.
- Không public AI runtime.
- Không sao chép trái phép source code, branding hoặc tài sản độc quyền của sản phẩm tham khảo. Với phần mềm proprietary, tạo giao diện có bản sắc riêng, không tạo bản sao y hệt nếu không có quyền.
- Không dùng tài khoản của người khác khi chưa được phép; xác thực qua quy trình chính thức.

## 13. Roadmap

### Phase 00 — Technical Validation

Cài đặt và kiểm tra Codex CLI trong môi trường Linux Docker tương thích NAS.

Tạo script validation và hướng dẫn chạy trên Synology.

Kiểm tra authentication, sandbox, JSON events và workspace.

Đây là phase bắt buộc trước khi xác nhận runtime hoạt động.

### Phase 01 — Foundation

Khởi tạo repository, Go backend, React frontend, SQLite migrations, Docker Compose và authentication.

Tạo application shell đúng design đã duyệt.

### Phase 02 — Agent Runtime

Xây dựng process manager, AI accounts, persistent queue, event streaming, agent configuration và task execution.

### Phase 03 — Workflow

Xây dựng project lifecycle, task dependencies, approval gates, QA fix loop và restart recovery.

### Phase 04 — Full UI

Hoàn thiện toàn bộ màn hình, kết nối API thật, responsive và Light/Dark Mode.

### Phase 05 — Developer Workspace

File explorer, source viewer, Git integration, logs, artifacts và product preview an toàn.

### Phase 06 — Production Hardening

Security, resource limits, backup, restore, unit tests, integration tests và Playwright E2E.

### Phase 07 — NAS Deployment

Build production image, tạo Docker Compose production, deployment guide và health checks.

### Phase 08 — Real Product Validation

Chạy thử một dự án Micro SaaS nhỏ qua toàn bộ workflow từ yêu cầu đến release approval.

## 14. Repository structure

- apps/web/
- cmd/server/
- internal/api/
- internal/auth/
- internal/agents/
- internal/accounts/
- internal/runtime/
- internal/workflow/
- internal/projects/
- internal/tasks/
- internal/approvals/
- internal/storage/
- internal/security/
- migrations/
- agents/
- scripts/
- tests/
- docs/design/
- docs/architecture/
- docker/
- docker-compose.yml
- .env.example
- README.md
- AGENTS.md
- ROADMAP.md
- PROGRESS.md

## 15. Quy tắc thực hiện

- Đọc source hiện tại trước khi thay đổi.
- Không ghi đè tài liệu và ảnh thiết kế đã duyệt.
- Ưu tiên triển khai nhanh nhưng phải chạy thật.
- Không tạo mock backend thay thế chức năng production.
- Không tự ý thay đổi technology stack.
- Không yêu cầu người dùng xác nhận những quyết định kỹ thuật nhỏ.
- Chỉ hỏi khi có blocker, credential, security risk hoặc quyết định ảnh hưởng phạm vi sản phẩm.
- Sau mỗi phase, chạy test, build và cập nhật PROGRESS.md.
- Không đánh dấu hoàn thành nếu chưa kiểm thử.
- Kiểm tra giao diện bằng browser và so sánh với ảnh thiết kế.
- Không tự nhận đã kiểm tra NAS nếu chưa thực sự chạy trên NAS.

## 16. Bắt đầu ngay

Không chỉ trả lời bằng kế hoạch.

Hãy trực tiếp:

1. Kiểm tra repository và ảnh thiết kế.
2. Tạo AGENTS.md, ROADMAP.md và PROGRESS.md.
3. Thực hiện Phase 00.
4. Tạo Dockerfile và Docker Compose tối thiểu để kiểm tra Codex CLI.
5. Cung cấp chính xác các lệnh tôi cần chạy trên NAS.
6. Xây dựng application shell và foundation nếu không phụ thuộc blocker runtime.
7. Tiếp tục các phase đã đủ điều kiện mà không chờ xác nhận không cần thiết.

Mục tiêu ưu tiên: sớm có phiên bản chạy thực tế trên NAS, sau đó hoàn thiện toàn bộ UI và workflow theo thiết kế đã duyệt.

---

## Phụ lục — Checkpoint hiện tại (29/12/2026)

Đây là Master Prompt tổng hợp từ yêu cầu đã thống nhất, bổ sung checkpoint để không làm lại công việc đã hoàn thành. Đọc docs/design/CODEX_UI_HANDOFF.md, DESIGN_SPEC.md, prototype và bốn ảnh tham chiếu. Bộ thiết kế thực tế có 25 layout (Login và Initial Setup là hai route tách biệt). Không thiết kế lại, không xóa hoặc ghi đè phần đã triển khai.

Theo báo cáo Codex do Owner cung cấp:
- App shell React TypeScript/Tailwind/shadcn đã kiểm tra 25 route ở 1440×960, 834×1112, 390×844.
- Go và SQLite đã chạy trên Docker Desktop; /api/health trả {"sqlite":"available"}.
- Codex CLI 0.180.0 đã khởi động bằng UID 1000, volume xác thực riêng cho hai tài khoản.
- Bubblewrap không tạo được namespace trên Docker Desktop.
- Chưa xác thực hoặc nghiệm thu Codex CLI runtime trên Synology DS220+.

Hành động tiếp theo:

1. Đọc repository hiện tại. Đối chiếu tài liệu và các thay đổi đã có với Master Prompt; bổ sung AGENTS.md, ROADMAP.md và PROGRESS.md nếu chưa có. Giữ nguyên công việc đã hoàn thành.
2. Phase 00: ghi trạng thái PARTIAL / NAS VALIDATION PENDING. Kiểm tra docs/PHASE_00_NAS.md và compose hiện tại. Không thay đổi sandbox hoặc quyền hệ thống để lách lỗi.
3. Hướng dẫn Owner đồng bộ đúng source lên NAS (không copy credential, .env chứa secret, node_modules hay volume auth), chạy và thu kết quả sandbox trước. Nếu sandbox FAIL, dừng smoke test có đăng nhập, báo blocker và đề xuất phương án cách ly được đánh giá an toàn; không tự cấp privileged, root hoặc socket.
4. Nếu sandbox PASS, thực hiện login chính thức cho Account 01, check, smoke và xác nhận structured events, workspace isolation, timeout/cancellation, tài nguyên. Sau đó kiểm thử Account 02 bằng CODEX_HOME riêng. Không yêu cầu Owner gửi credential hoặc auth.json qua chat; mọi log phải redact secret.
5. Chỉ đánh dấu Phase 00 PASS khi có bằng chứng đầy đủ trên NAS. Docker Desktop PASS không thay thế DSM validation. Có thể tiếp tục Phase 01 phần foundation độc lập, không đánh dấu các runtime-dependent feature hoàn thành khi còn blocker.
6. Sau mỗi checkpoint, cập nhật PROGRESS.md, liệt kê PASS/FAIL/PENDING, lệnh đã chạy và bước tiếp theo để Owner dễ nghiệm thu.
