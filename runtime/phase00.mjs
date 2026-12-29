#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import { existsSync, lstatSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const [command, ...extra] = process.argv.slice(2);
const timeout = 120_000;
process.umask(0o077);

function fail(message) {
  console.error(message);
  process.exitCode = 1;
}

function codex(args, { interactive = false, cwd = process.cwd() } = {}) {
  const env = {
    PATH: process.env.PATH,
    HOME: process.env.HOME,
    CODEX_HOME: process.env.CODEX_HOME,
    LANG: 'C.UTF-8',
    TERM: process.env.TERM ?? 'dumb',
  };
  return spawnSync('codex', args, {
    cwd, env, encoding: 'utf8', stdio: interactive ? 'inherit' : 'pipe',
    timeout: interactive ? 900_000 : timeout,
    maxBuffer: 2 * 1024 * 1024,
  });
}

function check() {
  const result = codex(['--version']);
  if (result.status !== 0) return fail('Codex CLI không khởi động được.');
  console.log(result.stdout.trim());
  console.log(`Linux ${process.arch} · UID ${process.getuid()}`);
  const status = codex(['login', 'status']);
  if (status.status !== 0 || !/logged in using chatgpt/i.test(status.stdout + status.stderr)) {
    return fail('Codex CLI chưa xác nhận phiên ChatGPT.');
  }
  console.log('Codex CLI đã xác nhận phiên ChatGPT.');
}

function smoke() {
  check();
  if (process.exitCode) return;
  const path = mkdtempSync('/workspace/smoke-');
  const temporary = mkdtempSync(join(tmpdir(), 'xom-agent-'));
  try {
    const output = join(temporary, 'answer.txt');
    const answer = 'XOM_AGENT_PHASE_00_OK';
    const result = codex([
      'exec', '--skip-git-repo-check', '--ignore-user-config', '--ephemeral',
      '--no-subagents', '--no-read-memories',
      '--sandbox', 'read-only', '--web-search', 'disabled', '--json',
      '-c', 'approval_policy="never"', '--output-last-message', output,
      `Reply with exactly ${answer} and nothing else. Do not use tools or run commands.`,
    ], { cwd: path });
    if (result.status !== 0) {
      const report = [result.stdout, result.stderr].join('\n');
      const kind = result.error?.code === 'ETIMEDOUT' ? 'timeout'
        : /quota|usage limit|rate limit|429/i.test(report) ? 'hạn mức'
        : /401|unauthorized|expired/i.test(report) ? 'xác thực'
        : /bwrap:|failed to (?:initialize|start) (?:the )?sandbox/i.test(report) ? 'sandbox/DSM'
        : 'CLI hoặc kết nối';
      return fail(`Codex smoke thất bại (${kind}).`);
    }
    const completed = result.stdout.split('\n').some(line => {
      try {
        return JSON.parse(line)?.type === 'turn.completed';
      } catch {
        return false;
      }
    });
    if (!completed || !existsSync(output) || !lstatSync(output).isFile()
      || readFileSync(output, 'utf8').trim() !== answer) {
      return fail('Thiếu sự kiện turn.completed hoặc kết quả smoke sai.');
    }
    console.log('PASS · nhận JSONL turn.completed và kết quả mong đợi.');
  } finally {
    rmSync(path, { recursive: true, force: true });
    rmSync(temporary, { recursive: true, force: true });
  }
}

function sandbox() {
  const path = mkdtempSync('/workspace/sandbox-');
  try {
    const result = codex([
      '-c', 'sandbox_mode="read-only"', 'sandbox', 'linux', '/usr/local/bin/node', '-e',
      'try { require("node:fs").writeFileSync("probe", "sandbox"); process.exit(9); } '
      + 'catch (error) { process.exit(["EACCES", "EROFS", "EPERM"].includes(error.code) ? 0 : 8); }',
    ], { cwd: path });
    if (result.status !== 0 || existsSync(join(path, 'probe'))) {
      if (/bwrap:.*(?:namespace|operation not permitted)/i.test(result.stderr ?? '')) {
        return fail('Bubblewrap không tạo được namespace trong container.');
      }
      return fail(result.status === 9
        ? 'Sandbox read-only không chặn ghi trong workspace kiểm thử.'
        : 'Không xác minh được sandbox read-only Linux. Kiểm tra kernel và cấu hình Container Manager.');
    }
    console.log('PASS · sandbox read-only chặn ghi trong workspace kiểm thử.');
  } finally {
    rmSync(path, { recursive: true, force: true });
  }
}

if (process.platform !== 'linux' || process.getuid() === 0 || extra.length) {
  fail('Phase 00 yêu cầu Linux, UID non-root và đúng một lệnh.');
} else if (command === 'check') {
  check();
} else if (command === 'login' || command === 'logout') {
  const args = command === 'login' ? ['login', '--device-auth'] : ['logout'];
  if (codex(args, { interactive: true }).status !== 0) fail('Lệnh Codex kết thúc có lỗi.');
} else if (command === 'smoke') {
  smoke();
} else if (command === 'sandbox') {
  sandbox();
} else {
  fail('Lệnh hợp lệ: check, login, logout, sandbox, smoke.');
}
