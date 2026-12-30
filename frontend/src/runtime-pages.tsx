import { KeyRound, Plus, Users } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { Button } from './components/ui/button';
import { Dialog, DialogContent, DialogTrigger } from './components/ui/dialog';
import { Empty, PageHeader, Panel, RouteButton } from './page-layout';
import { titles } from './routes';
import { projectLink, projectTasksLink, useHashID } from './route-state';

type Agent = { id: string; name: string; instruction: string; enabled: boolean; timeout: number; mockupTimeout: number; accountId: string };
type TaskSummary = { id: string; projectId?: string; agentId: string; accountId: string; title: string; state: string; code: string; attempt: number };
type Task = TaskSummary & { prompt: string; output: string; timeout: number; startedMs: number; durationMs: number; serverMs: number; workerJob: string; recoveryRetry?: boolean };
type Event = { id: number; taskId: string; accountId: string; subject?: string; state: string; code: string; occurredAt: number };
type Account = {
  id: string; enabled: boolean; status: string; checkedAt?: number; sandboxReady?: boolean;
  taskId?: string; taskTitle?: string; lastError?: string; quota?: QuotaSnapshot; canResume: boolean; holdVersion: number;
  busy: boolean; quotaRefreshing?: boolean;
};
type QuotaSnapshot = { readAtMillis: number; usageAllowed?: boolean; windows?: QuotaWindow[] };
type QuotaWindow = {
  bucket: string; window: string; planType?: string; usedPercent: number; remainingPercent: number;
  windowDurationMins: number | null; resetsAt: number | null;
};

const runtimeURL = '/api/runtime/';
const stateLabel: Record<string, string> = {
  queued: 'Chờ chạy', dispatching: 'Đang chuyển', running: 'Đang chạy', cancelling: 'Đang hủy',
  paused: 'Tạm dừng', passed: 'Hoàn tất', failed: 'Thất bại', timed_out: 'Quá thời hạn', cancelled: 'Đã hủy',
  account_enabled: 'Đã bật tài khoản', account_disabled: 'Đã tắt tài khoản',
  account_paused: 'Đã tạm dừng tài khoản', account_resumed: 'Owner xác nhận tiếp tục',
  account_check_requested: 'Đã yêu cầu kiểm tra', worker_offline: 'Mất kết nối Worker', worker_reconnected: 'Worker đã kết nối lại',
  account_auth_changed: 'Trạng thái xác thực thay đổi',
  account_auto_resumed: 'Đã tự tiếp tục sau xác nhận quota',
  agent_account_assigned: 'Đã phân công tài khoản cho Agent', project_account_assigned: 'Đã cập nhật tài khoản dự án',
  task_failover: 'Đã chuyển lượt lỗi hạ tầng',
};
const codeLabel: Record<string, string> = {
  sandbox_required: 'Worker cần kiểm tra sandbox trước khi chạy.',
  sandbox_failed: 'Sandbox lỗi. Kiểm tra worker trước khi chạy lại.',
  containment_failed: 'Chưa xác nhận thu hồi tiến trình. Kiểm tra worker.',
  chatgpt_login_required: 'Cần xác thực ChatGPT cho Worker được phân công.',
  usage_limited: 'ChatGPT báo giới hạn sử dụng.',
  deadline: 'Đã hết thời gian chạy.',
  cancel_requested: 'Owner yêu cầu hủy.',
  plan_revision_requested: 'Owner yêu cầu sửa kế hoạch.',
  worker_interrupted: 'Worker đã bị gián đoạn.',
  worker_rejected_request: 'Worker từ chối yêu cầu. Kiểm tra phiên bản Worker trên VPS rồi chạy lại.',
  invalid_mockup: 'Designer trả về dữ liệu mockup không hợp lệ. Hãy chạy lại task.',
  invalid_static_source: 'Kiểm tra cấu trúc và dung lượng source trước khi chạy lại task.',
  project_build_failed: 'Build hoặc test thất bại. Xem Build Logs trong Workspace.',
  runner_unavailable: 'Môi trường build cách ly chưa sẵn sàng hoặc đã quá thời hạn.',
  static_build_failed: 'Kiểm tra hoặc lưu checkpoint thất bại.',
  invalid_input: 'Kiểm tra lại dữ liệu đã nhập.',
  not_found: 'Không tìm thấy dữ liệu.',
  project_not_found: 'Không tìm thấy dự án.',
  state_conflict: 'Trạng thái hiện tại không cho phép thao tác này.',
  queue_full: 'Hàng đợi đã đầy.',
  account_resumed: 'Đã tiếp tục theo xác nhận của Owner.',
  account_auto_resumed: 'App Server xác nhận tài khoản được phép tiếp tục.',
  worker_offline: 'Mất kết nối Worker. Đang chờ đối soát lượt chạy.',
  inherit_agent: 'Theo tài khoản của Agent.',
  task_failover: 'Lượt cũ đã được xác nhận gián đoạn. Lượt mới sử dụng tài khoản đã phân công.',
  authenticated: 'Đã xác thực',
  login_required: 'Cần đăng nhập',
  unknown: 'Chưa xác minh',
};
const describe = (code: string) => codeLabel[code] ?? code;

