import { useEffect, useRef, useState } from 'react';
import { Button } from './components/ui/button';
import type { PreviewDevice } from './design-mockup';

const widths = { desktop: 1440, tablet: 834, mobile: 390 };
type Frame = { ok: boolean; frame?: string; log: string; exported?: string; session?: string };

export function readReference(file: File) {
  return new Promise<{ mediaType: string; data: string }>((resolve, reject) => {
    if (!['image/png', 'image/jpeg'].includes(file.type) || file.size > 320 * 1024) {
      reject(new Error('Chọn ảnh PNG hoặc JPEG tối đa 320 KiB.'));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => resolve({ mediaType: file.type, data: String(reader.result).split(',')[1] });
    reader.onerror = () => reject(new Error('Không thể đọc ảnh tham khảo.'));
    reader.readAsDataURL(file);
  });
}

export function InteractivePreview({ path, version, device }: { path: string; version: string; device: PreviewDevice }) {
  const [result, setResult] = useState<Frame>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const session = useRef('');
  const alive = useRef(true);
  const width = widths[device];
  const url = '/api/projects' + path + '/preview';
  const active = !!result?.session;
  const [renderWidth, setRenderWidth] = useState(width);

  async function request(action: string, params: object = {}) {
    const response = await fetch(url, {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
      body: JSON.stringify({ version, session: session.current, action, ...params }),
      signal: AbortSignal.timeout(115000),
    });
    if (response.status === 409) throw new Error('Phiên đã hết hạn hoặc có tác vụ đang chạy. Hãy thử mở lại.');
    if (!response.ok) throw new Error('Không thể chạy preview. Kiểm tra môi trường cách ly và dữ liệu đầu vào.');
    return await response.json() as Frame;
  }

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      if (session.current) void request('close').catch(() => {});
    };
  }, [url, version]);

  async function send(action: string, params: object = {}) {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      const next = await request(action, { width, ...params });
      session.current = next.session ?? '';
      if (!alive.current && session.current) {
        await request('close');
        return;
      }
      if (action === 'resize' || action === 'open') setRenderWidth(width);
      if (!next.ok) setError('Phiên chạy đã dừng. Xem Runtime Logs.');
      setResult(next);
      if (next.exported) {
        const bytes = Uint8Array.from(atob(next.exported), char => char.charCodeAt(0));
        const link = document.createElement('a');
        const png = bytes[0] === 137 && bytes[1] === 80 && bytes[2] === 78 && bytes[3] === 71;
        link.download = png ? 'preview.png' : 'preview.bin';
        link.href = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }));
        link.click();
        setTimeout(() => URL.revokeObjectURL(link.href), 10000);
      }
    } catch (cause) {
      if (session.current) void request('close').catch(() => {});
      session.current = '';
      setResult(undefined);
      setError((cause as Error).message);
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (active && !busy && width !== renderWidth) void send('resize');
  }, [active, busy, width, renderWidth]);

  return <div className="stack">
    <div className="filters">
      <Button variant="primary" disabled={busy} onClick={() => void send(active ? 'close' : 'open')}>
        {active ? 'Dừng preview' : 'Chạy preview'}
      </Button>
      {active && <>
        <Button disabled={busy} onClick={() => void send('refresh')}>Làm mới</Button>
        <Button disabled={busy} onClick={() => void send('scroll', { y: -480 })}>Cuộn lên</Button>
        <Button disabled={busy} onClick={() => void send('scroll', { y: 480 })}>Cuộn xuống</Button>
        <label className="field min-w-0"><span>Gửi ảnh vào ứng dụng</span>
          <input type="file" disabled={busy} accept="image/png,image/jpeg" onChange={async event => {
            const file = event.target.files?.[0];
            event.target.value = '';
            if (!file) return;
            try { await send('upload', { image: await readReference(file) }); }
            catch (cause) { setError((cause as Error).message); }
          }} />
        </label>
      </>}
      {busy && <span role="status">Đang xử lý…</span>}
    </div>
    <p className="muted">Phiên riêng tối đa 5 phút, tự đóng sau 45 giây không thao tác. Dừng preview để hàng đợi tiếp tục.</p>
    {error && <p role="alert">{error}</p>}
    {result?.frame && <div className="preview-shell">
      <img className="remote-frame" data-device={device} tabIndex={0} alt="Preview tương tác" referrerPolicy="no-referrer"
        src={'data:image/jpeg;base64,' + result.frame}
        onClick={event => {
          const box = event.currentTarget.getBoundingClientRect();
          void send('click', { x: Math.floor((event.clientX - box.left) * renderWidth / box.width),
            y: Math.floor((event.clientY - box.top) * event.currentTarget.naturalHeight / box.height) });
        }}
        onKeyDown={event => {
          if (event.ctrlKey || event.metaKey || event.altKey || event.key === 'Tab') return;
          if (event.key.length === 1) void send('text', { text: event.key });
          else if (['Enter', 'Escape', 'Backspace', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) {
            void send('key', { key: event.key });
          } else return;
          event.preventDefault();
        }}/>
    </div>}
    {result?.log && <details open><summary>Runtime Logs</summary><pre className="max-h-52 overflow-auto">{result.log}</pre></details>}
  </div>;
}
