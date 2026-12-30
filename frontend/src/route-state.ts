import { useEffect, useState } from 'react';

export function useHashID(parameter = 'id') {
  const read = () => new URLSearchParams(window.location.hash.split('?')[1] ?? '').get(parameter) ?? '';
  const [id, setID] = useState(read);
  useEffect(() => {
    const change = () => setID(read());
    window.addEventListener('hashchange', change);
    return () => window.removeEventListener('hashchange', change);
  }, [parameter]);
  return id;
}

export const projectLink = (id: string) => `#project-detail?id=${encodeURIComponent(id)}`;
export const projectTasksLink = (id: string) => `#tasks?projectId=${encodeURIComponent(id)}`;