async function readError(response: Response) {
  const payload = await response.json().catch(() => null);
  return codeLabel[payload?.code] ?? 'Không kết nối được runtime.';
}

export async function mutate(path: string, payload: object = {}, method = 'POST') {
  const response = await fetch(runtimeURL + path, {
    method,
    headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
    body: JSON.stringify(payload),
    signal: AbortSignal.timeout(8000),
  });
  if (!response.ok) throw new Error(await readError(response));
}

function useQuery<T>(path: string, live = false, poll = 0) {
  const [data, setData] = useState<T>();
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    let request: AbortController | undefined;
    let reload: number | undefined;
    async function load() {
      request?.abort();
      const current = new AbortController();
      request = current;
      try {
        const response = await fetch(runtimeURL + path, {
          cache: 'no-store', signal: AbortSignal.any([current.signal, AbortSignal.timeout(6000)]),
        });
        if (!response.ok) throw new Error(await readError(response));
        const result: T = await response.json();
        if (!current.signal.aborted) {
          setData(result);
          setError('');
        }
      } catch (cause) {
        if (!current.signal.aborted) setError(cause instanceof Error ? cause.message : 'Không tải được runtime.');
      }
    }
    void load();
    const events = live ? new EventSource(runtimeURL + 'events') : undefined;
    if (events) {
      events.onmessage = () => {
        if (reload !== undefined) return;
        reload = window.setTimeout(() => { reload = undefined; void load(); }, 200);
      };
    }
    const timer = poll ? window.setInterval(load, poll) : undefined;
    return () => {
      request?.abort();
      events?.close();
      window.clearTimeout(reload);
      window.clearInterval(timer);
    };
  }, [path, refresh, live, poll]);
  return { data, error, reload: () => setRefresh(value => value + 1) };
}

function QueryStatus({ error, onRetry }: { error: string; onRetry: () => void }) {
  return error
    ? <div className="stack"><p role="alert">{error}</p><Button onClick={onRetry}>Thử lại</Button></div>
    : <p role="status">Đang tải…</p>;
}

function TaskBadge({ state }: { state: string }) {
  const color = state === 'passed' ? 'green' : state === 'failed' || state === 'timed_out' ? 'red'
    : state === 'paused' ? 'amber' : 'purple';
  return <span className={`badge ${color}`}><i className="dot" />{stateLabel[state] ?? state}</span>;
}

