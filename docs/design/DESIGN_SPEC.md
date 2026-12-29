# Design specification — xóm Agent v1.0

## Nguồn tham chiếu

4 board trong references/ là hình thiết kế đã duyệt. HTML trong prototype/ là bản diễn giải có thể thao tác. Giữ bố cục, màu sắc, mật độ và phong cách chung; ảnh có nhiều panel thu nhỏ nên kích thước thực tế được chuẩn hóa cho desktop và màn hình nhỏ. Không khẳng định pixel-perfect.

## Design tokens

| Token | Dark | Light |
|---|---|---|
| Background | #10111A | #F5F6FA |
| Sidebar | #141520 | #FFFFFF |
| Surface | #191B29 | #FFFFFF |
| Raised | #202334 | #EEF0F7 |
| Border | #2E3246 | #DCE0EB |
| Text | #F0F1FA | #172035 |
| Muted | #9FA5BB | #58647D |
| Primary | #7662F3 | #6653DC |
| Success | #21CFA5 | #008B69 |
| Warning | #F3B95D | #A76B12 |
| Danger | #FB7185 | #C93852 |

- Font: Inter / system sans-serif, title 27px, body 14px, label 12px.
- Radius: card 10px, control 7px, badges 5px.
- Spacing: 4/8/12/16/20/24/28px.
- Icon: Lucide outline, 17px default, 24px highlight.
- Main shell: sidebar 224px, topbar 65px, content max width 1580px.
- Desktop: 4 stat cards; dashboard 2 columns; team/projects up to 3 columns.
- Tablet <= 850px: sidebar icon-only; grids 2 cột hoặc 1 cột theo nội dung.
- Mobile <= 600px: overlay sidebar; card stack 1 cột; 2 stat cards; table/kanban cuộn ngang riêng, không cắt toàn trang.
- Dark mặc định, Light và System theme được lưu.

## Layout map (25 unique screens)

| Group | Layout | Path |
|---|---|---|
| Auth | Login | login.html |
| Auth | Initial Setup | setup.html |
| Workspace | Dashboard | dashboard.html |
| Workspace | Projects | projects.html |
| Workspace | Create Project | project-create.html |
| Workspace | Project Detail | project-detail.html |
| Workspace | Workflow Pipeline | pipeline.html |
| Agents | Agent Team | agents.html |
| Agents | Agent Detail & Instruction | agent-detail.html |
| Tasks | Task Board (Kanban/List) | tasks.html |
| Tasks | Task Detail | task-detail.html |
| Collaboration | Project Chat | chat.html |
| Development | Live Logs | logs.html |
| Development | File Explorer | files.html |
| Development | Source Code Viewer | source.html |
| Development | Git History & Diff | git.html |
| Development | Product Preview | preview.html |
| Owner | Approval Center | approvals.html |
| Owner | Approval Detail | approval-detail.html |
| System | AI Accounts | accounts.html |
| System | Runtime Monitoring | monitoring.html |
| System | System Settings | settings.html |
| System | Activity & Audit Logs | activity.html |
| System | Notifications | notifications.html |
| System | Backup & Restore | backup.html |

## Components to extract

AppShell, Sidebar, Topbar, PageHeader, StatCard, ProgressBar, StatusBadge, ProjectCard, AgentCard, TaskCard, BoardColumn, TimelineItem, Modal, Toast, FormField, ThemeSwitch, FileTree, CodePane, TerminalLog, PreviewFrame, ApprovalCard, AccountCard, SystemResourceCard.

## UI behavior and backend boundary

- Prototype state: localStorage; project creation, task create/move, task edits, chat messages, approval decisions, theme, configuration, account demo, backup.
- Task board hỗ trợ kéo thả desktop và select trạng thái để dùng trên mobile.
- Search Ctrl/Cmd+K: màn hình, dự án, task.
- Preview đổi Desktop / Tablet / Mobile.
- File viewer dùng sample code, không truy cập filesystem thật.
- Logs tĩnh có điều khiển demo, không phải SSE.
- Hai account độc lập. Label trạng thái phải đến từ CLI thật; không tự tính quota hoặc hiển thị credential.
- Không auto switch account nhằm vượt hạn mức, không trả phí fallback, không auto deploy.
- Authentication, permissions, review, runtime monitoring, quota/error handling, workspace isolation, pagination, live API phải triển khai và kiểm thử bằng backend thật.
- Loading/skeleton, empty, error, offline state được hoàn thiện khi nối API; không dùng prototype data như dữ liệu production.

## Acceptance criteria

1. Visual check 1440px PC, 834px iPad and 390px phone.
2. Compare visual shell, spacing, palette and hierarchy to both refs and prototype.
3. Preserve all 25 routes and primary navigation.
4. Replace localStorage mock data by API/state store when feature is implemented.
5. No fake successful deployment or fake login/AI run in production.
6. No exposure of Codex CLI, tokens, Docker socket, host filesystem, or root permissions.
7. Keyboard navigation and visible focus; accessible labels and readable contrast.
8. No unintended viewport overflow; test responsive tables/board separately.
