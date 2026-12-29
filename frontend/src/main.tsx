import { StrictMode, useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { AppShell, useTheme } from './components/app-shell';
import { AuthPage, useHealth, WorkspacePage } from './pages';
import { currentRoute, titles } from './routes';
import './app.css';

function App() {
  const [route, setRoute] = useState(currentRoute);
  const [theme, setTheme] = useTheme();
  const health = useHealth();

  useEffect(() => {
    function syncRoute() {
      setRoute(currentRoute());
      window.scrollTo(0, 0);
    }
    window.addEventListener('hashchange', syncRoute);
    return () => window.removeEventListener('hashchange', syncRoute);
  }, []);
  useEffect(() => {
    document.title = `xóm Agent · ${titles[route]}`;
  }, [route]);

  if (route === 'login' || route === 'setup') return <AuthPage key={route} route={route} />;
  return (
    <AppShell route={route} theme={theme} setTheme={setTheme}>
      <WorkspacePage key={route} route={route} theme={theme} setTheme={setTheme} health={health} />
    </AppShell>
  );
}

const root = document.getElementById('root');
if (root) createRoot(root).render(<StrictMode><App /></StrictMode>);
