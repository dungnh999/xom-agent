import { Bell, ChevronRight, Cpu, HardDrive, Layers, MemoryStick, Menu, Search, Sun } from 'lucide-react';
import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { groups, parentRoute, titles, type Route } from '../routes';
import { signOut, type Owner } from '../owner-api';
import { Button } from './ui/button';
import { Dialog, DialogClose, DialogContent, DialogTrigger } from './ui/dialog';

export const themes = ['dark', 'light', 'system'] as const;
export type Theme = typeof themes[number];

export function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => {
    try {
      const saved = localStorage.getItem('xom-agent-theme');
      return themes.find(value => value === saved) ?? 'dark';
    } catch {
      return 'dark';
    }
  });
  useEffect(() => {
    const system = matchMedia('(prefers-color-scheme: light)');
    const apply = () => {
      document.documentElement.dataset.theme = theme === 'system' ? (system.matches ? 'light' : 'dark') : theme;
    };
    apply();
    system.addEventListener('change', apply);
    try {
      localStorage.setItem('xom-agent-theme', theme);
    } catch {
      // The preference still applies for this session.
    }
    return () => system.removeEventListener('change', apply);
  }, [theme]);
  return [theme, setTheme] as const;
}

export function Brand() {
  return (
    <a className="brand" href="#dashboard" aria-label="xóm Agent Dashboard">
      <span className="brand-mark"><Layers className="icon lg" /></span>
      <span className="brand-copy"><b>xóm Agent</b><small>Personal Software Factory</small></span>
    </a>
  );
}

export function NasResources() {
  return (
    <>
      {([[Cpu, 'CPU'], [MemoryStick, 'RAM'], [HardDrive, 'Ổ đĩa']] as const).map(([Icon, name]) => (
        <div key={name}>
          <div className="resource-line">
            <span><Icon className="icon" /> {name}</span><strong>Chưa có dữ liệu</strong>
          </div>
          <div className="bar" aria-hidden="true" />
        </div>
      ))}
    </>
  );
}

export function ThemeSelect({ theme, setTheme }: { theme: Theme; setTheme: (theme: Theme) => void }) {
  const control = useId();
  return (
    <div className="field">
      <label className="field-label" htmlFor={control}>Chủ đề</label>
      <select id={control} value={theme} onChange={event => setTheme(event.target.value as Theme)}>
        <option value="dark">Dark</option>
        <option value="light">Light</option>
        <option value="system">System</option>
      </select>
    </div>
  );
}

function Sidebar({ route, close }: { route: Route; close: () => void }) {
  const active = parentRoute[route] ?? route;
  return (
    <aside className="sidebar" id="workspace-sidebar" onClick={event => {
      if ((event.target as Element).closest('a')) close();
    }}>
      <Brand />
      <div className="nas-chip"><span className="dot dim" /><b>NASDEV</b><span className="spacer" /><small>DS220+</small></div>
      {groups.map(group => (
        <div key={group.label}>
          <div className="nav-label">{group.label}</div>
          <nav className="nav-group" aria-label={group.label}>
            {group.entries.map(([target, label, Icon]) => (
              <a key={target} href={`#${target}`} className={`nav-link${target === active ? ' active' : ''}`}
                title={label} aria-label={label} aria-current={target === route ? 'page' : undefined}>
                <Icon className="icon" /><span className="nav-text">{label}</span>
              </a>
            ))}
          </nav>
        </div>
      ))}
      <div className="sidebar-footer">
        <div className="row between"><b>NAS DS220+</b><small>Chưa xác minh</small></div>
        <NasResources />
      </div>
    </aside>
  );
}

