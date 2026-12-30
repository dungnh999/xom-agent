export type Owner = { name: string; email: string; workspace: string };
export type OwnerSession = { setupRequired: boolean; owner?: Owner; expiresAt?: number };
export type AuditEvent = { id: number; action: string; occurredAt: number };

const messages: Record<string, string> = {
  invalid_input: 'Kiểm tra lại thông tin đã nhập. Mật khẩu thiết lập cần ít nhất 15 ký tự.',
  invalid_credentials: 'Email hoặc mật khẩu không đúng.',
  invalid_setup_code: 'Mã thiết lập không đúng hoặc đã hết hạn.',
  already_configured: 'Owner đã được thiết lập. Chọn kiểm tra lại để mở trang đăng nhập.',
  setup_required: 'Chưa thiết lập Owner. Chọn kiểm tra lại để mở trang thiết lập.',
  try_later: 'Hãy đợi 30 giây rồi thử lại.',
  owner_required: 'Phiên đã hết hạn. Vui lòng đăng nhập lại.',
};

async function responseError(response: Response) {
  const data = await response.json().catch(() => ({})) as { code?: string } | null;
  return new Error(messages[data?.code ?? ''] ?? 'Không thực hiện được yêu cầu. Vui lòng thử lại.');
}

export async function readOwnerSession(signal?: AbortSignal): Promise<OwnerSession> {
  const response = await fetch('/api/auth/session', {
    cache: 'no-store', signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(8000)]) : AbortSignal.timeout(8000),
  });
  if (!response.ok) throw await responseError(response);
  const data: OwnerSession = await response.json();
  if (typeof data?.setupRequired !== 'boolean' ||
      (data.owner && (typeof data.owner.name !== 'string' || typeof data.owner.email !== 'string' ||
        typeof data.owner.workspace !== 'string' || !Number.isSafeInteger(data.expiresAt)))) {
    throw new Error('Không đọc được trạng thái phiên.');
  }
  return data;
}

async function changeSession(action: 'setup' | 'login' | 'logout', payload: Record<string, string>) {
  const response = await fetch(`/api/auth/${action}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Xom-Request': '1' },
    body: JSON.stringify(payload),
    signal: AbortSignal.timeout(8000),
  });
  if (!response.ok) throw await responseError(response);
}

export async function signIn(action: 'setup' | 'login', payload: Record<string, string>) {
  await changeSession(action, payload);
  const session = await readOwnerSession();
  if (!session.owner) throw new Error('Trình duyệt chưa lưu phiên. Hãy mở ứng dụng qua HTTPS hoặc localhost.');
  return session;
}

export function signOut() {
  return changeSession('logout', {});
}

export async function readAudit(signal: AbortSignal): Promise<AuditEvent[]> {
  const response = await fetch('/api/system/audit', {
    cache: 'no-store', signal: AbortSignal.any([signal, AbortSignal.timeout(8000)]),
  });
  if (!response.ok) throw await responseError(response);
  return response.json();
}
