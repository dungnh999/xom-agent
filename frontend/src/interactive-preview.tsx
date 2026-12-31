import { useEffect, useRef, useState } from 'react';
import { Button } from './components/ui/button';
import type { PreviewDevice } from './design-mockup';

const sizes = { desktop: [1440, 960], tablet: [834, 1112], mobile: [390, 844] } as const;
const keys = new Set(['Enter', 'Escape', 'Backspace', 'Delete', 'Home', 'End', 'PageUp', 'PageDown',
  'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Tab']);
type Frame = { ok: boolean; frame?: string; log: string; exported?: string; exportName?: string;
  session?: string; expiresAt?: number; idleAt?: number };
type Point = { x: number; y: number };
export type ReviewImage = { mediaType: string; data: string };

function fileData(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(',')[1]);
    reader.onerror = () => reject(new Error('Không thể đọc tệp.'));
    reader.readAsDataURL(file);
  });
}

export async function readReference(file: File): Promise<ReviewImage> {
  if (!['image/png', 'image/jpeg'].includes(file.type) || file.size > 320 * 1024) {
    throw new Error('Chọn ảnh PNG hoặc JPEG tối đa 320 KiB.');
  }
  return { mediaType: file.type, data: await fileData(file) };
}

function saveFile(data: string, name: string, type: string) {
  const bytes = Uint8Array.from(atob(data), char => char.charCodeAt(0));
  const link = document.createElement('a');
  link.download = name;
  const url = URL.createObjectURL(new Blob([bytes], { type }));
  link.href = url;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
}

function snapshot(image: HTMLImageElement): ReviewImage {
  const canvas = document.createElement('canvas');
  const scale = Math.min(1, 1000 / image.naturalWidth);
  canvas.width = Math.round(image.naturalWidth * scale);
  canvas.height = Math.round(image.naturalHeight * scale);
  canvas.getContext('2d')?.drawImage(image, 0, 0, canvas.width, canvas.height);
  return { mediaType: 'image/jpeg', data: canvas.toDataURL('image/jpeg', 0.66).split(',')[1] };
}

