"""One-shot trusted Linux harness, CLI-only. Never a Docker socket API.

Only fixed immutable helper/challenge argv can enter the inner guest. Each case
has a fresh runsc identity and independent cleanup-only wall/death watchdog.
"""
import hashlib
import errno
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import threading
import time
import uuid

ROOT = Path('/probe-data')
RUNTIME = '/opt/runsc/runsc'
PREFIX = [RUNTIME, '--root=/probe-data/runtime', '--platform=systrap', '--network=none', '--directfs=false', '--gofer-network-namespace=new']
ENV = {'PATH': '/usr/bin:/bin', 'LANG': 'C'}

def command(args, timeout=3):
    return subprocess.run(PREFIX + args, env=ENV, capture_output=True, timeout=timeout)

def absent(identity):
    command(['kill', '--all', identity, 'KILL'])
    command(['delete', '--force', identity])
    result = command(['list', '--format=json'])
    rows = json.loads(result.stdout)
    # This pinned runsc emits JSON null (not []) for an empty local store.
    return result.returncode == 0 and (rows is None or isinstance(rows, list) and all(row['id'] != identity for row in rows))

def watchdog(identity, deadline, parent):
    # Only a cleanup command; no input, helper argv or runtime start authority.
    if not identity.startswith('pdf-probe-') or not identity[10:].isalnum():
        raise ValueError('invalid exact owned identity')
    ready = ROOT / identity / 'watchdog-ready'
    ready.write_text('ready')
    def parent_alive():
        try: return Path('/proc', str(parent), 'stat').read_text().rpartition(')')[2].split()[0] != 'Z'
        except FileNotFoundError: return False
    while time.monotonic() < deadline and parent_alive():
        if (ROOT / identity / 'complete').exists():
            return
        time.sleep(.01)
    (ROOT / identity / 'watchdog-fired').write_text('deadline-or-parent-gone')
    if not absent(identity):
        raise RuntimeError('termination_unknown')

if len(sys.argv) > 1 and sys.argv[1] == '--watchdog':
    watchdog(sys.argv[2], float(sys.argv[3]), int(sys.argv[4])); sys.exit(0)

def prepare_cgroup():
    # The outer host script validates the exact owned container's private PID /
    # cgroup namespace and no socket/host-cgroup mounts before this is invoked.
    if os.environ.get('ORAFO_PDF_PROBE_OWNED') != 'novel-pdf-probe-20261025':
        raise RuntimeError('owned launcher assertion required')
    subprocess.run(['mount', '-o', 'remount,rw', '/sys/fs/cgroup'], check=True)
    base = Path('/sys/fs/cgroup'); (base / 'launcher').mkdir(exist_ok=True)
    for pid in (base / 'cgroup.procs').read_text().split():
        if Path('/proc', pid).exists():
            (base / 'launcher/cgroup.procs').write_text(pid)
    (base / 'cgroup.subtree_control').write_text('+cpu +memory +pids')
    if not all(name in (base / 'cgroup.subtree_control').read_text().split() for name in ['cpu', 'memory', 'pids']):
        raise RuntimeError('hard controllers unavailable')

def digest_tree(root):
    rows = []
    for path in sorted(root.rglob('*')):
        if path.is_symlink():
            raise RuntimeError('rootfs alias')
        if path.is_file():
            rows.append({'path': str(path.relative_to(root)), 'mode': path.stat().st_mode, 'sha256': hashlib.sha256(path.read_bytes()).hexdigest()})
    return hashlib.sha256(json.dumps(rows, sort_keys=True).encode()).hexdigest()