function NewTask({ agents, onCreated, projectId }: { agents: Agent[]; onCreated: () => void; projectId?: string }) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  return (
    <Dialog open={open} onOpenChange={value => { setOpen(value); setError(''); }}>
      <DialogTrigger asChild><Button variant="primary" disabled={!agents.length}><Plus className="icon" />Task mới</Button></DialogTrigger>
      <DialogContent title="Task mới">
        <form className="form" onSubmit={async event => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          setPending(true);
          setError('');
          try {
            await mutate('tasks', { ...Object.fromEntries(form), projectId });
            setOpen(false);
            onCreated();
          } catch (cause) {
            setError((cause as Error).message);
          } finally {
            setPending(false);
          }
        }}>
          <label className="field"><span>Tiêu đề</span><input name="title" required maxLength={120} /></label>
          <label className="field"><span>Agent</span><select name="agentId" required>{agents.map(agent =>
            <option key={agent.id} value={agent.id}>{agent.name}</option>)}</select></label>
          <label className="field"><span>Yêu cầu</span><textarea name="prompt" required rows={5} maxLength={8192} /></label>
          {error && <p role="alert">{error}</p>}
          <Button type="submit" variant="primary" disabled={pending}>Đưa vào hàng đợi</Button>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function Tasks({ project }: { project?: { id: string; name: string } }) {
  const [list, setList] = useState(false);
  const path = project ? `tasks?projectId=${encodeURIComponent(project.id)}` : 'tasks';
  const tasks = useQuery<TaskSummary[]>(path, true, 10_000);
  const agents = useQuery<Agent[]>('agents');
  const columns = [
    { label: 'To do', color: 'dim', states: ['queued', 'paused'] },
    { label: 'In progress', color: 'purple', states: ['dispatching', 'running', 'cancelling'] },
    { label: 'Done', color: 'green', states: ['passed', 'failed', 'timed_out', 'cancelled'] },
  ];
  const agentName = (id: string) => agents.data?.find(agent => agent.id === id)?.name ?? id;
  const detail = (id: string) => `#task-detail?id=${id}`;
  return (
    <>
      <PageHeader title={titles.tasks} description={project?.name ?? 'Quản lý nhiệm vụ và chuyển giao giữa các agent.'}>
        {project && <Button asChild><a href={projectLink(project.id)}>Chi tiết dự án</a></Button>}
        <NewTask agents={agents.data?.filter(agent => agent.enabled) ?? []} onCreated={tasks.reload} projectId={project?.id} />
      </PageHeader>
      <div className="filters">
        <Button aria-pressed={!list} variant={!list ? 'primary' : 'default'} onClick={() => setList(false)}>Kanban</Button>
        <Button aria-pressed={list} variant={list ? 'primary' : 'default'} onClick={() => setList(true)}>Danh sách</Button>
      </div>
      {agents.error && <QueryStatus error={agents.error} onRetry={agents.reload} />}
      {(!tasks.data || tasks.error) ? <QueryStatus error={tasks.error} onRetry={tasks.reload} />
        : list ? (
          <div className="table-wrap"><table>
            <thead><tr>{['Mã', 'Tiêu đề', 'Agent', 'Trạng thái', 'Lượt'].map(label => <th key={label} scope="col">{label}</th>)}</tr></thead>
            <tbody>{tasks.data.length === 0 ? <tr><td colSpan={5}>Chưa có dữ liệu nhiệm vụ</td></tr>
              : tasks.data.map(task => <tr key={task.id}>
                <td className="mono">{task.id.slice(0, 8)}</td><td><a href={detail(task.id)}>{task.title}</a></td>
                <td>{agentName(task.agentId)}</td><td><TaskBadge state={task.state} /></td><td>{task.attempt}</td>
              </tr>)}</tbody>
          </table></div>
        ) : (
          <div className="kanban" tabIndex={0} aria-label="Bảng Kanban">
            {columns.map(column => {
              const items = tasks.data?.filter(task => column.states.includes(task.state)) ?? [];
              return <section className="column" key={column.label}>
                <div className="column-head"><i className={`dot ${column.color}`} />{column.label}</div>
                {items.length === 0 ? <Empty /> : <div className="stack">
                  {items.map(task => <article className="card pad min-w-0" key={task.id}>
                    <a className="break-words" href={detail(task.id)}><b>{task.title}</b></a>
                    <div className="row between mt-2"><small>{agentName(task.agentId)}</small><TaskBadge state={task.state} /></div>
                  </article>)}
                </div>}
              </section>;
            })}
          </div>
        )}
    </>
  );
}

export function TaskDetail() {
  const id = useHashID();
  return id ? <SelectedTask key={id} id={id} />
    : <><PageHeader title={titles['task-detail']} description="Chọn nhiệm vụ trong Task Board." /><RouteButton to="tasks">Task Board</RouteButton></>;
}

function duration(seconds: number) {
  return [Math.floor(seconds / 60), seconds % 60].map(n => String(n).padStart(2, '0')).join(':');
}

