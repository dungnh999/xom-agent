import { FolderOpen, Plus } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { Button } from './components/ui/button';
import { Empty, PageHeader, Panel, RouteButton } from './page-layout';
import { projectLink, projectTasksLink, useHashID } from './route-state';
import { Tasks } from './runtime-pages';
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
type Project = Summary & { mode: keyof typeof modes; referenceUrl: string; requirements: string };
type Page = { items: Summary[]; next?: string };
const created = (value: number) => new Date(value * 1000).toLocaleString('vi-VN');

const messages: Record<string, string> = {
  invalid_project: 'Kiểm tra tên, yêu cầu và URL HTTP(S) của dự án.',
  project_not_found: 'Không tìm thấy dự án.',
  invalid_cursor: 'Trang này đã thay đổi. Hãy quay lại danh sách đầu.',
  owner_required: 'Phiên Owner đã hết hạn. Vui lòng đăng nhập lại.',
};

async function loadProjectData<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch('/api/projects' + path, { cache: 'no-store', ...options });
  if (!response.ok) {
    const error = await response.json().catch(() => null);
    throw new Error(messages[error?.code] ?? 'Không thể tải hoặc lưu dữ liệu dự án.');
  }
  return response.json();
}

function useProjects<T>(path: string) {
  const [result, setResult] = useState<{ path: string; data?: T; error?: string }>();
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]);
    loadProjectData<T>(path, { signal }).then(data => {
      if (!controller.signal.aborted) setResult({ path, data });
    }).catch(cause => {
      if (!controller.signal.aborted) setResult({ path, error: cause.message });
    });
    return () => controller.abort();
  }, [path, retry]);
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
  return <span className="badge amber"><i className="dot" />{value === 'planning' ? 'Đang lập kế hoạch' : value}</span>;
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
      {p && <nav className="filters" aria-label="Điều hướng dự án">
        <Button variant="primary" asChild><a href={projectLink(p.id)} aria-current="page">Tổng quan</a></Button>
        <Button disabled title="Chưa kết nối với dự án">Pipeline</Button>
        <Button asChild><a href={projectTasksLink(p.id)}>Tasks</a></Button>
        {['Chat', 'Files', 'Logs', 'Preview'].map(label => (
          <Button key={label} disabled title="Chưa kết nối với dự án">{label}</Button>
        ))}
      </nav>}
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
          <Panel title="Pipeline (Workflow)"><Empty>Chưa có workflow cho dự án.</Empty></Panel>
        </div>
      </div>}
    </>
  );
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
