import { useEffect, useState, type ReactNode } from 'react';
import { Activity, Box, FolderOpen, KeyRound, Plus, RefreshCw } from 'lucide-react';
import { Brand, NasResources, ThemeSelect, type Theme } from './components/app-shell';
import { Button } from './components/ui/button';
import { dashboardStats, titles, type Route } from './routes';

function PageHeader({ title, description, children }: { title: string; description: string; children?: ReactNode }) {
  return (
    <div className="page-head">
      <div><h1>{title}</h1><p>{description}</p></div>
      {children && <div className="actions">{children}</div>}
    </div>
  );
}

function Panel({ title, children, action }: { title: string; children: ReactNode; action?: ReactNode }) {
  return (
    <section className="card pad min-w-0">
      <div className="card-head"><h2>{title}</h2>{action}</div>
      {children}
    </section>
  );
}

function Empty({ children = 'Chưa có dữ liệu' }: { children?: ReactNode }) {
  return <div className="empty">{children}</div>;
}

function RouteButton({ to, children, primary = false }: { to: Route; children: ReactNode; primary?: boolean }) {
  return <Button asChild variant={primary ? 'primary' : 'default'}><a href={`#${to}`}>{children}</a></Button>;
}

type Health = 'loading' | 'online' | 'offline' | 'error';

export function useHealth() {
  const [status, setStatus] = useState<Health>('loading');
  const [request, setRequest] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      setStatus('offline');
      controller.abort();
    }, 5000);
    async function check() {
      try {
        const response = await fetch('/api/health', { signal: controller.signal, cache: 'no-store' });
        if (controller.signal.aborted) return;
        if (response.status === 503) {
          setStatus('error');
          return;
        }
        if (!response.ok || !response.headers.get('Content-Type')?.includes('application/json')) {
          setStatus('offline');
          return;
        }
        const data: unknown = await response.json();
        if (!controller.signal.aborted) {
          setStatus(data && typeof data === 'object' && 'sqlite' in data && data.sqlite === 'available'
            ? 'online' : 'error');
        }
      } catch {
        if (!controller.signal.aborted) setStatus('offline');
      } finally {
        window.clearTimeout(timer);
      }
    }
    void check();
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [request]);

  return {
    status,
    refresh: () => {
      setStatus('loading');
      setRequest(value => value + 1);
    },
  };
}

const healthLabel: Record<Health, string> = {
  loading: 'Đang kiểm tra',
  online: 'SQLite hoạt động',
  offline: 'Không kết nối được API',
  error: 'SQLite không khả dụng',
};

function HealthBadge({ status }: { status: Health }) {
  return <span className={`badge ${status === 'online' ? 'green' : 'amber'}`} role="status"><i className="dot" />{healthLabel[status]}</span>;
}

function Dashboard({ status }: { status: Health }) {
  return (
    <>
      <PageHeader title="Dashboard" description="Tổng quan đội Agent và tiến độ công việc.">
        <RouteButton to="project-create" primary><Plus className="icon" />Dự án mới</RouteButton>
      </PageHeader>
      <div className="grid stats">
        {dashboardStats.map(([title, Icon, color]) => (
          <article className="card stat" key={title}>
            <span className={`stat-icon ${color}`}><Icon className="icon lg" /></span>
            <small>{title}</small><div className="value">—</div><small>Chưa có dữ liệu</small>
          </article>
        ))}
      </div>
      <div className="grid dashboard-grid mt-4">
        <div className="stack">
          <Panel title="Tiến độ công việc"><div className="panel-min"><Empty>Chưa có số liệu tiến độ</Empty></div></Panel>
          <Panel title="Dự án đang hoạt động" action={<RouteButton to="projects">Xem tất cả</RouteButton>}><Empty>Chưa có dữ liệu dự án</Empty></Panel>
        </div>
        <div className="stack">
          <Panel title="Đội Agent" action={<RouteButton to="agents">Xem đội</RouteButton>}><Empty>Chưa có trạng thái agent</Empty></Panel>
          <Panel title="Tài nguyên NAS" action={<RouteButton to="monitoring">Chi tiết</RouteButton>}>
            <div className="row between"><b>NASDEV · DS220+</b><small>Chưa xác minh</small></div>
            <NasResources />
          </Panel>
          <Panel title="Hoạt động gần đây" action={<RouteButton to="activity">Tất cả</RouteButton>}>
            <Empty>Chưa có nhật ký hoạt động</Empty>
          </Panel>
          <div><HealthBadge status={status} /></div>
        </div>
      </div>
    </>
  );
}

