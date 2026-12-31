import { InteractivePreview, readReference, type ReviewImage } from './interactive-preview';
import { FolderOpen, Plus } from 'lucide-react';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Button } from './components/ui/button';
import { Dialog, DialogClose, DialogContent, DialogTrigger } from './components/ui/dialog';
import { DesignMockup, type Mockup, type PreviewDevice } from './design-mockup';
import { Empty, PageHeader, Panel, RouteButton } from './page-layout';
import { projectLink, projectTasksLink, useHashID } from './route-state';
import { AccountAssignment, Tasks } from './runtime-pages';
import { titles } from './routes';

const kinds = {
  clone_improve: ['Clone & Improve', 'Cải tiến theo yêu cầu'],
  idea: ['Build from Idea', 'Phát triển từ ý tưởng mới'],
  existing: ['Existing Project', 'Nâng cấp source có sẵn'],
} as const;
const modes = { semi_auto: 'Semi-auto', manual: 'Manual', auto_build: 'Auto build' } as const;
type Summary = {
  id: string; name: string; kind: keyof typeof kinds; status: string; createdAt: number;
};
type Project = Summary & { mode: keyof typeof modes; referenceUrl: string; requirements: string; accountId?: string };
type Page = { items: Summary[]; next?: string };
const created = (value: number) => new Date(value * 1000).toLocaleString('vi-VN');

const messages: Record<string, string> = {
  invalid_project: 'Kiểm tra tên, yêu cầu và URL HTTP(S) của dự án.',
  project_not_found: 'Không tìm thấy dự án.',
  invalid_cursor: 'Trang này đã thay đổi. Hãy quay lại danh sách đầu.',
  owner_required: 'Phiên Owner đã hết hạn. Vui lòng đăng nhập lại.',
  state_conflict: 'Trạng thái đã thay đổi hoặc Agent cần được bật. Hãy tải lại và kiểm tra.',
  queue_full: 'Hàng đợi đã đầy. Hãy thử lại khi có chỗ trống.',
  invalid_input: 'Kiểm tra lại dữ liệu đã nhập.',
};

async function requestProject(path: string, options: RequestInit = {}) {
  const response = await fetch('/api/projects' + path, { cache: 'no-store', ...options });
  if (!response.ok) {
    const error = await response.json().catch(() => null);
    throw new Error(messages[error?.code] ?? 'Không thể tải hoặc lưu dữ liệu dự án.');
  }
  return response;
}

async function loadProjectData<T>(path: string, options?: RequestInit): Promise<T> {
  return (await requestProject(path, options)).json();
}

function useProjects<T>(path: string, poll = 0) {
  const [result, setResult] = useState<{ path: string; data?: T; error?: string }>();
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    async function load() {
      const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]);
      try {
        const data = await loadProjectData<T>(path, { signal });
        if (!controller.signal.aborted) setResult({ path, data });
      } catch (cause) {
        if (!controller.signal.aborted) setResult({ path, error: (cause as Error).message });
      } finally {
        if (poll && !controller.signal.aborted) timer = window.setTimeout(load, poll);
      }
    }
    void load();
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [path, retry, poll]);
  return {
    data: result?.path === path ? result.data : undefined,
    error: result?.path === path ? result.error : undefined,
    reload: () => { setResult(undefined); setRetry(value => value + 1); },
  };
}

function LoadStatus({ error, reload }: { error?: string; reload: () => void }) {
  return error ? <div className="stack"><p role="alert">{error}</p><Button onClick={reload}>Thử lại</Button></div>
    : <p role="status">Đang tải dự án…</p>;
}

function Status({ value }: { value: string }) {
  const labels: Record<string, string> = {
    planning: 'Đang lập kế hoạch', designing: 'Đang thiết kế', design_ready: 'Đã có đề xuất thiết kế',
    design_approved: 'Đã duyệt thiết kế',
    developing: 'Developer đang triển khai', build_ready: 'Chờ duyệt bản build', qa_ready: 'Sẵn sàng bàn giao QA',
  };
  return <span className="badge amber"><i className="dot" />{labels[value] ?? value}</span>;
}

export function ProjectCreate() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const payload = Object.fromEntries(new FormData(event.currentTarget));
    setBusy(true);
    setError('');
    try {
      const result = await loadProjectData<Project>('', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
        body: JSON.stringify(payload),
        signal: AbortSignal.timeout(8000),
      });
      window.location.hash = projectLink(result.id);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Không thể tạo dự án.');
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <PageHeader title="Tạo dự án mới" description="Khởi tạo sản phẩm và xác định yêu cầu.">
        <RouteButton to="projects">Danh sách dự án</RouteButton>
      </PageHeader>
      <div className="grid two">
        <Panel title="Loại dự án">
          <form onSubmit={submit}>
            <fieldset disabled={busy} className="form m-0 border-0 p-0 min-w-0">
              <div className="choice-grid">
                {Object.entries(kinds).map(([kind, [label, detail]]) => (
                  <label className="choice" key={kind}>
                    <input type="radio" name="kind" value={kind} defaultChecked={kind === 'idea'} required />
                    <strong>{label}</strong><small>{detail}</small>
                  </label>
                ))}
              </div>
              <label className="field"><span>Tên dự án *</span><input name="name" required maxLength={120} /></label>
              <label className="field"><span>URL tham khảo / Repository</span>
                <input name="referenceUrl" type="url" maxLength={2048} placeholder="https://" />
              </label>
              <label className="field"><span>Yêu cầu sản phẩm *</span>
                <textarea name="requirements" required maxLength={4000} rows={4} />
              </label>
              <label className="field"><span>Chế độ vận hành</span>
                <select name="mode">{Object.entries(modes).map(([value, label]) =>
                  <option key={value} value={value}>{label}</option>)}</select>
              </label>
              {error && <p role="alert">{error}</p>}
              <Button type="submit" variant="primary">{busy ? 'Đang tạo…' : 'Tạo dự án'}</Button>
            </fieldset>
          </form>
        </Panel>
        <Panel title="Đội Agent"><Empty>Agent sẽ được phân công khi workflow được thiết lập.</Empty></Panel>
      </div>
    </>
  );
}

