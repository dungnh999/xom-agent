import { useEffect, useState } from 'react';

function readHashID() {
  return new URLSearchParams(window.location.hash.split('?')[1] ?? '').get('id') ?? '';
}

export function useHashID() {
  const [id, setID] = useState(readHashID);
  useEffect(() => {
    const change = () => setID(readHashID());
    window.addEventListener('hashchange', change);
    return () => window.removeEventListener('hashchange', change);
  }, []);
  return id;
}