function Accounts() {
  return (
    <>
      <PageHeader title="AI Accounts" description="Quản lý hai tài khoản ChatGPT độc lập cho Codex CLI." />
      <div className="grid two">
        {(['01', '02']).map((id) => (
          <article key={id} className="card pad stack">
            <div className="row between">
              <div className="row"><span className="avatar square large"><KeyRound className="icon lg" /></span>
                <div><h2>ChatGPT Account {id}</h2><small>{id === '01' ? 'Development' : 'Research / QA'}</small></div>
              </div>
              <span className="badge amber"><i className="dot" />Chưa xác minh</span>
            </div>
            <div className="kv">
              <div><span>Runtime</span><b>Codex CLI</b></div>
              <div><span>Quota</span><b>Unknown</b></div>
              <div><span>Session</span><b>Chưa có dữ liệu</b></div>
            </div>
          </article>
        ))}
      </div>
      <div className="grid two mt-4">
        <Panel title="Cấu hình sử dụng"><Empty>Phase 00 xác thực từng tài khoản qua terminal NAS.</Empty></Panel>
        <Panel title="Thông tin bảo mật"><div className="kv"><div><span>Paid API fallback</span><b>Tắt</b></div></div></Panel>
      </div>
    </>
  );
}

function Monitoring({ status, refresh }: ReturnType<typeof useHealth>) {
  return (
    <>
      <PageHeader title="Runtime Monitoring" description="Tài nguyên NAS và trạng thái thực thi.">
        <Button onClick={refresh} disabled={status === 'loading'}><RefreshCw className="icon" />Làm mới</Button>
      </PageHeader>
      <div className="grid stats">
        {['CPU', 'RAM', 'Storage', 'Sessions'].map(label => (
          <article className="card stat" key={label}>
            <span className="stat-icon green"><Activity className="icon" /></span>
            <small>{label}</small><div className="value">—</div><small>Chưa có dữ liệu</small>
          </article>
        ))}
      </div>
      <div className="grid two mt-4">
        <Panel title="Sử dụng tài nguyên"><NasResources /></Panel>
        <Panel title="Thông tin hệ thống"><HealthBadge status={status} /></Panel>
      </div>
    </>
  );
}

type ThemeProps = { theme: Theme; setTheme: (theme: Theme) => void };

function Settings({ theme, setTheme }: ThemeProps) {
  return (
    <>
      <PageHeader title="System Settings" description="Thiết lập tài nguyên, bảo mật và giao diện xóm Agent." />
      <div className="grid two">
        <Panel title="Runtime">
          <div className="kv">
            <div><span>Giới hạn mỗi Codex smoke</span><b>1.5 cores · 2 GB</b></div>
            <div><span>Môi trường</span><b>Phase 00</b></div>
          </div>
        </Panel>
        <Panel title="Bảo mật">
          <div className="kv">
            <div><span>Owner authentication</span><b>Chưa khả dụng</b></div>
            <div><span>Public Codex CLI</span><b>Tắt</b></div>
            <div><span>Paid API fallback</span><b>Tắt</b></div>
          </div>
        </Panel>
        <Panel title="Giao diện & Ngôn ngữ"><ThemeSelect theme={theme} setTheme={setTheme} /></Panel>
        <Panel title="Thông tin máy chủ"><Empty>Chưa có dữ liệu từ NAS</Empty></Panel>
        <Panel title="Dữ liệu & Backup">
          <div className="actions"><RouteButton to="backup">Backup & Restore</RouteButton><RouteButton to="activity">Audit Logs</RouteButton></div>
        </Panel>
      </div>
    </>
  );
}