export function Projects() {
  const [pages, setPages] = useState(['']);
  const cursor = pages[pages.length - 1];
  const { data, error, reload } = useProjects<Page>(cursor ? `?after=${encodeURIComponent(cursor)}` : '');
  return (
    <>
      <PageHeader title={titles.projects} description="Quản lý tất cả sản phẩm đang phát triển.">
        <RouteButton to="project-create" primary><Plus className="icon" />Dự án mới</RouteButton>
      </PageHeader>
      {!data ? <LoadStatus error={error} reload={reload} /> : data.items.length === 0
        ? <Panel title="Dự án"><Empty>Chưa có dự án</Empty></Panel>
        : <div className="grid three">{data.items.map(project => (
          <a className="card project-card min-w-0" key={project.id} href={projectLink(project.id)}>
            <div className="row between"><span className="avatar square"><FolderOpen className="icon" /></span><Status value={project.status} /></div>
            <h2 className="break-words">{project.name}</h2>
            <p className="desc">{kinds[project.kind][0]}</p>
            <small>{created(project.createdAt)}</small>
          </a>
        ))}</div>}
      {(pages.length > 1 || data?.next) && <div className="actions mt-4">
        <Button disabled={pages.length === 1} onClick={() => setPages(pages.slice(0, -1))}>Trang trước</Button>
        <Button disabled={!data?.next} onClick={() => { if (data?.next) setPages([...pages, data.next]); }}>Trang sau</Button>
      </div>}
    </>
  );
}

export function ProjectDetail() {
  const id = useHashID();
  if (!id) return <>
    <PageHeader title={titles['project-detail']} description="Chọn dự án để xem chi tiết." />
    <RouteButton to="projects">Danh sách dự án</RouteButton>
  </>;
  return <SelectedProject key={id} id={id} />;
}

function SelectedProject({ id }: { id: string }) {
  const query = useProjects<Project>(`/${encodeURIComponent(id)}`);
  const p = query.data;
  return (
    <>
      <PageHeader title={titles['project-detail']} description={p?.name ?? 'Thông tin dự án'}>
        <RouteButton to="projects">Danh sách dự án</RouteButton>
      </PageHeader>
      {p && <ProjectNav id={p.id} current="overview" />}
      {!p ? <LoadStatus error={query.error} reload={query.reload} /> : <div className="grid two">
        <div className="stack">
          <Panel title="Thông tin dự án">
            <div className="kv">
              <div><span>Loại dự án</span><b>{kinds[p.kind][0]}</b></div>
              <div><span>Chế độ</span><b>{modes[p.mode]}</b></div>
              <div><span>Ngày tạo</span><b>{created(p.createdAt)}</b></div>
              {p.referenceUrl && <div><span>URL tham khảo</span><b className="min-w-0 break-all">{p.referenceUrl}</b></div>}
            </div>
          </Panel>
          <Panel title="Yêu cầu sản phẩm"><p className="whitespace-pre-wrap break-words">{p.requirements}</p></Panel>
        </div>
        <div className="stack">
          <Panel title="Tiến độ dự án"><Status value={p.status} /></Panel>
          <Panel title="Tài khoản dự án">
            <AccountAssignment path={`projects/${encodeURIComponent(p.id)}/account`} initial={p.accountId ?? ''} inherit />
          </Panel>
          <Panel title="Pipeline (Workflow)">
            <Button asChild><a href={pipelineLink(p.id)}>Mở Pipeline</a></Button>
          </Panel>
        </div>
      </div>}
    </>
  );
}

const pipelineLink = (id: string) => `#pipeline?id=${encodeURIComponent(id)}`;
const previewLink = (id: string) => `#preview?id=${encodeURIComponent(id)}`;
const taskLink = (id: string) => `#task-detail?id=${encodeURIComponent(id)}`;
const workspaceLink = (id: string, route: 'files' | 'source' | 'git' | 'preview') =>
  `#${route}?id=${encodeURIComponent(id)}${route === 'preview' ? '&view=product' : ''}`;