def execute(name, fixture=None, challenge=None, parent_death=False):
    identity = 'pdf-probe-' + uuid.uuid4().hex
    folder = ROOT / identity; folder.mkdir(mode=0o755)
    input_dir = folder / 'input'; input_dir.mkdir(mode=0o755)
    shutil.copyfile(fixture or Path('/fixtures/simple-text.pdf'), input_dir / 'document.pdf')
    (input_dir / 'document.pdf').chmod(0o444)
    helper = ['/usr/bin/node', '--max-old-space-size=192', '/opt/orafo/pdftext.mjs']
    if challenge:
        helper = ['/usr/bin/node', '--max-old-space-size=192', '/opt/orafo/resource-challenge.mjs', challenge]
    spec = {'ociVersion': '1.0.2', 'hostname': 'pdf-probe', 'root': {'path': '/pdfrootfs', 'readonly': True}, 'process': {'terminal': False, 'user': {'uid': 65532, 'gid': 65532}, 'args': helper, 'env': ['PATH=/usr/bin', 'LANG=C.UTF-8', 'HOME=/work'], 'cwd': '/work', 'noNewPrivileges': True, 'capabilities': {key: [] for key in ['bounding', 'effective', 'inheritable', 'permitted', 'ambient']}, 'rlimits': [{'type': kind, 'hard': limit, 'soft': limit} for kind, limit in [('RLIMIT_CPU', 1), ('RLIMIT_NPROC', 64), ('RLIMIT_NOFILE', 64), ('RLIMIT_FSIZE', 8388608)]]}, 'mounts': [{'destination': '/proc', 'type': 'proc', 'source': 'proc', 'options': ['nosuid', 'nodev', 'noexec']}, {'destination': '/dev', 'type': 'tmpfs', 'source': 'tmpfs', 'options': ['nosuid', 'mode=755', 'size=65536']}, {'destination': '/tmp', 'type': 'tmpfs', 'source': 'tmpfs', 'options': ['nosuid', 'nodev', 'noexec', 'mode=1777', 'size=8388608']}, {'destination': '/work', 'type': 'tmpfs', 'source': 'tmpfs', 'options': ['nosuid', 'nodev', 'noexec', 'mode=1777', 'size=8388608']}, {'destination': '/input', 'type': 'bind', 'source': str(input_dir), 'options': ['rbind', 'ro', 'nosuid', 'nodev', 'noexec']}], 'linux': {'cgroupsPath': '/orafo-pdf-probe/' + identity, 'namespaces': [{'type': value} for value in ['pid', 'network', 'ipc', 'uts', 'mount']], 'resources': {'memory': {'limit': 384 << 20, 'swap': 384 << 20}, 'cpu': {'quota': 100000, 'period': 100000}, 'pids': {'limit': 64}}, 'maskedPaths': ['/proc/kcore', '/proc/keys', '/proc/timer_list'], 'readonlyPaths': ['/proc/sys', '/proc/sysrq-trigger']}}
    (folder / 'config.json').write_text(json.dumps(spec))
    # Leave half a second of the intended future HTTP 3s envelope for cleanup.
    # This does not itself implement or authorize that HTTP integration.
    started = time.monotonic(); deadline = started + 2.5
    guard = subprocess.Popen([sys.executable, __file__, '--watchdog', identity, str(deadline), str(os.getpid())], env={**ENV, 'PYTHONUNBUFFERED': '1'}, start_new_session=True)
    while not (folder / 'watchdog-ready').exists():
        if guard.poll() is not None or time.monotonic() > deadline:
            raise RuntimeError('watchdog unavailable')
        time.sleep(.005)
    proc = subprocess.Popen(PREFIX + ['run', '--bundle', str(folder), identity], env=ENV, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    buffers = [bytearray(), bytearray()]; dropped = [0, 0]
    def drain(stream, index, cap):
        while True:
            data = os.read(stream.fileno(), 4096)
            if not data: return
            available = max(0, cap - len(buffers[index])); buffers[index].extend(data[:available]); dropped[index] += max(0, len(data) - available)
    threads = [threading.Thread(target=drain, args=(proc.stdout, 0, (8 << 20) + 8192)), threading.Thread(target=drain, args=(proc.stderr, 1, 16384))]
    for thread in threads: thread.start()
    cgroup = Path('/sys/fs/cgroup/orafo-pdf-probe', identity); facts = {}; cancelled = False
    while proc.poll() is None:
        for filename in ['memory.max', 'memory.swap.max', 'cpu.max', 'pids.max', 'memory.events', 'cpu.stat']:
            try: facts[filename] = (cgroup / filename).read_text().strip()
            except OSError as error:
                if error.errno not in [errno.ENOENT, errno.ENODEV]: raise
        if parent_death and b'waiting-start' in buffers[0]:
            Path('/evidence/crash-identity').write_text(identity)
            os._exit(137)
        if challenge == 'cancel' and b'waiting-start' in buffers[0] and not cancelled:
            cancelled = True; absent(identity)
        if time.monotonic() > deadline + 1:
            absent(identity); proc.kill(); break
        time.sleep(.005)
    proc.wait(timeout=3)
    for thread in threads: thread.join(timeout=3)
    runtime_ms = round((time.monotonic() - started) * 1000, 3)
    cleanup_started = time.monotonic(); termination = absent(identity)
    (folder / 'complete').write_text('runtime-absent' if termination else 'unknown')
    guard.wait(timeout=4)
    # Parse only writer-free, bounded stdout after exact runtime absence proof.
    payload = None
    if termination and not any(dropped):
        try: payload = json.loads(buffers[0])
        except (ValueError, UnicodeError): pass
    return {'name': name, 'identity': identity, 'exitCode': proc.returncode, 'runtimeMs': runtime_ms, 'cleanupMs': round((time.monotonic() - cleanup_started) * 1000, 3), 'terminationProven': termination, 'watchdogFired': (folder / 'watchdog-fired').exists(), 'cancelled': cancelled, 'limits': facts, 'dropped': dropped, 'stdout': bytes(buffers[0]).decode(errors='replace'), 'runtimeStderr': bytes(buffers[1]).decode(errors='replace'), 'result': payload}

ROOT.mkdir(mode=0o700, exist_ok=True)
if len(sys.argv) > 1 and sys.argv[1] == '--crash-child':
    execute('parent-death', challenge='cancel', parent_death=True)
    raise RuntimeError('parent death challenge did not trigger')
prepare_cgroup()
before = digest_tree(Path('/pdfrootfs'))
results = []
Path('/evidence').mkdir()
for fixture in sorted(Path('/fixtures').glob('*.pdf')):
    results.append(execute(fixture.stem, fixture=fixture))
    Path('/evidence/cases.json').write_text(json.dumps(results))
for challenge in ['engine-smoke', 'isolation', 'cpu', 'memory', 'cancel', 'wall']:
    results.append(execute('resource-' + challenge, challenge=challenge))
    Path('/evidence/cases.json').write_text(json.dumps(results))
death_started = time.monotonic()
dead = subprocess.run([sys.executable, __file__, '--crash-child'], env=ENV, capture_output=True, timeout=4)
death_id = Path('/evidence/crash-identity').read_text()
while not (ROOT / death_id / 'watchdog-fired').exists() and time.monotonic() - death_started < 3:
    time.sleep(.005)
death = {'exitCode': dead.returncode, 'watchdogFired': (ROOT / death_id / 'watchdog-fired').exists(), 'terminationProven': absent(death_id), 'wallMs': round((time.monotonic() - death_started) * 1000, 3)}
after = digest_tree(Path('/pdfrootfs'))
print(json.dumps({'schemaVersion': 1, 'technicalProbeOnly': True, 'productionEligible': False, 'runscVersion': subprocess.check_output([RUNTIME, '--version'], text=True).strip(), 'runscBinarySHA256': hashlib.sha256(Path(RUNTIME).read_bytes()).hexdigest(), 'rootfsSHA256': before, 'rootfsDrift': before != after, 'results': results, 'parentDeath': death, 'remainingRuntime': json.loads(command(['list', '--format=json']).stdout)}), flush=True)