export function InteractivePreview({ path, version, device, onCapture }: {
  path: string; version: string; device: PreviewDevice;
  onCapture: (image: ReviewImage) => void;
}) {
  const [result, setResult] = useState<Frame>();
  const [download, setDownload] = useState<{ name: string; data: string }>();
  const [error, setError] = useState('');
  const [pending, setPending] = useState(0);
  const [now, setNow] = useState(Date.now);
  const [zoom, setZoom] = useState<number | 'fit'>('fit');
  const [fit, setFit] = useState(1);
  const [controlling, setControlling] = useState(false);
  const [renderDevice, setRenderDevice] = useState(device);
  const session = useRef('');
  const alive = useRef(true);
  const queue = useRef(Promise.resolve());
  const queued = useRef(0);
  const startPoint = useRef<Point | undefined>(undefined);
  const image = useRef<HTMLImageElement>(null);
  const surface = useRef<HTMLDivElement>(null);
  const width = sizes[device][0];
  const [frameWidth, frameHeight] = sizes[renderDevice];
  const url = '/api/projects' + path + '/preview';
  const active = !!result?.session;
  const remaining = countdown(result?.idleAt, now, 120);
  const lifetime = countdown(result?.expiresAt, now, 900);

  async function request(action: string, params: object = {}) {
    const response = await fetch(url, {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
      body: JSON.stringify({ version, session: session.current, action, ...params }),
      keepalive: action === 'close',
      signal: AbortSignal.timeout(115000),
    });
    if (response.status === 409) throw new Error('Phiên đã hết hạn hoặc hàng đợi đang bận.');
    if (!response.ok) throw new Error('Thao tác preview không thành công.');
    return await response.json() as Frame;
  }

  useEffect(() => {
    alive.current = true;
    const close = () => { if (session.current) void request('close').catch(() => {}); };
    window.addEventListener('pagehide', close);
    return () => {
      alive.current = false;
      window.removeEventListener('pagehide', close);
      close();
    };
  }, [url, version]);

  useEffect(() => {
    if (!active) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [active]);

  useEffect(() => {
    if (!active || remaining > 0 || pending > 0) return;
    session.current = '';
    setResult(old => old && { ...old, session: undefined });
    setError('Phiên preview đã hết hạn. Bạn có thể mở lại.');
  }, [active, remaining, pending]);

  useEffect(() => {
    const container = surface.current;
    if (!container) return;
    const observer = new ResizeObserver(([entry]) => {
      setFit(Math.min(1, entry.contentRect.width / frameWidth, entry.contentRect.height / frameHeight));
    });
    observer.observe(container);
    return () => observer.disconnect();
  }, [frameWidth, frameHeight, Boolean(result?.frame)]);

  function send(action: string, params: object = {}) {
    if (queued.current >= 24) return;
    queued.current++;
    setPending(queued.current);
    queue.current = queue.current.then(async () => {
      if (!alive.current || action !== 'open' && !session.current) return;
      setError('');
      const next = await request(action, { width, ...params });
      session.current = next.session ?? '';
      if (!alive.current) {
        if (session.current) await request('close');
        return;
      }
      if (action === 'resize' || action === 'open') setRenderDevice(device);
      if (!next.ok) setError('Phiên chạy đã dừng. Xem Runtime Logs.');
      if (next.exported) setDownload({ name: next.exportName ?? 'preview.bin', data: next.exported });
      setNow(Date.now());
      setResult(old => ({ ...next, frame: next.frame ?? old?.frame }));
    }).catch(cause => {
      if (!alive.current) return;
      if (session.current) void request('close').catch(() => {});
      session.current = '';
      setResult(old => old && { ...old, session: undefined });
      setError((cause as Error).message);
    }).finally(() => {
      queued.current--;
      if (alive.current) setPending(queued.current);
    });
  }

  useEffect(() => {
    if (active && pending === 0 && device !== renderDevice) send('resize');
  }, [active, pending, device, renderDevice]);

  useEffect(() => {
    const target = image.current;
    if (!target || !active) return;
    let dx = 0; let dy = 0;
    let point: Point = { x: 0, y: 0 };
    let timer: number | undefined;
    const wheel = (event: WheelEvent) => {
      if (event.ctrlKey || event.metaKey) return;
      event.preventDefault();
      point = toPoint(event, target);
      const multiplier = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? frameHeight : 1;
      dx += event.deltaX * multiplier;
      dy += event.deltaY * multiplier;
      if (timer !== undefined) return;
      timer = window.setTimeout(() => {
        timer = undefined;
        send('scroll', { ...point, deltaX: boundDelta(dx), deltaY: boundDelta(dy) });
        dx = 0; dy = 0;
      }, 100);
    };
    target.addEventListener('wheel', wheel, { passive: false });
    return () => {
      target.removeEventListener('wheel', wheel);
      clearTimeout(timer);
    };
  }, [active, width, frameHeight]);

  async function upload(file?: File) {
    if (!file || !active) return;
    if (!file.size || file.size > 320 * 1024) { setError('Chọn tệp từ 1 byte đến 320 KiB.'); return; }
    try {
      send('upload', { file: { name: file.name, mediaType: file.type || 'application/octet-stream', data: await fileData(file) } });
    } catch (cause) {
      setError((cause as Error).message);
    }
  }

  function toPoint(event: { clientX: number; clientY: number }, target: HTMLImageElement) {
    const box = target.getBoundingClientRect();
    return {
      x: Math.max(0, Math.min(frameWidth - 1, Math.floor((event.clientX - box.left) * frameWidth / box.width))),
      y: Math.max(0, Math.min(frameHeight - 1, Math.floor((event.clientY - box.top) * frameHeight / box.height))),
    };
  }

  return <div className="stack">
    <div className="actions">
      <Button variant="primary" disabled={pending > 0} onClick={() => send(active ? 'close' : 'open')}>
        {active ? 'Dừng preview' : 'Chạy preview'}
      </Button>
      {active && <>
        <Button disabled={pending > 0} onClick={() => send('refresh')}>Làm mới</Button>
        <label className="btn cursor-pointer">Gửi tệp
          <input className="sr-only" type="file" aria-label="Gửi tệp vào preview" onChange={event => {
            void upload(event.target.files?.[0]); event.target.value = '';
          }} />
        </label>
      </>}
      {download && <Button onClick={() => saveFile(download.data, download.name, 'application/octet-stream')}>Tải {download.name}</Button>}
      {result?.frame && <>
        <label className="row">Zoom
          <select className="review-zoom" value={zoom} onChange={event => setZoom(event.target.value === 'fit' ? 'fit' : Number(event.target.value))}>
            <option value="fit">Vừa khung</option><option value="50">50%</option><option value="75">75%</option>
            <option value="100">100% · Kích thước thực</option><option value="125">125%</option><option value="150">150%</option>
          </select>
        </label>
        <Button disabled={pending > 0 || device !== renderDevice} onClick={() => {
          if (!image.current?.naturalWidth) return;
          const captured = snapshot(image.current);
          if (captured.data.length > 320 * 1024 * 4 / 3) { setError('Ảnh chụp vượt giới hạn đính kèm.'); return; }
          onCapture(captured);
        }}>Chụp để góp ý</Button>
      </>}
    </div>
    {active && <p className="muted" role={Math.min(remaining,lifetime) <= 20 ? 'status' : undefined}>
      {Math.min(remaining,lifetime) <= 20 ? 'Phiên sắp đóng. ' : ''}
      Không thao tác còn {remaining} giây · Phiên còn {Math.floor(lifetime / 60)}:{String(lifetime % 60).padStart(2,'0')}.
    </p>}
    {error && <p role="alert">{error}</p>}
    {result?.frame && <div ref={surface} className="review-canvas"
      onDragOver={event => { if (active) event.preventDefault(); }}
      onDrop={event => { event.preventDefault(); if (active) void upload(event.dataTransfer.files[0]); }}>
      <img ref={image} className="review-frame" draggable={false} tabIndex={active ? 0 : undefined}
        width={Math.max(1, Math.round(frameWidth * (zoom === 'fit' ? fit : zoom / 100)))}
        height={Math.max(1, Math.round(frameHeight * (zoom === 'fit' ? fit : zoom / 100)))}
        alt="Preview tương tác. Nhấn Escape để thoát điều khiển bàn phím." referrerPolicy="no-referrer"
        src={'data:image/jpeg;base64,' + result.frame}
        onBlur={() => setControlling(false)}
        onFocus={() => setControlling(true)}
        onPointerDown={event => {
          if (!active || event.button !== 0) return;
          startPoint.current = toPoint(event, event.currentTarget);
          event.currentTarget.setPointerCapture(event.pointerId);
        }}
        onPointerCancel={() => { startPoint.current = undefined; }}
        onPointerUp={event => {
          const start = startPoint.current;
          startPoint.current = undefined;
          if (!start || !active) return;
          const end = toPoint(event, event.currentTarget);
          if (Math.hypot(end.x - start.x,end.y - start.y) < 4) send('click', end);
          else send('drag', { ...start, toX: end.x, toY: end.y });
        }}
        onPaste={event => {
          if (!active) return;
          const text = event.clipboardData.getData('text/plain');
          if (text && new TextEncoder().encode(text).length <= 2048) send('text', { text });
          event.preventDefault();
        }}
        onKeyDown={event => {
          if (!active || event.nativeEvent.isComposing || event.metaKey || event.altKey) return;
          if (event.key === 'Escape') {
            event.currentTarget.blur(); event.preventDefault(); return;
          }
          if (event.ctrlKey) {
            if (!['a','z'].includes(event.key.toLowerCase())) return;
            send('key', { key: 'Control+' + event.key.toLowerCase() });
          } else if (event.key === ' ') {
            send('key', { key: 'Space' });
          } else if (keys.has(event.key)) {
            send('key', { key: event.shiftKey && event.key === 'Tab' ? 'Shift+Tab' : event.key });
          } else if (event.key.length === 1) send('text', { text: event.key });
          else return;
          event.preventDefault();
        }}/>
    </div>}
    {result?.frame && <p className="muted">{frameWidth} × {frameHeight} px{controlling ? ' · Escape để thoát điều khiển bàn phím' : ''}</p>}
    {result?.log && <details><summary>Runtime Logs</summary><pre className="max-h-52 overflow-auto">{result.log}</pre></details>}
  </div>;
}

const boundDelta = (value: number) => Math.max(-1600, Math.min(1600, Math.round(value)));

function countdown(deadline: number | undefined, now: number, maximum: number) {
  return deadline ? Math.min(maximum, Math.max(0, Math.ceil((deadline - now) / 1000))) : 0;
}