function ProjectCreate() {
  return (
    <>
      <PageHeader title="Tạo dự án mới" description="Khởi tạo sản phẩm và giao yêu cầu cho đội Agent.">
        <RouteButton to="projects">Danh sách dự án</RouteButton>
      </PageHeader>
      <div className="grid two">
        <Panel title="Loại dự án">
          <fieldset disabled className="form m-0 border-0 p-0">
            <div className="choice-grid">
              {[
                ['Clone & Improve', 'Cải tiến theo yêu cầu'],
                ['Build from Idea', 'Phát triển từ ý tưởng mới'],
                ['Existing Project', 'Nâng cấp source có sẵn'],
              ].map(([title, detail]) => (
                <label className="choice" key={title}>
                  <input type="radio" name="kind" /><b>{title}</b><small>{detail}</small>
                </label>
              ))}
            </div>
            <label className="field"><span>Tên dự án *</span><input /></label>
            <label className="field"><span>URL tham khảo / Repository</span><input type="url" /></label>
            <label className="field"><span>Yêu cầu sản phẩm *</span><textarea rows={4} /></label>
            <label className="field"><span>Chế độ vận hành</span><select><option>Semi-auto</option><option>Manual</option><option>Auto build</option></select></label>
            <Button variant="primary">Tạo dự án</Button>
          </fieldset>
          <p className="muted mt-3">Tính năng tạo dự án sẽ mở khi API workspace khả dụng.</p>
        </Panel>
        <Panel title="Đội Agent"><Empty>Chưa có dữ liệu agent</Empty></Panel>
      </div>
    </>
  );
}

function Tasks() {
  const [list, setList] = useState(false);
  return (
    <>
      <PageHeader title="Task Board" description="Quản lý nhiệm vụ và chuyển giao giữa các agent.">
        <Button variant="primary" disabled><Plus className="icon" />Task mới</Button>
      </PageHeader>
      <div className="filters">
        <Button aria-pressed={!list} variant={!list ? 'primary' : 'default'} onClick={() => setList(false)}>Kanban</Button>
        <Button aria-pressed={list} variant={list ? 'primary' : 'default'} onClick={() => setList(true)}>Danh sách</Button>
      </div>
      {list ? (
        <div className="table-wrap">
          <table>
            <thead><tr>{['Mã', 'Tiêu đề', 'Agent', 'Trạng thái', 'Ưu tiên'].map(label => <th key={label} scope="col">{label}</th>)}</tr></thead>
            <tbody><tr><td colSpan={5}>Chưa có dữ liệu nhiệm vụ</td></tr></tbody>
          </table>
        </div>
      ) : (
        <div className="kanban" tabIndex={0} aria-label="Bảng Kanban">
          {([['To do', 'dim'], ['In progress', 'purple'], ['Done', 'green']]).map(([label, color]) => (
            <section className="column" key={label}><div className="column-head"><i className={`dot ${color}`} />{label}</div><Empty /></section>
          ))}
        </div>
      )}
    </>
  );
}

function Preview() {
  const [device, setDevice] = useState('desktop');
  return (
    <>
      <PageHeader title="Product Preview" description="Xem thử giao diện sản phẩm trên nhiều thiết bị.">
        <Button variant="primary" disabled>Gửi nghiệm thu</Button>
      </PageHeader>
      <div className="card pad">
        <div className="filters">
          {['desktop', 'tablet', 'mobile'].map(value => (
            <Button key={value} aria-pressed={value === device} variant={value === device ? 'primary' : 'default'}
              className="capitalize" onClick={() => setDevice(value)}>{value}</Button>
          ))}
        </div>
        <div className={`preview-placeholder ${device}`}><Empty>Chưa có bản build để xem trước</Empty></div>
      </div>
    </>
  );
}

const pendingLayouts = {
  'project-detail': ['Thông tin dự án', 'Tiến độ dự án', 'Pipeline (Workflow)'],
  pipeline: ['Workflow', 'Điểm phê duyệt', 'Chính sách QA'],
  agents: ['Đội Agent'],
  'agent-detail': ['Thông tin agent', 'Giới hạn hoạt động', 'Instruction Editor', 'Quyền hạn'],
  'task-detail': ['Mô tả', 'Thuộc tính', 'Tiêu chí nghiệm thu', 'Artifact'],
  chat: ['Conversation', 'Thành viên dự án'],
  git: ['Commit history', 'Changes'],
  approvals: ['Yêu cầu phê duyệt'],
  'approval-detail': ['Bản nghiệm thu', 'Quyết định', 'Thông tin'],
  activity: ['Hoạt động gần đây', 'Audit logs'],
  notifications: ['Thông báo công việc'],
  backup: ['Tạo bản sao lưu', 'Khôi phục dữ liệu'],
} as const;