function SearchDialog() {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  useEffect(() => {
    function shortcut(event: KeyboardEvent) {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setOpen(value => !value);
      }
    }
    window.addEventListener('keydown', shortcut);
    return () => window.removeEventListener('keydown', shortcut);
  }, []);

  const results = Object.entries(titles).filter(([, title]) =>
    title.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <button className="searchbox shrink-0" type="button" aria-label="Tìm màn hình">
          <Search className="icon" />
          <span className="search-label">Tìm màn hình...</span><kbd className="kbd">Ctrl K</kbd>
        </button>
      </DialogTrigger>
      <DialogContent title="Tìm kiếm">
        <input type="search" aria-label="Tên màn hình" placeholder="Tên màn hình..." value={query}
          onChange={event => setQuery(event.target.value)} />
        <div className="list mt-3 max-h-[55vh] overflow-auto">
          {results.map(([route, title]) => (
            <DialogClose asChild key={route}>
              <a href={`#${route}`} className="list-row">
                <Search className="icon" /><span className="list-body">{title}</span><ChevronRight className="icon" />
              </a>
            </DialogClose>
          ))}
          {!results.length && <div className="empty">Không tìm thấy màn hình</div>}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function OwnerMenu({ owner, onLogout }: { owner: Owner; onLogout: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  async function logout() {
    setBusy(true);
    setError(false);
    try {
      await signOut();
      onLogout();
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog>
      <DialogTrigger asChild>
        <button className="avatar border-0" type="button" aria-label="Thiết lập Owner">O</button>
      </DialogTrigger>
      <DialogContent title="Owner workspace">
        <div className="stack">
          <div className="break-words"><b>{owner.name}</b><p className="muted">{owner.email}</p></div>
          <DialogClose asChild><a className="btn" href="#settings">{titles.settings}</a></DialogClose>
          <Button disabled={busy} onClick={logout}>{busy ? 'Đang đăng xuất…' : 'Đăng xuất'}</Button>
          {error && <p role="alert">Đăng xuất thất bại. Vui lòng thử lại.</p>}
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function AppShell({ route, theme, setTheme, owner, onLogout, children }: {
  route: Route; theme: Theme; setTheme: (theme: Theme) => void; children: ReactNode;
  owner: Owner; onLogout: () => void;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const [compact, setCompact] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  function closeMenu() {
    setMenuOpen(false);
    if (menuOpen) requestAnimationFrame(() => menuButton.current?.focus());
  }

  useEffect(() => {
    if (!menuOpen) return;
    const links = document.querySelectorAll<HTMLAnchorElement>('#workspace-sidebar a');
    const first = links[0];
    const last = links[links.length - 1];
    first?.focus();
    function drawerKeys(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setMenuOpen(false);
        requestAnimationFrame(() => menuButton.current?.focus());
      }
      if (event.key === 'Tab') {
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last?.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first?.focus();
        }
      }
    }
    window.addEventListener('keydown', drawerKeys);
    const mobile = matchMedia('(max-width: 600px)');
    const closeOnResize = () => setMenuOpen(false);
    mobile.addEventListener('change', closeOnResize);
    return () => {
      window.removeEventListener('keydown', drawerKeys);
      mobile.removeEventListener('change', closeOnResize);
    };
  }, [menuOpen]);

  return (
    <div className={`shell${menuOpen ? ' menu-open' : ''}${compact ? ' compact-shell' : ''}`}>
      <Sidebar route={route} close={closeMenu} />
      <button className="overlay" type="button" tabIndex={-1} aria-label="Đóng menu" onClick={closeMenu} />
      <div className="main min-w-0" inert={menuOpen}>
        <header className="topbar">
          <button className="iconbtn shrink-0" type="button" aria-label="Menu" ref={menuButton}
            aria-controls="workspace-sidebar"
            onClick={() => matchMedia('(max-width: 600px)').matches ? setMenuOpen(!menuOpen) : setCompact(!compact)}>
            <Menu className="icon" />
          </button>
          <div className="crumb"><span className="crumb-root">Workspace</span><ChevronRight className="icon" /><strong>{titles[route]}</strong></div>
          <span className="spacer" />
          <SearchDialog />
          <Dialog>
            <DialogTrigger asChild>
              <Button variant="icon" aria-label="Chọn chủ đề"><Sun className="icon" /></Button>
            </DialogTrigger>
            <DialogContent title="Giao diện"><ThemeSelect theme={theme} setTheme={setTheme} /></DialogContent>
          </Dialog>
          <Button variant="icon" asChild>
            <a href="#notifications" aria-label="Thông báo"><Bell className="icon" /></a>
          </Button>
          <OwnerMenu owner={owner} onLogout={onLogout} />
        </header>
        <main id="content" className="content">{children}</main>
      </div>
    </div>
  );
}
