import type { ReactNode } from 'react';
import type { Route } from './routes';
import { Button } from './components/ui/button';

export function PageHeader({ title, description, children }: { title: string; description: string; children?: ReactNode }) {
  return (
    <div className="page-head">
      <div className="min-w-0 break-words"><h1>{title}</h1><p>{description}</p></div>
      {children && <div className="actions">{children}</div>}
    </div>
  );
}

export function Panel({ title, children, action }: { title: string; children: ReactNode; action?: ReactNode }) {
  return (
    <section className="card pad min-w-0">
      <div className="card-head"><h2>{title}</h2>{action}</div>
      {children}
    </section>
  );
}

export function Empty({ children = 'Chưa có dữ liệu' }: { children?: ReactNode }) {
  return <div className="empty">{children}</div>;
}

export function RouteButton({ to, children, primary = false }: { to: Route; children: ReactNode; primary?: boolean }) {
  return <Button asChild variant={primary ? 'primary' : 'default'}><a href={`#${to}`}>{children}</a></Button>;
}