function PendingLayout({ route }: { route: keyof typeof pendingLayouts }) {
  const sections = pendingLayouts[route];
  return (
    <>
      <PageHeader title={titles[route]} description="Chưa kết nối API cho màn hình này." />
      {(['project-detail', 'pipeline'] as const).some(value => value === route) && (
        <nav className="filters" aria-label="Điều hướng dự án">
          {([['project-detail', 'Tổng quan'], ['pipeline', 'Pipeline'], ['tasks', 'Tasks'], ['chat', 'Chat'],
            ['files', 'Files'], ['logs', 'Logs'], ['preview', 'Preview']] as const).map(([to, label]) => (
            <RouteButton key={to} to={to} primary={to === route}>{label}</RouteButton>
          ))}
        </nav>
      )}
      <div className={sections.length > 1 ? 'grid two' : 'stack'}>
        {sections.map(title => <Panel title={title} key={title}><Empty /></Panel>)}
      </div>
    </>
  );
}

export function AuthPage({ route }: { route: 'login' | 'setup' }) {
  const setup = route === 'setup';
  return (
    <main className="auth-shell">
      <section className="auth-card card">
        <Brand />
        <PageHeader title={titles[route]} description={setup ? 'Thiết lập lần đầu cho xóm Agent trên NAS.' : 'Owner workspace'} />
        <fieldset className="form m-0 border-0 p-0" disabled>
          {setup && <label className="field"><span>Tên hệ thống</span><input defaultValue="xóm Agent" /></label>}
          {setup && <label className="field"><span>Tên Owner</span><input /></label>}
          <label className="field"><span>Email</span><input type="email" /></label>
          <label className="field"><span>Mật khẩu</span><input type="password" /></label>
          <Button variant="primary">{setup ? 'Hoàn tất thiết lập' : 'Vào workspace'}</Button>
        </fieldset>
        <p className="muted mt-3">Xác thực Owner chưa khả dụng trong Phase 00.</p>
        <div className="actions mt-3"><RouteButton to={setup ? 'login' : 'setup'}>{titles[setup ? 'login' : 'setup']}</RouteButton></div>
      </section>
    </main>
  );
}

export function WorkspacePage({ route, theme, setTheme, health }: ThemeProps & {
  route: Exclude<Route, 'login' | 'setup'>; health: ReturnType<typeof useHealth>;
}) {
  switch (route) {
    case 'dashboard': return <Dashboard status={health.status} />;
    case 'settings': return <Settings theme={theme} setTheme={setTheme} />;
    case 'accounts': return <Accounts />;
    case 'monitoring': return <Monitoring {...health} />;
    case 'project-create': return <ProjectCreate />;
    case 'tasks': return <Tasks />;
    case 'preview': return <Preview />;
    case 'projects': return (
      <>
        <PageHeader title="Projects" description="Quản lý tất cả sản phẩm đang phát triển.">
          <RouteButton to="project-create" primary><Plus className="icon" />Dự án mới</RouteButton>
        </PageHeader>
        <Panel title="Dự án"><Empty><Box className="icon lg" /> Chưa có dữ liệu dự án</Empty></Panel>
      </>
    );
    case 'files':
    case 'source': return (
      <>
        <PageHeader title={titles[route]} description="Tệp và mã nguồn trong workspace.">
          <RouteButton to="git">Git history</RouteButton>
          <RouteButton to={route === 'files' ? 'source' : 'files'}>{route === 'files' ? 'Source viewer' : 'File Explorer'}</RouteButton>
        </PageHeader>
        <div className="card split-files">
          <aside className="tree"><h2><FolderOpen className="icon" /> Workspace</h2><p className="muted">Chưa có workspace</p></aside>
          <div className="pad"><Empty>Chưa chọn tệp</Empty></div>
        </div>
      </>
    );
    case 'logs': return (
      <>
        <PageHeader title="Live Logs" description="Nhật ký thực thi Codex CLI theo thời gian thực." />
        <div className="card terminal placeholder-terminal"><p>Chưa có stream log.</p></div>
      </>
    );
    default: return <PendingLayout route={route} />;
  }
}