function ProjectNav({ id, current }: { id: string; current: 'overview' | 'pipeline' | 'preview' }) {
  return <nav className="filters" aria-label="Điều hướng dự án">
    <Button variant={current === 'overview' ? 'primary' : 'default'} asChild>
      <a href={projectLink(id)} aria-current={current === 'overview' ? 'page' : undefined}>Tổng quan</a>
    </Button>
    <Button variant={current === 'pipeline' ? 'primary' : 'default'} asChild>
      <a href={pipelineLink(id)} aria-current={current === 'pipeline' ? 'page' : undefined}>Pipeline</a>
    </Button>
    <Button asChild><a href={projectTasksLink(id)}>Tasks</a></Button>
    {['Chat', 'Logs'].map(label => (
      <Button key={label} disabled title="Chưa kết nối với dự án">{label}</Button>
    ))}
    <Button asChild><a href={workspaceLink(id, 'files')}>Files</a></Button>
    <Button variant={current === 'preview' ? 'primary' : 'default'} asChild>
      <a href={previewLink(id)} aria-current={current === 'preview' ? 'page' : undefined}>Preview</a>
    </Button>
  </nav>;
}

type Workflow = {
  stages: { step: number; id: string; agentId: string; title: string; state: string; accountId: string; blockReason?: string }[];
  plan: { state: 'waiting' | 'pending' | 'approved'; version?: string; output?: string };
};

const workflowLabels: Record<string, string> = {
  queued: 'Chờ chạy', dispatching: 'Đang chuyển', running: 'Đang chạy', passed: 'Hoàn tất',
  failed: 'Thất bại', timed_out: 'Quá thời hạn', paused: 'Tạm dừng', cancelling: 'Đang hủy', cancelled: 'Đã hủy',
};
const workflowAgents: Record<string, string> = { leader: 'Leader', research: 'Research', designer: 'Designer', developer: 'Developer' };
const workflowBlocks: Record<string, string> = {
  usage_limited: 'Hết quota', chatgpt_login_required: 'Cần đăng nhập',
  worker_offline: 'Worker ngoại tuyến', account_disabled: 'Tài khoản đã tắt',
};

export function ProjectPipeline() {
  const id = useHashID();
  return id ? <SelectedPipeline key={id} id={id} /> : <>
    <PageHeader title={titles.pipeline} description="Chọn dự án để mở Pipeline.">
      <RouteButton to="projects">Danh sách dự án</RouteButton>
    </PageHeader>
  </>;
}

function SelectedPipeline({ id }: { id: string }) {
  const path = `/${encodeURIComponent(id)}`;
  const project = useProjects<Project>(path);
  return project.data ? <PipelineView project={project.data} path={path + '/workflow'} /> : <>
    <PageHeader title={titles.pipeline} description="Workflow dự án">
      <RouteButton to="projects">Danh sách dự án</RouteButton>
    </PageHeader>
    <LoadStatus error={project.error} reload={project.reload} />
  </>;
}