function TaskClock({ task }: { task: Task }) {
  const live = task.startedMs > 0 && ['running', 'cancelling'].includes(task.state);
  const [now, setNow] = useState(task.serverMs);
  useEffect(() => {
    if (!live) return;
    const received = performance.now();
    setNow(task.serverMs);
    const tick = window.setInterval(() => setNow(task.serverMs + performance.now() - received), 1000);
    return () => window.clearInterval(tick);
  }, [live, task.serverMs]);
  const elapsed = live ? Math.max(0, now - task.startedMs) : task.durationMs;
  const deadline = task.startedMs + task.timeout * 1000;
  return <div className="stack tabular-nums">
    <span>Giới hạn Worker {duration(task.timeout)} (phút:giây)</span>
    {task.startedMs > 0 && <>
      <span>Đã chạy {live || elapsed > 0 ? duration(Math.floor(elapsed / 1000)) : '—'}</span>
      <span>Thời hạn <time dateTime={new Date(deadline).toISOString()}>{new Date(deadline).toLocaleString('vi-VN')}</time></span>
      {live && now >= deadline && <small>Đang chờ kết quả Worker hoặc bước build riêng.</small>}
    </>}
    {task.state !== 'queued' && <small className="break-all">Job ID {task.workerJob}</small>}
  </div>;
}

