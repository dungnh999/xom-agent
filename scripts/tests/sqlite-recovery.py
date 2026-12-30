#!/usr/bin/env python3
"""Regression test with synthetic data and a unique disposable Compose project."""
import os
import pathlib
import shutil
import sqlite3
import subprocess
import tarfile
import tempfile
import uuid

ROOT = pathlib.Path(__file__).resolve().parents[2]
os.chdir(ROOT)


def seed_v11(path):
    db=sqlite3.connect(path)
    db.execute("PRAGMA foreign_keys=ON")
    db.execute("PRAGMA journal_mode=WAL")
    for file in sorted(pathlib.Path("backend/internal/storage/migrations").glob("*.sql"))[:11]:
        db.executescript(file.read_text())
    db.executescript("""
    PRAGMA user_version=11;
    INSERT INTO owner VALUES (1,'Owner','owner@example.test','Demo',x'1234');
    INSERT INTO project(id,name,kind,requirements,mode,created_at) VALUES ('photo','Photo','idea','Contrast','semi_auto',1);
    INSERT INTO runtime_agent(id,name,instruction,enabled,timeout) VALUES ('developer','Dev','Build',1,120),('research','Research','Check',1,120);
    INSERT INTO runtime_task(id,run_id,agent_id,title,prompt,instruction,timeout,state,code,attempt,project_id,workflow_step,created_at,updated_at)
    VALUES ('research','expired','research','Research','prompt','instruction',120,'timed_out','deadline',4,'photo',2,1,2);
    INSERT INTO runtime_event(task_id,state,code,occurred_at) VALUES ('research','timed_out','deadline',2);
    """)
    for i in range(256):
        db.execute("""INSERT INTO runtime_task(id,run_id,agent_id,title,prompt,instruction,timeout,state,output,project_id,created_at,updated_at)
        VALUES (?,?,'developer','Build',?,'instruction',120,'passed',?,'photo',1,2)""",(f't{i}',f'r{i}','p'*16384,'o'*32768))
    db.execute("""INSERT INTO workspace_checkpoint(run_id,project_id,task_id,step,git_commit,diff,bundle,created_at,web,build_log)
     VALUES ('r0','photo','t0',6,?,'diff',?,2,?,'PASS')""",('a'*40,'{"index.html":"'+'b'*1048576+'"}','{"index.html":"'+'w'*1048576+'"}'))
    db.execute("INSERT INTO workspace_review VALUES ('r0','approved','OK',3)")
    db.commit()
    db.close()


def check_data(path, version, original):
    with sqlite3.connect(path) as db:
        assert db.execute("PRAGMA user_version").fetchone() == (version,)
        assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        assert db.execute("PRAGMA foreign_key_check").fetchall() == []
        db.execute("ATTACH DATABASE ? AS original", (str(original),))
        for table, columns in [
            ("owner", "*"), ("project", "*"), ("workspace_checkpoint", "*"),
            ("workspace_review", "*"), ("runtime_event", "*"),
            ("runtime_task", "id,run_id,agent_id,project_id,prompt,output,state,attempt,code"),
        ]:
            before = db.execute(f"SELECT {columns} FROM original.{table} ORDER BY rowid").fetchall()
            after = db.execute(f"SELECT {columns} FROM main.{table} ORDER BY rowid").fetchall()
            assert before and before == after, table
        assert db.execute("SELECT count(*) FROM runtime_task").fetchone() == (257,)
        if version == 13:
            assert db.execute("SELECT timeout FROM runtime_agent WHERE id='research'").fetchone() == (300,)


def exercise(folder):
    project = "sqlite-test-" + uuid.uuid4().hex[:12]
    image = subprocess.check_output(["docker", "compose", "-f", "compose.yaml", "config", "--images"], text=True).strip()
    base = (ROOT / "compose.yaml").read_text()
    overlay = (ROOT / "compose.vps.yaml").read_text().replace("/run/xom-agent/rpc", "./rpc", 1)
    overlay = overlay.replace("  app:\n", f"  app:\n    image: {image}\n")
    (folder / "rpc").mkdir()
    (folder / "scripts").mkdir()
    script = folder / "scripts/recover-sqlite-vps.sh"
    shutil.copy(ROOT / "scripts" / script.name, script)
    (folder / "compose.vps.yaml").write_text(overlay)
    config = folder / "compose.yaml"
    # Recreate e75cde5 with no temp mount and no restart loop.
    config.write_text((base[:base.index("    environment:")] + base[base.index("    cap_drop:"):])
                      .replace("restart: unless-stopped", 'restart: "no"'))
    env = dict(os.environ, XOM_WORKER_RPC_GID="1999", XOM_COMPOSE_PROJECT=project,
               XOM_COMPOSE_ENV="/dev/null", XOM_BACKUP_DIR=str(folder), XOM_PORT="0", XOM_BIND_IP="127.0.0.1")
    cmd = ["docker", "compose", "-p", project, "-f", "compose.yaml", "-f", "compose.vps.yaml"]

    def compose(*args, **kwargs):
        return subprocess.run([*cmd, *args], cwd=folder, env=env, check=True, **kwargs)

    original = folder / "original.sqlite"
    seed_v11(original)
    try:
        with original.open("rb") as data:
            compose("run", "--no-deps", "--rm", "-T", "--entrypoint", "sh", "app", "-ec",
                    "test ! -e /data/xom-agent.sqlite; cat > /data/xom-agent.sqlite", stdin=data)
        compose("up", "--no-build", "--pull", "never", "-d", "app")
        old = compose("ps", "--all", "-q", "app", capture_output=True, text=True).stdout.strip()
        subprocess.run(["docker", "wait", old], check=True, timeout=25)
        log = subprocess.check_output(["docker", "logs", old], stderr=subprocess.STDOUT, text=True)
        assert "012_task_timeouts.sql: disk I/O error: permission denied" in log, log
        print("Reproduced:", log.strip())
        config.write_text(base)
        subprocess.run(["bash", str(script)], env=env, check=True)
        compose("exec", "-T", "app", "sh", "-ec", """
            test "$(id -u):$(id -g)" = 1000:1000
            test "$SQLITE_TMPDIR" = /tmp
            test -w /tmp && test -w /data && test ! -w /
            test "$(stat -c %a /tmp)" = 700
            grep '^tmpfs /tmp tmpfs rw,nosuid,nodev,noexec,.*size=65536k' /proc/mounts
        """)
        compose("stop", "app")
        current = compose("ps", "--all", "-q", "app", capture_output=True, text=True).stdout.strip()
        after = folder / "after"
        after.mkdir()
        subprocess.run(["docker", "cp", current + ":/data/.", str(after)], check=True)
        with tarfile.open(next(folder.glob("xom-agent-recovery.*/data.tar"))) as archive:
            archive.extractall(folder / "before", filter="data")
        for name, version in [("before", 11), ("after", 13)]:
            check_data(folder / name / "xom-agent.sqlite", version, original)
        print("PASS v11 backup, v13 health, integrity, foreign keys, 257 tasks and approved build")
    finally:
        # Only the random test project, never the installed application's volume.
        compose("down", "--volumes")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as temp:
        exercise(pathlib.Path(temp))