function PipelineView({ project, path }: { project: Project; path: string }) {
  const query = useProjects<Workflow>(path, 3000);
  const [action, setAction] = useState(false);
  const [error, setError] = useState('');
  const [feedback, setFeedback] = useState('');
  const data = query.data;
  const designReady = data?.stages.some(stage => stage.step === 4 && stage.state === 'passed');
  async function submit(endpoint: 'start' | 'plan-review', payload: object = {}) {
    if (action) return;
    setAction(true);
    setError('');
    try {
      await requestProject(`${path}/${endpoint}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
        body: JSON.stringify(payload),
        signal: AbortSignal.timeout(8000),
      });
      setFeedback('');
      query.reload();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setAction(false);
    }
  }
  return <>
    <PageHeader title={titles.pipeline} description={project.name}>
      {data?.stages.length === 0 && project.mode !== 'manual' &&
        <Button variant="primary" disabled={action} onClick={() => void submit('start')}>Bắt đầu lập kế hoạch</Button>}
      {designReady && <Button variant="primary" asChild><a href={previewLink(project.id)}>Xem mockup thiết kế</a></Button>}
      <Button asChild><a href={workspaceLink(project.id, 'files')}>Developer Workspace</a></Button>
    </PageHeader>
    <ProjectNav id={project.id} current="pipeline" />
    {error && <p role="alert" className="mb-4">{error}</p>}
    {!data ? <LoadStatus error={query.error} reload={query.reload} /> :
      <div className="grid dashboard-grid">
        <Panel title="Workflow">
          {!data.stages.length ? <Empty>{project.mode === 'manual'
            ? 'Dự án Manual tạo task từ Task Board.' : 'Bắt đầu để chạy lần lượt ba bước lập kế hoạch.'}</Empty> :
            <ol className="pipeline m-0 list-none p-0">
              {data.stages.map((stage, index) => {
                const previous = data.stages[index - 1];
                let status = workflowLabels[stage.state] ?? stage.state;
                if (stage.state === 'queued' && previous && previous.state !== 'passed') status = 'Chờ bước trước';
                else if (stage.state === 'queued' && stage.agentId === 'designer' && data.plan.state !== 'approved') status = 'Chờ Owner duyệt';
                const flavor = stage.state === 'passed' ? 'done' :
                  ['dispatching', 'running'].includes(stage.state) ? 'running' : 'waiting';
                return <li key={stage.id} className={`stage ${flavor} flex-wrap`}>
                  <div className="list-body"><a href={taskLink(stage.id)}><strong>{stage.title}</strong></a>
                    <small>{workflowAgents[stage.agentId] ?? stage.agentId} · Account {stage.accountId}</small>
                    {stage.blockReason && <small className="amber">{workflowBlocks[stage.blockReason] ?? stage.blockReason}
                      {' · '}<a className="underline" href="#accounts">AI Accounts</a></small>}
                  </div>
                  <span className={`badge ${flavor === 'done' ? 'green' : flavor === 'running' ? 'purple' : ''}`}>{status}</span>
                </li>;
              })}
            </ol>}
        </Panel>
        <Panel title="Điểm phê duyệt">
          <div className="stack">
            <div className="row between"><strong>Kế hoạch sản phẩm</strong><span className={`badge ${data.plan.state === 'approved' ? 'green' : 'amber'}`}>
              {data.plan.state === 'approved' ? 'Đã duyệt' : data.plan.state === 'pending' ? 'Chờ Owner duyệt' : 'Chờ bản kế hoạch'}
            </span></div>
            {data.plan.output && <pre className="m-0 whitespace-pre-wrap break-words">{data.plan.output}</pre>}
            {data.plan.state === 'pending' && <form className="form" onSubmit={event => {
              event.preventDefault();
              if (feedback.trim()) void submit('plan-review', { decision: 'changes_requested', version: data.plan.version, feedback });
            }}>
              <label className="field"><span>Yêu cầu sửa kế hoạch</span>
                <textarea value={feedback} maxLength={250} onChange={event => setFeedback(event.target.value)} rows={3} />
              </label>
              <div className="actions">
                <Button type="button" variant="primary" disabled={action || !data.plan.output?.trim()}
                  onClick={() => void submit('plan-review', { decision: 'approved', version: data.plan.version })}>Duyệt kế hoạch</Button>
                <Button type="submit" disabled={action || !feedback.trim()}>Gửi yêu cầu sửa</Button>
              </div>
            </form>}
          </div>
        </Panel>
      </div>}
  </>;
}

type PreviewData = {
  designId?: string;
  designReady: boolean;
  taskId?: string;
  state?: string;
  version?: string;
  approved: boolean;
  busy: boolean;
  developerBusy: boolean;
  versions: { version: string; mockup: Mockup }[];
  revisions: { id: number; taskId: string; base: string; feedback: string; state: string; version?: string; references: number }[];
  decisions: { version: string; action: string; at: number }[];
};

const devices: { id: PreviewDevice; label: string }[] = [
  { id: 'desktop', label: 'Desktop' }, { id: 'tablet', label: 'Tablet' }, { id: 'mobile', label: 'Điện thoại' },
];

export function ProjectPreview() {
  const id = useHashID();
  return id ? <SelectedPreview key={id} id={id} /> : <>
    <PageHeader title={titles.preview} description="Mở một dự án để xem mockup.">
      <RouteButton to="projects">Danh sách dự án</RouteButton>
    </PageHeader>
  </>;
}

function SelectedPreview({ id }: { id: string }) {
  const path = `/${encodeURIComponent(id)}`;
  const project = useProjects<Project>(path);
  return project.data ? <PreviewView project={project.data} path={path + '/workflow'} /> : <>
    <PageHeader title={titles.preview} description="Mockup thiết kế" />
    <LoadStatus error={project.error} reload={project.reload} />
  </>;
}

const designActions: Record<string, string> = {
  approved: 'Đã duyệt', approval_invalidated: 'Hủy hiệu lực duyệt', selected: 'Đã chọn', revision_requested: 'Đã yêu cầu sửa',
};

function PreviewView({ project, path }: { project: Project; path: string }) {
  const query = useProjects<PreviewData>(path + '/mockup', 3000);
  const [device, setDevice] = useState<PreviewDevice>('desktop');
  const [shown, setShown] = useState('');
  const [compare, setCompare] = useState('');
  const [revisionBase, setRevisionBase] = useState('');
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const data = query.data;
  const versions = data?.versions ?? [];
  const primary = versions.find(item => item.version === (shown || data?.version));
  const secondary = versions.find(item => item.version === compare && compare !== primary?.version);
  const versionLabel = (version: string) => `Phiên bản ${versions.findIndex(item => item.version === version) + 1}`;
  const selected = versions.find(item => item.version === data?.version);
  const showingSelected = !!primary && primary === selected;
  const locked = pending || data?.busy || data?.developerBusy;

  async function submit(endpoint: 'mockup' | 'design-approval' | 'design-selection' | 'design-revision', payload: object = {}) {
    await requestProject(`${path}/${endpoint}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
      body: JSON.stringify(payload),
      signal: AbortSignal.timeout(15000),
    });
  }

  async function save(endpoint: 'mockup' | 'design-approval' | 'design-selection', payload: object = {}) {
    if (pending) return;
    setPending(true);
    setError('');
    try {
      await submit(endpoint, payload);
      if (endpoint === 'design-selection') setShown('');
      query.reload();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setPending(false);
    }
  }

  async function revise(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (locked || revisionBase !== data?.version) return;
    const form = new FormData(event.currentTarget);
    const feedback = String(form.get('feedback')).trim();
    const files = form.getAll('references').filter((file): file is File => file instanceof File && !!file.name);
    setError('');
    if (!feedback || new TextEncoder().encode(feedback).length > 2000) {
      setError('Nhập góp ý trong giới hạn 2.000 byte.');
      return;
    }
    if (files.length > 2 || files.some(file => file.size > 320 * 1024 ||
      !['image/png', 'image/jpeg'].includes(file.type))) {
      setError('Chọn tối đa 2 ảnh PNG hoặc JPEG, mỗi ảnh tối đa 320 KiB.');
      return;
    }
    setPending(true);
    try {
      const references = await Promise.all(files.map(readReference));
      await submit('design-revision', { version: revisionBase, feedback, references });
      setRevisionBase('');
      setShown('');
      query.reload();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setPending(false);
    }
  }

  return <>
    <PageHeader title={titles.preview} description={project.name}>
      {data?.designReady && !data.taskId &&
        <Button variant="primary" disabled={pending} onClick={() => void save('mockup')}>Tạo mockup</Button>}
      {data?.designReady && data.designId &&
        <Button asChild><a href={taskLink(data.designId)}>Đọc đề xuất</a></Button>}
      {showingSelected && primary && !data?.approved &&
        <Button variant="primary" disabled={locked} onClick={() => void save('design-approval', { version: data?.version })}>
          Duyệt {versionLabel(primary.version).toLowerCase()}
        </Button>}
      {data?.approved && data.version && <>
        <span className="badge green" role="status">Đã duyệt {versionLabel(data.version).toLowerCase()}</span>
        <Button variant="primary" asChild><a href={workspaceLink(project.id, 'files')}>Mở Developer Workspace</a></Button>
      </>}
    </PageHeader>
    <ProjectNav id={project.id} current="preview" />
    {!revisionBase && error && <p role="alert" className="mb-4">{error}</p>}
    {!data ? <LoadStatus error={query.error} reload={query.reload} /> : !primary || !selected ?
      <Panel title="Mockup thiết kế" action={data.taskId &&
        <Button asChild><a href={taskLink(data.taskId)}>Chi tiết task</a></Button>}>
        <Empty>{data.state ? <span role="status">{workflowLabels[data.state] ?? data.state}</span> :
          data.designReady ? 'Tạo mockup để xem bố cục từ đề xuất thiết kế.' : 'Chờ Designer hoàn tất đề xuất.'}</Empty>
      </Panel> :
      <div className="stack">
        <Panel title="Mockup thiết kế">
          <div className="filters">
            <label className="field"><span>Phiên bản đang xem</span>
              <select value={shown} onChange={event => setShown(event.target.value)}>
                <option value="">{versionLabel(selected.version)} · Đang chọn</option>
                {versions.filter(item => item.version !== data.version || item.version === shown).map(item =>
                  <option key={item.version} value={item.version}>{versionLabel(item.version)}</option>)}
              </select>
            </label>
            {versions.length > 1 && <label className="field"><span>So sánh với</span>
              <select value={secondary?.version ?? ''} onChange={event => setCompare(event.target.value)}>
                <option value="">Chọn phiên bản</option>
                {versions.filter(item => item.version !== primary.version).map(item =>
                  <option key={item.version} value={item.version}>{versionLabel(item.version)}</option>)}
              </select>
            </label>}
          </div>
          <div className="filters">
            {!showingSelected && <Button disabled={locked} onClick={() => void save('design-selection', {
              current: data.version, version: primary.version,
            })}>Chọn {versionLabel(primary.version).toLowerCase()}</Button>}
            <Dialog open={!!revisionBase} onOpenChange={open => {
              if (!pending) { setError(''); setRevisionBase(open ? data.version ?? '' : ''); }
            }}>
              {showingSelected && <DialogTrigger asChild><Button disabled={locked}>Yêu cầu chỉnh sửa mockup</Button></DialogTrigger>}
              <DialogContent title="Yêu cầu chỉnh sửa mockup">
                <form className="stack revision-form" onSubmit={revise}>
                  <p className="muted">{versionLabel(revisionBase)}{data.approved && ' · Gửi yêu cầu sẽ hủy hiệu lực duyệt hiện tại.'}</p>
                  <label className="field"><span>Góp ý cho Designer</span>
                    <textarea required name="feedback" rows={5} maxLength={2000} disabled={pending} />
                  </label>
                  <label className="field"><span>Ảnh tham khảo</span>
                    <input type="file" name="references" multiple accept="image/png,image/jpeg" disabled={pending}
                      aria-describedby="reference-limits" />
                  </label>
                  <p id="reference-limits" className="muted">Tối đa 2 ảnh PNG hoặc JPEG, mỗi ảnh 320 KiB và 2048 × 2048 px.</p>
                  {error && <p role="alert">{error}</p>}
                  {revisionBase !== data.version && <p role="status">Phiên bản đã thay đổi. Hãy mở lại yêu cầu.</p>}
                  <div className="actions">
                    <DialogClose asChild><Button type="button" disabled={pending}>Hủy</Button></DialogClose>
                    <Button type="submit" variant="primary" disabled={locked || revisionBase !== data.version}>Gửi yêu cầu</Button>
                  </div>
                </form>
              </DialogContent>
            </Dialog>
          </div>
          {data.busy && data.revisions[0] && <p role="status" className="mb-3">
            Designer · {workflowLabels[data.revisions[0].state] ?? data.revisions[0].state}{' '}
            <a className="underline" href={taskLink(data.revisions[0].taskId)}>Xem yêu cầu</a>
          </p>}
          {!showingSelected && data.approved && <p className="muted mb-3">Chọn bản khác sẽ hủy hiệu lực duyệt hiện tại.</p>}
          {data.developerBusy && <p className="muted">Có task Developer đang chạy. Có thể đổi thiết kế sau khi task kết thúc.</p>}
          <div className="filters" role="group" aria-label="Kích thước thiết bị">
            {devices.map(option => <Button key={option.id} aria-pressed={device === option.id}
              variant={device === option.id ? 'primary' : 'default'} onClick={() => setDevice(option.id)}>{option.label}</Button>)}
          </div>
          <div className={secondary ? 'mockup-comparison' : undefined}>
            {[primary, secondary].map(item => item && <section key={item.version} className="mb-3 min-w-0">
              <h3 className="mb-2">{versionLabel(item.version)}</h3>
              <DesignMockup name={project.name} spec={item.mockup} device={device} />
            </section>)}
          </div>
        </Panel>
        <Panel title="Lịch sử thiết kế">
          {!data.revisions.length && !data.decisions.length && <p className="muted">Chưa có yêu cầu chỉnh sửa hoặc quyết định duyệt.</p>}
          {data.revisions.map(item => <details key={item.id} className="revision-entry" open={data.busy && item === data.revisions[0] ? true : undefined}>
            <summary>{versionLabel(item.base)}{item.version && ` → ${versionLabel(item.version)}`} · {workflowLabels[item.state] ?? item.state}</summary>
            <p className="revision-feedback">{item.feedback}</p>
            <div className="filters">
              {Array.from({ length: item.references }, (_, index) => {
                const url = `/api/projects${path}/design-revision/${item.id}/${index + 1}`;
                return <a key={url} href={url}><img className="revision-reference" loading="lazy" src={url} alt={`Ảnh tham khảo ${index + 1}`} /></a>;
              })}
              <Button asChild><a href={taskLink(item.taskId)}>Chi tiết task</a></Button>
            </div>
          </details>)}
          {!!data.decisions.length && <details className="revision-entry">
            <summary>Quyết định của Owner</summary>
            <ul className="stack mt-2">{data.decisions.map((item, index) =>
              <li key={index}>{created(item.at)} · {designActions[item.action]} · {versionLabel(item.version)}</li>)}</ul>
          </details>}
        </Panel>
      </div>}
  </>;
}

