import {
  Activity, Bell, ClipboardCheck, FolderCode, FolderOpen, GitBranch, History,
  KeyRound, LayoutDashboard, ListTodo, MessagesSquare, Monitor, Plus, Settings,
  ShieldCheck, Terminal, Users,
} from 'lucide-react';

export const titles = {
  dashboard: 'Dashboard',
  projects: 'Projects',
  'project-create': 'Tạo dự án mới',
  'project-detail': 'Project Detail',
  pipeline: 'Workflow Pipeline',
  agents: 'Agent Team',
  'agent-detail': 'Agent Detail',
  tasks: 'Task Board',
  'task-detail': 'Task Detail',
  chat: 'Project Chat',
  logs: 'Live Logs',
  files: 'Files',
  source: 'Source Code Viewer',
  git: 'Git History & Diff',
  preview: 'Product Preview',
  approvals: 'Approval Center',
  'approval-detail': 'Approval Detail',
  accounts: 'AI Accounts',
  monitoring: 'Runtime Monitoring',
  settings: 'System Settings',
  activity: 'Activity & Audit Logs',
  notifications: 'Notifications',
  backup: 'Backup & Restore',
  login: 'Đăng nhập',
  setup: 'Initial Setup',
} as const;

export type Route = keyof typeof titles;

export const groups = [
  {
    label: 'WORKSPACE',
    entries: [
      ['dashboard', 'Dashboard', LayoutDashboard],
      ['projects', 'Projects', FolderCode],
      ['project-create', 'New Project', Plus],
      ['project-detail', 'Project Detail', GitBranch],
      ['agents', 'Agent Team', Users],
      ['tasks', 'Tasks', ListTodo],
      ['chat', 'Chat', MessagesSquare],
    ],
  },
  {
    label: 'DEVELOPMENT',
    entries: [
      ['logs', 'Live Logs', Terminal],
      ['files', 'Files', FolderOpen],
      ['git', 'Git History', GitBranch],
      ['preview', 'Preview', Monitor],
    ],
  },
  {
    label: 'SYSTEM',
    entries: [
      ['approvals', 'Approvals', ShieldCheck],
      ['accounts', 'AI Accounts', KeyRound],
      ['monitoring', 'Monitoring', Activity],
      ['settings', 'Settings', Settings],
      ['activity', 'Audit Logs', History],
    ],
  },
] as const;

export const parentRoute: Partial<Record<Route, Route>> = {
  pipeline: 'project-detail',
  'agent-detail': 'agents',
  'task-detail': 'tasks',
  source: 'files',
  'approval-detail': 'approvals',
  backup: 'settings',
};

export const dashboardStats = [
  ['Dự án', FolderOpen, 'purple'],
  ['Agent đang chạy', Activity, 'green'],
  ['Task hoàn thành', ClipboardCheck, 'green'],
  ['Cần phê duyệt', Bell, 'amber'],
] as const;

export function currentRoute(): Route {
  const hash = window.location.hash.slice(1).split('?')[0];
  return Object.hasOwn(titles, hash) ? hash as Route : 'dashboard';
}