function SelectedTask({ id }: { id: string }) {
  const query = useQuery<Task>(`tasks/${encodeURIComponent(id)}`, true, 10_000);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const task = query.data;
  async function change(action: 'cancel' | 'retry' | 'failover', payload: object = {}) {
    setPending(true);
    setError('');
    try {
      await mutate(`tasks/${encodeURIComponent(id)}/${action}`, payload);
      query.reload();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <PageHeader title={titles['task-detail']} description={task?.title ?? 'Trạng thái và kết quả nhiệm vụ.'}>
        {task?.projectId
          ? <Button asChild><a href={projectTasksLink(task.projectId)}>Task Board</a></Button>
          : <RouteButton to="tasks">Task Board</RouteButton>}
      </PageHeader>
      {(!task || query.error) ? <QueryStatus error={query.error} onRetry={query.reload} /> : <div className="stack">
        {task.output && <Panel title="Kết quả"><div className="whitespace-pre-wrap break-words leading-relaxed">{task.output}</div></Panel>}
        <div className="grid two">
        <Panel title="Mô tả"><p className="whitespace-pre-wrap break-words">{task.prompt}</p></Panel>
        <Panel title="Thuộc tính">
          <div className="stack">
            <TaskBadge state={task.state} />
            <TaskClock task={task} />
            {task.code && task.code !== 'ok' && <p>{describe(task.code)}</p>}
            <small>Agent {task.agentId} · Account {task.accountId} · Lượt {task.attempt}</small>
            {task.recoveryRetry && <small>Research đã hết hạn ở 120 giây. Bạn còn một lượt chạy lại sau cập nhật trên dự án này.</small>}
            <div className="actions">
              {['queued', 'dispatching', 'running', 'paused'].includes(task.state) &&
                <Button disabled={pending} onClick={() => change('cancel')}>Hủy task</Button>}
              {(task.attempt < 4 || task.recoveryRetry) && ['paused', 'failed', 'timed_out', 'cancelled'].includes(task.state) &&
                !['usage_limited', 'chatgpt_login_required'].includes(task.code) &&
                <Button disabled={pending} onClick={() => change('retry')}>Chạy lại</Button>}
              {task.attempt < 4 && task.state === 'failed' && task.code === 'worker_interrupted' &&
                <Button disabled={pending} onClick={() => change('failover', { accountId: task.accountId === '01' ? '02' : '01' })}>
                  Chạy trên tài khoản mới đã phân công
                </Button>}
              {task.state === 'paused' && ['usage_limited', 'chatgpt_login_required'].includes(task.code) &&
                <RouteButton to="accounts">Mở AI Accounts</RouteButton>}
            </div>
            {error && <p role="alert">{error}</p>}
          </div>
        </Panel>
        </div>
      </div>}
    </>
  );
}

export function Agents() {
  const agents = useQuery<Agent[]>('agents');
  return (
    <>
      <PageHeader title={titles.agents} description="Sáu vai trò Agent và tài khoản được phân công." />
      {!agents.data || agents.error ? <QueryStatus error={agents.error} onRetry={agents.reload} />
        : <div className="grid three">{agents.data.map(agent => (
          <article className="card pad stack" key={agent.id}>
            <div className="row between"><span className="avatar square"><Users className="icon" /></span>
              <span className={`badge ${agent.enabled ? 'green' : 'amber'}`}>{agent.enabled ? 'Đang bật' : 'Đã tắt'}</span></div>
            <h2>{agent.name}</h2><small>ChatGPT Account {agent.accountId}</small>
            <small>Timeout {duration(agent.timeout)}{agent.id === 'designer' && ` · Mockup ${duration(agent.mockupTimeout)}`}</small>
            <a className="btn" href={`#agent-detail?id=${agent.id}`}>Cấu hình</a>
          </article>
        ))}</div>}
    </>
  );
}

export function AgentDetail() {
  const id = useHashID();
  const agents = useQuery<Agent[]>('agents');
  const agent = agents.data?.find(value => value.id === id);
  return (
    <>
      <PageHeader title={titles['agent-detail']} description={agent?.name ?? 'Chọn vai trò để cấu hình.'}>
        <RouteButton to="agents">Agent Team</RouteButton>
      </PageHeader>
      {(!agents.data || agents.error) ? <QueryStatus error={agents.error} onRetry={agents.reload} />
        : agent ? <AgentEditor key={agent.id} agent={agent} />
        : <Empty>Chưa chọn Agent</Empty>}
    </>
  );
}

function AgentEditor({ agent }: { agent: Agent }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [saved, setSaved] = useState(false);
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    setBusy(true);
    setError('');
    setSaved(false);
    try {
      await mutate(`agents/${agent.id}`, {
        mockupTimeout: agent.id === 'designer' ? Number(fields.get('mockupTimeout')) : undefined,
        instruction: fields.get('instruction'), timeout: Number(fields.get('timeout')), enabled: fields.has('enabled'),
      }, 'PUT');
      setSaved(true);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return <div className="grid two">
    <Panel title="Instruction Editor">
      <form className="form" onSubmit={save} onChange={() => setSaved(false)}>
        <label className="field"><span>Chỉ dẫn</span><textarea name="instruction" defaultValue={agent.instruction} required rows={8} maxLength={4096} /></label>
        <label className="field"><span>Timeout (giây)</span><input name="timeout" type="number" defaultValue={agent.timeout} required min={15} max={1800} /></label>
        {agent.id === 'designer' && <label className="field"><span>Timeout tạo và sửa mockup (giây)</span>
          <input name="mockupTimeout" type="number" defaultValue={agent.mockupTimeout} required min={15} max={1800} /></label>}
        <small>15–1.800 giây. Áp dụng khi Worker nhận lượt mới, kể cả task đang chờ và lượt chạy lại.</small>
        <label className="row"><input type="checkbox" name="enabled" defaultChecked={agent.enabled} /> Bật Agent</label>
        <Button variant="primary" type="submit" disabled={busy}>Lưu cấu hình</Button>
        {saved && <p role="status">Đã lưu cấu hình.</p>}
        {error && <p role="alert">{error}</p>}
      </form>
    </Panel>
    <div className="stack">
      <Panel title="Tài khoản Agent">
        <AccountAssignment path={`agents/${encodeURIComponent(agent.id)}/account`} initial={agent.accountId} />
      </Panel>
      <Panel title="Quyền hạn"><p>Trả kết quả văn bản trong sandbox read-only. Tối đa ba lượt chạy lại theo yêu cầu Owner.</p></Panel>
    </div>
  </div>;
}

export function AccountAssignment({ path, initial, inherit = false }: { path: string; initial: string; inherit?: boolean }) {
  const [accountId, setAccountId] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [saved, setSaved] = useState(false);
  async function save(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      await mutate(path, { accountId }, 'PUT');
      setSaved(true);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return <form className="form" onSubmit={save}>
    <label className="field"><span>Tài khoản cho task mới</span>
      <select value={accountId} disabled={busy} onChange={event => { setAccountId(event.target.value); setSaved(false); }}>
        {inherit && <option value="">Theo Agent</option>}
        <option value="01">ChatGPT Account 01</option><option value="02">ChatGPT Account 02</option>
      </select>
    </label>
    <Button type="submit" disabled={busy}>Lưu phân công</Button>
    {saved && <p role="status">Đã lưu phân công.</p>}
    {error && <p role="alert">{error}</p>}
  </form>;
}

const accountLabels: Record<string, string> = {
  ready: 'Sẵn sàng', running: 'Đang chạy', quota_limited: 'Hết quota', login_required: 'Cần đăng nhập',
  offline: 'Ngoại tuyến', disabled: 'Đã tắt', checking: 'Đang kiểm tra',
};

const vietnamTime = new Intl.DateTimeFormat('vi-VN', {
  timeZone: 'Asia/Ho_Chi_Minh', dateStyle: 'short', timeStyle: 'medium',
});

function quotaWindowLabel(item: QuotaWindow) {
  const minutes = item.windowDurationMins;
  if (minutes === null) return item.window === 'primary' ? 'Cửa sổ chính' : 'Cửa sổ phụ';
  if (minutes % 1440 === 0) return `${minutes / 1440} ngày`;
  if (minutes % 60 === 0) return `${minutes / 60} giờ`;
  return `${minutes} phút`;
}

function countdownLabel(seconds: number) {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor(seconds / 3600) % 24;
  const minutes = Math.floor(seconds / 60) % 60;
  if (days > 0) return `Còn ${days} ngày ${hours} giờ ${minutes} phút`;
  return `Còn ${hours} giờ ${minutes} phút ${seconds % 60} giây`;
}

const planLabels: Record<string, string> = {
  free: 'Free', go: 'Go', plus: 'Plus', pro: 'Pro', team: 'Team', business: 'Business',
  enterprise: 'Enterprise', edu: 'Edu',
};

function QuotaWindows({ quota }: { quota?: QuotaSnapshot }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const interval = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(interval);
  }, []);
  if (!quota || now - quota.readAtMillis >= 120_000 || !quota.windows?.length) {
    return <p><strong>Quota</strong> · Unknown</p>;
  }
  return <div className="stack">
    <h3>Cửa sổ quota</h3>
    <small>Đọc lúc {vietnamTime.format(quota.readAtMillis)} (giờ Việt Nam)</small>
    <ul className="list m-0 list-none p-0">
      {quota.windows.map(item => {
        const seconds = item.resetsAt === null ? null : Math.max(0, Math.ceil(item.resetsAt - now / 1000));
        return <li key={`${item.bucket}:${item.window}`} className="card pad">
          <div className="row between">
            <strong>{quotaWindowLabel(item)}</strong>
            <small className="break-all">{item.bucket === 'codex' ? 'Codex' : item.bucket}</small>
          </div>
          {item.planType && <small>Gói {planLabels[item.planType] ?? item.planType}</small>}
          <p>Đã dùng {item.usedPercent}% · Còn {item.remainingPercent}%</p>
          <small>{item.resetsAt === null ? 'Reset: Unknown' : `Reset lúc ${vietnamTime.format(item.resetsAt * 1000)} (giờ Việt Nam)`}</small>
          {seconds !== null && <p>{seconds === 0 ? 'Đang chờ dữ liệu mới' : countdownLabel(seconds)}</p>}
        </li>;
      })}
    </ul>
  </div>;
}

function AccountCard({ id }: { id: string }) {
  const account = useQuery<Account>(`accounts/${id}`, false, 4000);
  const agents = useQuery<Agent[]>('agents');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [confirmedVersion, setConfirmedVersion] = useState<number>();
  const data = account.data;
  const confirmed = confirmedVersion !== undefined && confirmedVersion === data?.holdVersion;
  async function update(action: 'check' | 'resume' | 'toggle') {
    setBusy(true);
    setError('');
    try {
      if (action === 'toggle') await mutate(`accounts/${id}`, { enabled: !data?.enabled }, 'PUT');
      else await mutate(`accounts/${id}/${action}`, action === 'resume' ? { confirmed, holdVersion: confirmedVersion } : {});
      setConfirmedVersion(undefined);
      account.reload();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return <Panel title={`ChatGPT Account ${id}`}>
    {(!data || account.error) ? <QueryStatus error={account.error} onRetry={account.reload} /> : <div className="stack">
      <div className="row"><span className="avatar square"><KeyRound className="icon" /></span>
        <span className={`badge ${data.status === 'ready' ? 'green' : 'amber'}`} role="status">{accountLabels[data.status]}</span>
        {data.quotaRefreshing && <small>Đang cập nhật quota</small>}</div>
      <div className="kv">
        <div><span>Runtime</span><b>Codex CLI · Worker {id}</b></div>
        <div><span>Sandbox</span><b>{data.sandboxReady ? 'Đã kiểm tra' : 'Chưa xác nhận'}</b></div>
        <div><span>Lần kiểm tra xác thực</span><b>{data.checkedAt ? new Date(data.checkedAt * 1000).toLocaleString('vi-VN') : 'Chưa có'}</b></div>
        <div><span>Agent mặc định</span><b className="min-w-0 break-words">{agents.data ? agents.data.filter(agent => agent.accountId === id).map(agent => agent.name).join(', ') || 'Chưa phân công' : 'Chưa có dữ liệu'}</b></div>
        {data.taskId && <div><span>Task hiện tại</span><a className="underline break-words" href={`#task-detail?id=${encodeURIComponent(data.taskId)}`}>{data.taskTitle}</a></div>}
        {data.lastError && <div><span>Lỗi gần nhất</span><b>{describe(data.lastError)}</b></div>}
      </div>
      {data.enabled && <QuotaWindows quota={data.quota} />}
      <div className="actions">
        <Button disabled={busy || !data.enabled || data.busy || !!data.taskId} onClick={() => void update('check')}>Kiểm tra</Button>
        <Button disabled={busy || !!data.taskId || data.busy} onClick={() => void update('toggle')}>{data.enabled ? 'Tắt tài khoản' : 'Bật tài khoản'}</Button>
      </div>
      {(data.status === 'quota_limited' || data.canResume) && <div className="stack">
        <label className="row"><input type="checkbox" checked={confirmed} onChange={event => setConfirmedVersion(event.target.checked ? data.holdVersion : undefined)} />
          <span>Tôi đã xác nhận tài khoản có thể chạy lại trong ChatGPT hoặc Codex.</span>
        </label>
        <Button disabled={busy || !confirmed || !data.canResume} onClick={() => void update('resume')}>Tiếp tục hàng đợi</Button>
      </div>}
      {error && <p role="alert">{error}</p>}
    </div>}
  </Panel>;
}

export function Accounts() {
  return <>
    <PageHeader title={titles.accounts} description="Quản lý hai Worker native. Tổng cộng một task chạy đồng thời." />
    <div className="grid account-grid">
      <AccountCard id="01" /><AccountCard id="02" />
    </div>
    <p className="muted mt-4">Đăng nhập và đăng xuất trong terminal VPS của từng Worker. Hạn mức và credits quản lý trong ChatGPT hoặc Codex.</p>
  </>;
}

export function LiveLogs() {
  const [status, setStatus] = useState('Đang kết nối…');
  const [events, setEvents] = useState<Event[]>([]);
  useEffect(() => {
    const stream = new EventSource(runtimeURL + 'events');
    stream.onopen = () => setStatus('Đã kết nối');
    stream.onerror = () => setStatus('Mất kết nối. Đang thử lại…');
    stream.onmessage = message => {
      try {
        const event: Event = JSON.parse(message.data);
        setEvents(current => current.some(item => item.id === event.id) ? current : [...current.slice(-99), event]);
      } catch {
        setStatus('Không đọc được sự kiện.');
      }
    };
    return () => stream.close();
  }, []);
  return <>
    <PageHeader title={titles.logs} description="Nhật ký trạng thái từ hàng đợi Codex CLI." />
    <p role="status" className="muted">{status}</p>
    <div className="card terminal placeholder-terminal">
      {events.length ? events.map(event => (
        <p key={event.id}>{new Date(event.occurredAt * 1000).toLocaleTimeString('vi-VN')} · Worker {event.accountId}{(event.taskId || event.subject) ? ` · ${(event.taskId || event.subject)?.slice(0, 8)}` : ''} · {stateLabel[event.state] ?? event.state}
          {event.code ? ` · ${describe(event.code)}` : ''}</p>
      )) : <p>Chưa có sự kiện task.</p>}
    </div>
  </>;
}