type WorkRoute = 'files' | 'source' | 'git' | 'preview';
type WorkArtifact = { interactive: boolean; restoredFrom?: string; version: string; commit: string; diff: string; files: Record<string, string>; preview: string; build: string };
type WorkData = {
  imported?: string; latest?: string; canRollback: boolean; failure?: string;
  kind: string; canStart: boolean; approvedVersion?: string; state?: string; review?: string; taskId?: string;
  history: { version: string; commit: string; step: number }[]; artifact?: WorkArtifact;
};

export function DeveloperWorkspace({ route }: { route: WorkRoute }) {
  const id = useHashID();
  return id ? <SelectedDeveloperWorkspace key={id + route} id={id} route={route} /> : <>
    <PageHeader title={titles[route]} description="Chọn dự án để mở Developer Workspace." />
    <RouteButton to="projects">Danh sách dự án</RouteButton>
  </>;
}

function SelectedDeveloperWorkspace({ id, route }: { id: string; route: WorkRoute }) {
  const project = useProjects<Project>(`/${encodeURIComponent(id)}`);
  return project.data ? <DeveloperView project={project.data} route={route} /> :
    <LoadStatus error={project.error} reload={project.reload} />;
}

function DeveloperView({ project, route }: { project: Project; route: WorkRoute }) {
  const artifactParam = useHashID('artifact');
  const [version, setVersion] = useState(artifactParam);
  const [selectedFile, setSelectedFile] = useState('index.html');
  const [device, setDevice] = useState<PreviewDevice>('desktop');
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const [feedback, setFeedback] = useState('');
  const reviewTab = useHashID('studio') === '1' && route === 'preview';
  const studio = useRef<HTMLElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [capture, setCapture] = useState<{ version: string; commit: string; device: PreviewDevice; image: ReviewImage }>();
  const [baseline, setBaseline] = useState<typeof capture>();
  const path = `/${encodeURIComponent(project.id)}/developer`;
  const query = useProjects<WorkData>(version ? `${path}?version=${encodeURIComponent(version)}` : path, 4000);
  const data = query.data;
  const artifact = data?.artifact;
  const attached = capture?.version === artifact?.version ? capture : undefined;
  useEffect(() => {
    const changed = () => setExpanded(document.fullscreenElement === studio.current);
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented && !document.fullscreenElement) setExpanded(false);
    };
    document.addEventListener('fullscreenchange', changed);
    window.addEventListener('keydown', escape);
    return () => {
      document.removeEventListener('fullscreenchange', changed);
      window.removeEventListener('keydown', escape);
    };
  }, []);
  async function toggleStudio() {
    if (document.fullscreenElement === studio.current) {
      await document.exitFullscreen();
    } else if (expanded) {
      setExpanded(false);
    } else {
      try {
        await studio.current?.requestFullscreen();
      } catch {
        setExpanded(true);
      }
    }
  }
  async function submit(action: 'start' | 'review' | 'import' | 'rollback', payload: object = {}) {
    if (pending) return;
    setPending(true);
    setError('');
    try {
      await requestProject(`${path}/${action}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
        body: JSON.stringify(payload),
        signal: AbortSignal.timeout(32000),
      });
      setFeedback('');
      setCapture(undefined);
      setVersion('');
      query.reload();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setPending(false);
    }
  }
  const file = artifact && (Object.hasOwn(artifact.files,selectedFile) ? selectedFile : Object.keys(artifact.files)[0]);
  return <>
    <PageHeader title={route === 'preview' ? 'Product Review Studio' : titles[route]} description={project.name}>
      <Button asChild><a href={pipelineLink(project.id)}>Pipeline</a></Button>
      {data?.canStart && <Button variant="primary" disabled={pending} onClick={() => void submit('start', { version: data.approvedVersion })}>Bắt đầu triển khai</Button>}
    </PageHeader>
    <nav className="filters" aria-label="Developer Workspace">
      {([['files', 'Files'], ['source', 'Source'], ['git', 'Git'], ['preview', 'Product Preview']] as const).map(([to, label]) =>
        <Button asChild key={to} variant={route === to ? 'primary' : 'default'}>
          <a href={workspaceLink(project.id, to)} aria-current={route === to ? 'page' : undefined}>{label}</a>
        </Button>)}
    </nav>
    {error && <p className="mb-4" role="alert">{error}</p>}
    {!data ? <LoadStatus error={query.error} reload={query.reload} /> :
      <div className="stack">
        {data.imported && <p className="mono break-all">GitHub · {data.imported}</p>}
        {!data.imported && !data.taskId && !artifact && <details className="card pad">
          <summary>Nhập repository GitHub</summary>
          <form className="form mt-3" onSubmit={event => {
            event.preventDefault();
            const fields = new FormData(event.currentTarget);
            void submit('import', { repository: fields.get('repo'), revision: fields.get('sha'), confirmed: true });
          }}>
            <label className="field"><span>Repository công khai</span>
              <input name="repo" placeholder="owner/repository" required defaultValue={project.referenceUrl?.replace(/^https:\/\/github\.com\//, '').replace(/\.git$/, '')} />
            </label>
            <label className="field"><span>Commit SHA (40 ký tự)</span>
              <input name="sha" pattern="[a-f0-9]{40}" required />
            </label>
            <label><input type="checkbox" required /> Cho phép nhập một lần và gửi source cho Developer xử lý.</label>
            <Button type="submit" disabled={pending}>Nhập commit</Button>
          </form>
        </details>}
        {data.failure && <Panel title="Build Logs"><pre role="alert" className="overflow-auto max-h-64">{data.failure}</pre></Panel>}
        {data.taskId && <Panel title="Tiến độ Developer" action={
          <Button asChild><a href={taskLink(data.taskId)}>Chi tiết task</a></Button>}>
          <p>{workflowLabels[data.state ?? ''] ?? data.state} {data.review === 'approved' ? '· Sẵn sàng bàn giao QA' : ''}</p>
        </Panel>}
        {!artifact ? <Empty>{data.canStart ? 'Bắt đầu để tạo source và bản build đầu tiên.' :
          data.kind !== 'idea' && !data.imported ? 'Dự án cần luồng nhập repository có Owner duyệt. Chưa có bản import.' :
          data.taskId ? 'Chờ Developer tạo bản build.' : 'Chờ Owner duyệt mockup.'}</Empty> :
        <section ref={studio} className={`stack${route === 'preview' ? ' review-studio' : ''}${expanded ? ' review-expanded' : ''}${reviewTab ? ' review-tab' : ''}`}>
          {expanded && error && <p role="alert">{error}</p>}
          {route === 'preview' && <div className="row between review-toolbar">
            <h2>Product Review Studio</h2>
            <div className="actions">
              <Button onClick={() => void toggleStudio()}>{expanded ? 'Thoát toàn màn hình' : 'Toàn màn hình'}</Button>
              {!reviewTab && <Button asChild><a target="_blank" rel="noopener noreferrer"
                href={workspaceLink(project.id, 'preview') + '&studio=1' + (version ? '&artifact=' + encodeURIComponent(version) : '')}>Mở tab review</a></Button>}
              {reviewTab && <Button asChild><a href={workspaceLink(project.id, 'preview')}>Về workspace</a></Button>}
              {(data.review === 'pending' || data.review === 'approved') && <Button asChild variant="primary">
                <a href="#review-feedback" onClick={event => { event.preventDefault(); document.getElementById('review-feedback')?.scrollIntoView(); document.getElementById('review-feedback')?.focus(); }}>
                  Góp ý hoặc duyệt
                </a>
              </Button>}
            </div>
          </div>}
          <label className="field"><span>Phiên bản artifact</span>
            <select value={version} onChange={event => setVersion(event.target.value)}>
              <option value="">Mới nhất</option>
              {data.history.map(item => <option value={item.version} key={item.version}>{item.commit.slice(0, 12)}</option>)}
            </select>
          </label>
          {(route === 'files' || route === 'source') && <div className="card split-files">
            <aside className="tree"><h2>Source</h2>
              {Object.keys(artifact.files).map(name => <button className={file === name ? 'active' : ''} key={name}
                type="button" aria-pressed={file === name} onClick={() => setSelectedFile(name)}>{name}</button>)}
            </aside>
            <div className="codepane"><h2 className="mb-2">{file}</h2><pre tabIndex={0}>{file && artifact.files[file]}</pre></div>
          </div>}
          {route === 'git' && <Panel title="Git Changes">
            <p className="mono mb-2 break-all">{artifact.commit}</p>
            {artifact.interactive && <p className="mono break-all">workspace/{artifact.version}</p>}
            {artifact.restoredFrom && <p className="break-all">Khôi phục từ {artifact.restoredFrom}</p>}
            {data.canRollback && <Button disabled={pending} onClick={() =>
              void submit('rollback', { current: data.latest, version: artifact.version })}>Khôi phục thành phiên bản mới</Button>}
            <pre className="card pad overflow-auto max-h-96" tabIndex={0}>{artifact.diff || 'Không có thay đổi tệp.'}</pre>
          </Panel>}
          {route === 'preview' && <Panel title="Bản build">
            <div className="filters" role="group" aria-label="Kích thước thiết bị">
              {devices.map(option => <Button key={option.id} aria-pressed={device === option.id}
                variant={device === option.id ? 'primary' : 'default'} onClick={() => setDevice(option.id)}>{option.label}</Button>)}
            </div>
            {artifact.interactive ? <InteractivePreview key={artifact.version} version={artifact.version} path={path} device={device}
              onCapture={image => setCapture({ image, version: artifact.version, commit: artifact.commit, device })} /> :
            <div className="preview-shell">
              <iframe title="Preview bản build" sandbox="" referrerPolicy="no-referrer" className="build-frame" data-device={device} srcDoc={artifact.preview} />
            </div>}
          </Panel>}
          {route === 'preview' && (attached || baseline) && <Panel title="Ảnh chụp và đối chiếu">
            <div className="actions mb-3">
              {attached && <Button disabled={baseline?.version === attached.version && baseline?.device === attached.device}
                onClick={() => setBaseline(attached)}>Giữ làm bản đối chiếu</Button>}
              {baseline && <Button onClick={() => setBaseline(undefined)}>Bỏ bản đối chiếu</Button>}
              {attached && <Button onClick={() => setCapture(undefined)}>Bỏ ảnh góp ý</Button>}
            </div>
            {baseline && !attached && <p className="mb-3 muted">Chọn một phiên bản khác rồi chụp ở cùng kích thước để đối chiếu.</p>}
            <div className="grid two">
              {baseline && <figure className="m-0 min-w-0"><figcaption>Bản đối chiếu · {baseline.commit.slice(0, 12)} · {baseline.device}</figcaption>
                <img className="w-full" alt="Ảnh bản đối chiếu" src={`data:${baseline.image.mediaType};base64,${baseline.image.data}`} /></figure>}
              {attached && <figure className="m-0 min-w-0"><figcaption>Ảnh góp ý · {attached.commit.slice(0, 12)} · {attached.device}</figcaption>
                <img className="w-full" alt="Ảnh gắn vào góp ý" src={`data:${attached.image.mediaType};base64,${attached.image.data}`} /></figure>}
            </div>
          </Panel>}
          <div className="grid two">
            <Panel title="Artifact"><code className="break-all">{artifact.version}</code></Panel>
            <Panel title="Build Logs"><pre className="overflow-auto max-h-64">{artifact.build}</pre></Panel>
          </div>
          {route === 'preview' && (data.review === 'pending' || data.review === 'approved') && <Panel title="Owner duyệt bản build">
            <form id="review-feedback" tabIndex={-1} className="form" onSubmit={async event => {
              event.preventDefault();
              const files = new FormData(event.currentTarget).getAll('references').filter((item): item is File => item instanceof File && !!item.name);
              if (files.length + Number(!!attached) > 2) { setError('Chọn tối đa 2 ảnh, tính cả ảnh chụp preview.'); return; }
              try {
                const references = await Promise.all(files.map(readReference));
                if (attached) references.unshift(attached.image);
                if (feedback.trim()) await submit('review', { version: artifact.version, decision: 'changes_requested', feedback, references });
              } catch (cause) { setError((cause as Error).message); }
            }}>
              <label className="field"><span>Ảnh tham khảo · tối đa 2 ảnh PNG/JPEG, 320 KiB và 2048 × 2048 px mỗi ảnh</span>
                <input type="file" name="references" multiple accept="image/png,image/jpeg" />
              </label>
              {attached && <small>Ảnh chụp của bản build này sẽ được đính kèm vào yêu cầu sửa.</small>}
              <label className="field"><span>Phản hồi chỉnh sửa</span>
                <textarea value={feedback} rows={3} maxLength={500} onChange={event => setFeedback(event.target.value)} />
              </label>
              <div className="actions">
                {data.review === 'pending' && <Button variant="primary" disabled={pending} onClick={() =>
                  void submit('review', { version: artifact.version, decision: 'approved' })}>Duyệt bản build</Button>}
                <Button type="submit" disabled={pending || !feedback.trim()}>Yêu cầu chỉnh sửa</Button>
              </div>
            </form>
          </Panel>}
        </section>}
      </div>}
  </>;
}

export function PreviewRoute() {
  const view = useHashID('view');
  return view === 'product' ? <DeveloperWorkspace route="preview" /> : <ProjectPreview />;
}

export function ProjectTasksRoute() {
  const id = useHashID('projectId');
  return id ? <ProjectTasks key={id} id={id} /> : <Tasks />;
}

function ProjectTasks({ id }: { id: string }) {
  const query = useProjects<Project>(`/${encodeURIComponent(id)}`);
  return query.data ? <Tasks project={query.data} /> : <>
    <PageHeader title={titles.tasks} description="Nhiệm vụ của dự án.">
      <RouteButton to="projects">Danh sách dự án</RouteButton>
    </PageHeader>
    <LoadStatus error={query.error} reload={query.reload} />
  </>;
}
