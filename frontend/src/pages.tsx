import { useEffect, useState, type FormEvent } from 'react';
import { Activity, Box, FolderOpen, Plus, RefreshCw } from 'lucide-react';
import { Brand, NasResources, ThemeSelect, type Theme } from './components/app-shell';
import { Button } from './components/ui/button';
import { readAudit, signIn, type AuditEvent, type Owner, type OwnerSession } from './owner-api';
import { dashboardStats, titles, type Route } from './routes';
import { Empty, PageHeader, Panel, RouteButton } from './page-layout';
import { Accounts, AgentDetail, Agents, LiveLogs, TaskDetail, Tasks } from './runtime-pages';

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

function Settings({ theme, setTheme, owner }: ThemeProps & { owner: Owner }) {
  return (
    <>
      <PageHeader title="System Settings" description="Thiết lập tài nguyên, bảo mật và giao diện xóm Agent." />
      <div className="grid two">
        <Panel title="Runtime">
          <div className="kv">
            <div><span>Giới hạn RAM mỗi worker</span><b>2 GiB</b></div>
            <div><span>Thực thi đồng thời</span><b>1</b></div>
          </div>
        </Panel>
        <Panel title="Bảo mật">
          <div className="kv">
            <div><span>Owner authentication</span><b>Đang bật</b></div>
            <div><span>Public Codex CLI</span><b>Tắt</b></div>
            <div><span>Paid API fallback</span><b>Tắt</b></div>
          </div>
        </Panel>
        <Panel title="Giao diện & Ngôn ngữ"><ThemeSelect theme={theme} setTheme={setTheme} /></Panel>
        <Panel title="Thông tin hệ thống">
          <div className="kv"><div><span>Workspace</span><b className="break-words min-w-0">{owner.workspace}</b></div></div>
        </Panel>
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
  chat: ['Conversation', 'Thành viên dự án'],
  git: ['Commit history', 'Changes'],
  approvals: ['Yêu cầu phê duyệt'],
  'approval-detail': ['Bản nghiệm thu', 'Quyết định', 'Thông tin'],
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

export function AuthStatus({ error, onRetry }: { error: boolean; onRetry: () => void }) {
  return (
    <main className="auth-shell">
      <section className="auth-card card">
        <Brand />
        {error ? (
          <><p role="alert">Không kết nối được dịch vụ xác thực.</p><Button onClick={onRetry}>Thử lại</Button></>
        ) : <p role="status">Đang kiểm tra phiên Owner…</p>}
      </section>
    </main>
  );
}

export function AuthPage({ route, onAuthenticated, onRetry }: {
  route: 'login' | 'setup';
  onAuthenticated: (session: OwnerSession) => void;
  onRetry: () => void;
}) {
  const setup = route === 'setup';
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = new FormData(event.currentTarget);
    const fields = setup ? ['workspace', 'name', 'email', 'password', 'setupCode'] : ['email', 'password'];
    const payload = Object.fromEntries(fields.map(name => [name, String(form.get(name) ?? '')]));
    setPending(true);
    setError('');
    try {
      onAuthenticated(await signIn(route, payload));
    } catch (cause) {
      setError(cause instanceof Error && cause.name === 'Error' ? cause.message : 'Không kết nối được dịch vụ xác thực.');
    } finally {
      setPending(false);
    }
  }
  return (
    <main className="auth-shell">
      <section className="auth-card card">
        <Brand />
        <PageHeader title={titles[route]} description={setup ? 'Thiết lập lần đầu cho xóm Agent.' : 'Owner workspace'} />
        <form onSubmit={submit}>
          <fieldset className="form m-0 border-0 p-0" disabled={pending}>
            {setup && <label className="field"><span>Tên hệ thống</span><input name="workspace" defaultValue="xóm Agent" maxLength={80} required /></label>}
            {setup && <label className="field"><span>Tên Owner</span><input name="name" autoComplete="name" maxLength={80} required /></label>}
            <label className="field"><span>Email</span><input name="email" type="email" autoComplete="username" maxLength={254} required /></label>
            <label className="field"><span>Mật khẩu</span><input name="password" type="password" autoComplete={setup ? 'new-password' : 'current-password'}
              minLength={setup ? 15 : undefined} maxLength={1024} required /></label>
            {setup && <label className="field"><span>Mã thiết lập</span><input name="setupCode" type="password" autoComplete="off" maxLength={43} required /></label>}
            <Button variant="primary" type="submit">{pending ? 'Đang xác thực…' : setup ? 'Hoàn tất thiết lập' : 'Vào workspace'}</Button>
          </fieldset>
        </form>
        {error && <div className="stack mt-3"><p role="alert">{error}</p><Button onClick={onRetry}>Kiểm tra lại</Button></div>}
      </section>
    </main>
  );
}

const auditLabels: Record<string, string> = {
  'owner.setup': 'Thiết lập Owner',
  'owner.login': 'Đăng nhập',
  'owner.login_failed': 'Đăng nhập thất bại',
  'owner.logout': 'Đăng xuất',
};

function ActivityPage() {
  const [events, setEvents] = useState<AuditEvent[]>();
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setError('');
    setEvents(undefined);
    readAudit(controller.signal).then(value => {
      if (!controller.signal.aborted) setEvents(value);
    }).catch(cause => {
      if (!controller.signal.aborted) setError(cause instanceof Error && cause.name === 'Error' ? cause.message : 'Không tải được nhật ký.');
    });
    return () => controller.abort();
  }, [attempt]);
  return (
    <>
      <PageHeader title={titles.activity} description="Theo dõi hoạt động và nhật ký bảo mật." />
      <div className="grid two">
        <Panel title="Hoạt động gần đây"><Empty>Chưa có hoạt động nghiệp vụ</Empty></Panel>
        <Panel title="Audit logs">
          {error ? <div className="stack"><p role="alert">{error}</p><Button onClick={() => setAttempt(value => value + 1)}>Thử lại</Button></div>
            : !events ? <p role="status">Đang tải nhật ký…</p>
            : events.length === 0 ? <Empty>Chưa có nhật ký xác thực</Empty>
            : <div className="table-wrap">
              <table>
                <thead><tr><th scope="col">Thời gian</th><th scope="col">Sự kiện</th></tr></thead>
                <tbody>{events.map(event => (
                  <tr key={event.id}><td>{new Date(event.occurredAt * 1000).toLocaleString('vi-VN')}</td><td>{auditLabels[event.action] ?? event.action}</td></tr>
                ))}</tbody>
              </table>
            </div>}
        </Panel>
      </div>
    </>
  );
}

export function WorkspacePage({ route, theme, setTheme, health, owner }: ThemeProps & {
  route: Exclude<Route, 'login' | 'setup'>; health: ReturnType<typeof useHealth>; owner: Owner;
}) {
  switch (route) {
    case 'dashboard': return <Dashboard status={health.status} />;
    case 'settings': return <Settings theme={theme} setTheme={setTheme} owner={owner} />;
    case 'activity': return <ActivityPage />;
    case 'accounts': return <Accounts />;
    case 'monitoring': return <Monitoring {...health} />;
    case 'project-create': return <ProjectCreate />;
    case 'tasks': return <Tasks />;
    case 'task-detail': return <TaskDetail />;
    case 'agents': return <Agents />;
    case 'agent-detail': return <AgentDetail />;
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
    case 'logs': return <LiveLogs />;
    default: return <PendingLayout route={route} />;
  }
}
