import { StrictMode, useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { AppShell, useTheme } from './components/app-shell';
import { AuthPage, AuthStatus, useHealth, WorkspacePage } from './pages';
import { readOwnerSession, type OwnerSession } from './owner-api';
import { currentRoute, titles } from './routes';
import './app.css';

function App() {
  const [route, setRoute] = useState(currentRoute);
  const [theme, setTheme] = useTheme();
  const health = useHealth();
  const [session, setSession] = useState<OwnerSession>();
  const [sessionError, setSessionError] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const signedIn = !!session?.owner;
  const activeRoute = session
    ? signedIn ? (route === 'login' || route === 'setup' ? 'dashboard' : route) : (session.setupRequired ? 'setup' : 'login')
    : undefined;

  useEffect(() => {
    function syncRoute() {
      setRoute(currentRoute());
      window.scrollTo(0, 0);
    }
    window.addEventListener('hashchange', syncRoute);
    return () => window.removeEventListener('hashchange', syncRoute);
  }, []);
  useEffect(() => {
    if (activeRoute && route !== activeRoute) window.location.replace(`#${activeRoute}`);
    document.title = activeRoute ? `xóm Agent · ${titles[activeRoute]}` : 'xóm Agent';
  }, [activeRoute, route]);

  useEffect(() => {
    const controller = new AbortController();
    async function check() {
      try {
        const state = await readOwnerSession(controller.signal);
        if (!controller.signal.aborted) {
          setSession(state);
          setSessionError(false);
        }
      } catch {
        if (!controller.signal.aborted && !signedIn) setSessionError(true);
      }
    }
    setSessionError(false);
    if (!signedIn) {
      void check();
      return () => controller.abort();
    }
    const interval = window.setInterval(check, 60_000);
    window.addEventListener('focus', check);
    return () => {
      controller.abort();
      window.clearInterval(interval);
      window.removeEventListener('focus', check);
    };
  }, [attempt, signedIn]);

  function checkAgain() {
    setSession(undefined);
    setAttempt(value => value + 1);
  }
  if (!activeRoute || !session) return <AuthStatus error={sessionError} onRetry={checkAgain} />;
  if (activeRoute === 'login' || activeRoute === 'setup') {
    return <AuthPage key={activeRoute} route={activeRoute} onAuthenticated={setSession} onRetry={checkAgain} />;
  }
  if (!session.owner) return null;
  return (
    <AppShell route={activeRoute} theme={theme} setTheme={setTheme} owner={session.owner}
      onLogout={() => setSession({ setupRequired: false })}>
      <WorkspacePage key={activeRoute} route={activeRoute} theme={theme} setTheme={setTheme} health={health} owner={session.owner} />
    </AppShell>
  );
}

const root = document.getElementById('root');
if (root) createRoot(root).render(<StrictMode><App /></StrictMode>);
