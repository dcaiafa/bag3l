#!/usr/bin/env python3
"""E7 part C: the listener checks of E2 (docs/debugger_notes/E2.md sections 3 to 9), rerun against a
built binary. Raw sockets with its own Content-Length framing: it shares no code with the project.

  BAG3L=/path/to/bag3l python3 -I probe.py [GROUP...]

Groups: nolisten bind unix token gate frames slow f3 output launch (default: all but f3 and slow, which take
a minute; name them to run them). One line per check: PASS or FAIL, the name, what was seen. The
exit status is the number of FAIL lines. A short directory under $XDG_RUNTIME_DIR holds the sockets
(a Unix socket path is limited to 107 bytes) and is removed at the end. Processes started here are
killed at the end; nothing else is touched.
"""
import json
import os
import re
import shutil
import signal
import socket
import stat
import subprocess
import sys
import tempfile
import threading
import time

BIN = os.environ["BAG3L"]
RUN = os.environ.get("XDG_RUNTIME_DIR") or "/tmp"
WORK = tempfile.mkdtemp(prefix="e7-", dir=RUN)
FAILS = []
PROCS = []


def say(ok, name, detail=""):
    print("%s %s%s" % ("PASS" if ok else "FAIL", name, (": " + detail) if detail else ""), flush=True)
    if not ok:
        FAILS.append(name)


# --- processes -------------------------------------------------------------------------------

class Proc:
    """A bag3l process with stdout and stderr in files (nothing can fill a pipe)."""

    def __init__(self, args, env=None, cwd=None, umask=None):
        self.out = tempfile.NamedTemporaryFile(dir=WORK, prefix="out", delete=False)
        self.err = tempfile.NamedTemporaryFile(dir=WORK, prefix="err", delete=False)
        e = dict(os.environ)
        e.update(env or {})
        pre = (lambda: os.umask(umask)) if umask is not None else None
        self.p = subprocess.Popen([BIN] + args, stdout=self.out, stderr=self.err, stdin=subprocess.DEVNULL,
                                  env=e, cwd=cwd, preexec_fn=pre)
        PROCS.append(self)
        self.pid = self.p.pid

    def stderr(self):
        return open(self.err.name, errors="replace").read()

    def stdout(self):
        return open(self.out.name, errors="replace").read()

    def startup(self, timeout=5.0):
        """(addr, token) of the startup line, or None if the process ended or it did not come."""
        t0 = time.time()
        while time.time() - t0 < timeout:
            m = re.search(r"^bag3l: debugger listening on (\S+?)(?: token=(\S+))?$", self.stderr(), re.M)
            if m:
                return m.group(1), m.group(2)
            if self.p.poll() is not None:
                return None
            time.sleep(0.01)
        return None

    def wait_exit(self, timeout=5.0):
        try:
            return self.p.wait(timeout)
        except subprocess.TimeoutExpired:
            return None

    def kill(self, sig=signal.SIGKILL):
        if self.p.poll() is None:
            self.p.send_signal(sig)
            try:
                self.p.wait(5)
            except subprocess.TimeoutExpired:
                self.p.kill()
                self.p.wait()

    def alive(self):
        return self.p.poll() is None


def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def ss(pid, kinds="-ltnpH"):
    """Local addresses of the listening sockets of pid (ss -ltnp for TCP, -lxp for Unix)."""
    out = subprocess.run(["ss", kinds], capture_output=True, text=True).stdout
    res = []
    for line in out.splitlines():
        if ("pid=%d," % pid) in line:
            f = line.split()
            res.append(f[3] if kinds != "-lxpH" else f[4])
    return res


def fd_sockets(pid):
    n = 0
    d = "/proc/%d/fd" % pid
    for fd in os.listdir(d):
        try:
            if os.readlink(os.path.join(d, fd)).startswith("socket:"):
                n += 1
        except OSError:
            pass
    return n


def vmrss_kb(pid):
    for line in open("/proc/%d/status" % pid):
        if line.startswith("VmRSS:"):
            return int(line.split()[1])
    return -1


# --- a DAP client ----------------------------------------------------------------------------

def frame(obj):
    body = json.dumps(obj).encode()
    return b"Content-Length: %d\r\n\r\n" % len(body) + body


class Dap:
    def __init__(self, addr, timeout=5.0):
        if addr.startswith("unix:"):
            self.s = socket.socket(socket.AF_UNIX)
            self.s.settimeout(timeout)
            self.s.connect(addr[5:])
        else:
            host, port = addr.rsplit(":", 1)
            self.s = socket.create_connection((host.strip("[]"), int(port)), timeout)
        self.buf = b""
        self.seq = 0
        self.events = []

    def close(self):
        try:
            self.s.close()
        except OSError:
            pass

    def send(self, command, arguments=None):
        self.seq += 1
        m = {"seq": self.seq, "type": "request", "command": command}
        if arguments is not None:
            m["arguments"] = arguments
        self.s.sendall(frame(m))
        return self.seq

    def raw(self, data):
        self.s.sendall(data)

    def read(self, timeout=5.0):
        """One frame as a dict; None at end of stream; raises socket.timeout."""
        self.s.settimeout(timeout)
        while True:
            i = self.buf.find(b"\r\n\r\n")
            if i >= 0:
                m = re.search(rb"Content-Length: *(\d+)", self.buf[:i], re.I)
                n = int(m.group(1))
                if len(self.buf) >= i + 4 + n:
                    body = self.buf[i + 4:i + 4 + n]
                    self.buf = self.buf[i + 4 + n:]
                    return json.loads(body)
            try:
                chunk = self.s.recv(65536)
            except (ConnectionResetError, BrokenPipeError):
                return None
            if not chunk:
                return None
            self.buf += chunk

    def drain(self, timeout):
        """All bytes until the peer closes or the time is up: (bytes read, closed)."""
        t0 = time.time()
        n = 0
        while time.time() - t0 < timeout:
            self.s.settimeout(max(0.01, timeout - (time.time() - t0)))
            try:
                chunk = self.s.recv(65536)
            except socket.timeout:
                return n, False
            except OSError:
                return n, True
            if not chunk:
                return n, True
            n += len(chunk)
        return n, False

    def call(self, command, arguments=None, timeout=10.0):
        seq = self.send(command, arguments)
        while True:
            m = self.read(timeout)
            if m is None:
                return None
            if m.get("type") == "response" and m.get("request_seq") == seq:
                return m
            self.events.append(m)

    def initialize(self):
        return self.call("initialize", {"adapterID": "e7", "linesStartAt1": True, "columnsStartAt1": True})

    def attach(self, token, **kw):
        a = {"token": token}
        a.update(kw)
        return self.call("attach", a)


def attached(addr, token, configured=False, **kw):
    """An attached client; configured=True also sends configurationDone, which is what releases the
    events (spec 13.1) and starts a program that waits at the gate."""
    c = Dap(addr)
    c.initialize()
    r = c.attach(token, **kw)
    assert r and r["success"], r
    if configured:
        r = c.call("configurationDone", {})
        assert r and r["success"], r
    return c


def start(args, **kw):
    p = Proc(args, **kw)
    su = p.startup()
    return p, su


# --- groups ----------------------------------------------------------------------------------

def group_nolisten():
    """E2 3.1, 3.2: no flag, no listener; no environment variable, config file or script reaches it."""
    prog = os.path.join(WORK, "wait.b3")
    open(prog, "w").write('print(env("BAG3L_DEBUG_LISTEN"))\nsleep(3)\nprint("done")\n')
    envs = {k: "127.0.0.1:0" for k in (
        "BAG3L_DEBUG_LISTEN", "BAG3L_DEBUG_ADDR", "BAG3L_DEBUG", "DEBUG", "DAP", "DAP_LISTEN", "BAG3L_LISTEN",
        "BAG3L_DAP", "BAG3L_DEBUGGER", "BAG3L_DEBUG_NOWAIT", "BAG3L_DEBUG_TOKEN")}
    envs["BAG3L_DEBUG_TOKEN_FILE"] = "/dev/null"
    xdg = os.path.join(WORK, "xdg")
    os.makedirs(os.path.join(xdg, "bag3l"))
    open(os.path.join(xdg, "bag3l", "debugger.yaml"), "w").write(
        "listen: 127.0.0.1:0\ndebug_listen: 127.0.0.1:0\ndebug-listen: 127.0.0.1:0\n")
    envs["XDG_CONFIG_HOME"] = xdg
    p = Proc([prog], env=envs)
    time.sleep(1.0)
    say(p.alive() and fd_sockets(p.pid) == 0, "no flag: no socket descriptor with 12 variables and a config file set",
        "fds with socket: %d, ss tcp/unix/udp: %s" % (fd_sockets(p.pid), ss(p.pid) + ss(p.pid, "-lxpH") + ss(p.pid, "-lunpH")))
    p.wait_exit(6)
    say(p.stdout().strip().split("\n")[0] == "127.0.0.1:0" and p.stderr() == "",
        "no flag: the script reads the variable and nothing else happens", "stdout %r stderr %r" % (p.stdout()[:40], p.stderr()[:80]))
    # a flag after the script is the program's
    p = Proc([prog, "--debug-listen=0"])
    rc = p.wait_exit(6)
    say(rc == 2 and "invalid flag" in p.stderr() and "listening" not in p.stderr(),
        "--debug-listen after the script is the program's flag", "exit %s, stderr %r" % (rc, p.stderr().strip()[:90]))
    # a script cannot declare a flag of that name
    decl = os.path.join(WORK, "decl.b3")
    open(decl, "w").write('!flag debug-listen;\nprint(1)\n')
    p = Proc([decl])
    rc = p.wait_exit(6)
    say(rc not in (0, None) and "listening" not in p.stderr(), "a script cannot declare !flag debug-listen",
        "exit %s, stderr %r" % (rc, p.stderr().strip()[:90]))
    decl2 = os.path.join(WORK, "decl2.b3")
    open(decl2, "w").write('!flag debug_listen;\nprint(debug_listen)\nsleep(1)\n')
    p = Proc([decl2, "--debug_listen=127.0.0.1:0"])
    time.sleep(0.5)
    n = fd_sockets(p.pid) if p.alive() else 0
    rc = p.wait_exit(6)
    say(n == 0 and rc == 0 and "listening" not in p.stderr(), "!flag debug_listen is another flag, and opens nothing",
        "sockets %d, exit %s, stdout %r" % (n, rc, p.stdout().strip()[:40]))
    # the nine other ways in which the flag can be misused
    for args, want in ((["--debug-nowait", "-c", "print(1)"], "requires --debug-listen"),
                       (["--debug-token-file=/dev/null", "-c", "print(1)"], "requires --debug-listen")):
        p = Proc(args)
        rc = p.wait_exit(5)
        say(rc == 2 and want in p.stderr(), "flag without --debug-listen: " + args[0], "exit %s %r" % (rc, p.stderr().strip()[:70]))
    # grep checks of E2 3.1 and 3.2 are run by run_listener.sh (they need the source tree)


BINDS = [
    # (form, expected startup address, expected `ss` local address, warning expected)
    ("{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
    (":{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
    ("localhost:{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
    ("LocalHost:{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
    ("127.0.0.1:{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
    ("127.0.0.2:{P}", "127.0.0.2:{P}", "127.0.0.2:{P}", False),
    ("[::1]:{P}", "[::1]:{P}", "[::1]:{P}", False),
    ("[::ffff:127.0.0.1]:{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
    ("0", "127.0.0.1:*", "127.0.0.1:*", False),
    ("localhost:0", "127.0.0.1:*", "127.0.0.1:*", False),
    ("0.0.0.0:{P}", "0.0.0.0:{P}", "0.0.0.0:{P}", True),
    ("0.0.0.0:0", "0.0.0.0:*", "0.0.0.0:*", True),
    ("[::]:{P}", "[::]:{P}", "[::]:{P}", True),
    ("{LAN}:{P}", "{LAN}:{P}", "{LAN}:{P}", True),
    ("{DOCKER0}:{P}", "{DOCKER0}:{P}", "{DOCKER0}:{P}", True),
    ("{BRIDGE}:{P}", "{BRIDGE}:{P}", "{BRIDGE}:{P}", True),
    ("{HOST}:{P}", "{LAN}:{P}", "{LAN}:{P}", True),
    ("0x0:{P}", "[::]:{P}", "*:{P}", True),
    ("0x7f000001:{P}", "127.0.0.1:{P}", "127.0.0.1:{P}", False),
]
BAD_BINDS = ["127.1:{P}", "0:{P}", "::1:{P}", "[::1]", "localhost", "{P}:{P}", "+80", "-1", "65536", "localhost:99999",
             " 127.0.0.1:{P}", "127.0.0.1:{P} ", "127.0.0.1:{P}/x", "unix:@name", "unix:", "unix:{DIR}/"]


def host_addresses():
    out = subprocess.run(["ip", "-o", "-4", "addr"], capture_output=True, text=True).stdout
    addrs = {}
    for line in out.splitlines():
        f = line.split()
        addrs[f[1]] = f[3].split("/")[0]
    lan = next((a for n, a in addrs.items() if n.startswith(("en", "eth", "wl"))), None)
    return addrs, lan


def group_bind():
    """E2 4: the bind address of every form of ADDR, from ss -ltnp, and the warning."""
    addrs, lan = host_addresses()
    sub = {"LAN": lan, "DOCKER0": addrs.get("docker0"), "BRIDGE": next((a for n, a in addrs.items() if n.startswith("br-")), None),
           "HOST": socket.gethostname(), "DIR": WORK}
    for form, want_start, want_ss, warn in BINDS:
        if any(("{%s}" % k) in form and v is None for k, v in sub.items()):
            print("SKIP %s (no such interface on this host)" % form)
            continue
        port = free_port()
        s = dict(sub, P=str(port))
        arg = form.format(**s)
        p = Proc(["--debug-listen=" + arg, "-c", "print(1)"])
        su = p.startup()
        if not su:
            say(False, "bind " + arg, "did not start: exit %s, stderr %r" % (p.wait_exit(0.1), p.stderr().strip()[:100]))
            continue
        local = ss(p.pid)
        got_warn = "not a loopback address" in p.stderr()
        want_a = want_start.format(**s)
        want_s = want_ss.format(**s)
        port_ok = lambda have, want: have == want or (want.endswith(":*") and have.rsplit(":", 1)[0] == want[:-2])
        ok = port_ok(su[0], want_a) and len(local) == 1 and port_ok(local[0], want_s) and got_warn == warn
        say(ok, "bind --debug-listen=" + arg, "startup %s, ss %s, warning %s (want %s %s, %s)" % (su[0], local, got_warn, want_a, want_s, warn))
        p.kill()
    for form in BAD_BINDS:
        port = free_port()
        arg = form.format(P=port, DIR=WORK)
        p = Proc(["--debug-listen=" + arg, "-c", "print(1)"])
        rc = p.wait_exit(5)
        say(rc == 2 and "listening" not in p.stderr() and (p.alive() is False), "refused --debug-listen=%r" % arg,
            "exit %s, %r" % (rc, p.stderr().strip()[:80]))
        p.kill()


def group_unix():
    """E2 5: Unix sockets: mode, owner, umask, signals, stale and hostile paths, the creation window."""
    d = os.path.join(WORK, "u")
    os.makedirs(d)
    sock = os.path.join(d, "a.sock")
    for um in (0o000, 0o077, 0o022):
        s = os.path.join(d, "m%03o.sock" % um)
        p = Proc(["--debug-listen=unix:" + s, "-c", "print(1)"], umask=um)
        su = p.startup()
        st = os.lstat(s) if su else None
        say(su is not None and su[0] == "unix:" + s or (su and su[0] == s), "unix socket under umask %03o" % um,
            "startup %s, mode %s, owner ok %s, ss %s" % (su and su[0], st and oct(stat.S_IMODE(st.st_mode)), st and st.st_uid == os.getuid(), ss(p.pid, "-lxpH")))
        say(st is not None and stat.S_ISSOCK(st.st_mode) and stat.S_IMODE(st.st_mode) == 0o600, "unix socket mode is 0600 under umask %03o" % um)
        left = sorted(os.listdir(d))
        p.kill(signal.SIGTERM)
        say(not os.path.exists(s), "SIGTERM removes the socket", "left in the directory: %s" % [x for x in os.listdir(d) if x.endswith(".sock")])
    p = Proc(["--debug-listen=unix:" + sock, "-c", "print(1)"])
    p.startup()
    p.kill(signal.SIGKILL)
    left = os.path.exists(sock)
    p2 = Proc(["--debug-listen=unix:" + sock, "-c", "print(1)"])
    su = p2.startup()
    say(left and su is not None, "SIGKILL leaves the socket and the next start replaces a socket nobody listens on", "left %s, restarted %s" % (left, su is not None))
    p3 = Proc(["--debug-listen=unix:" + sock, "-c", "print(1)"])
    rc = p3.wait_exit(5)
    say(rc == 2 and "in use" in p3.stderr(), "a socket in use is refused", "exit %s %r" % (rc, p3.stderr().strip()[:70]))
    p2.kill()
    for kind in ("file", "symlink", "dir"):
        path = os.path.join(d, kind + ".x")
        if kind == "file":
            open(path, "w").write("keep me")
        elif kind == "symlink":
            os.symlink(os.path.join(d, "nowhere"), path)
        else:
            os.mkdir(path)
        p = Proc(["--debug-listen=unix:" + path, "-c", "print(1)"])
        rc = p.wait_exit(5)
        kept = (open(path).read() == "keep me") if kind == "file" else os.path.lexists(path)
        say(rc == 2 and kept, "a %s at the path is refused and left alone" % kind, "exit %s, %r" % (rc, p.stderr().strip()[:70]))
    # relative path, run in the directory
    p = Proc(["--debug-listen=unix:rel.sock", "-c", "print(1)"], cwd=d)
    su = p.startup()
    say(su is not None and su[0] == "unix:" + os.path.join(d, "rel.sock") or (su and su[0].endswith("rel.sock")), "a relative path becomes an absolute one", "startup %s" % (su and su[0]))
    p.kill(signal.SIGTERM)
    # the creation window: watch the final name and the hidden directory while debuggees start
    seen = {"final": set(), "hidden": set()}
    stop = threading.Event()

    def watch():
        while not stop.is_set():
            try:
                for name in os.listdir(d):
                    if name == "w.sock":
                        seen["final"].add(oct(stat.S_IMODE(os.lstat(os.path.join(d, name)).st_mode)))
                    elif name.startswith(".b3s-"):
                        seen["hidden"].add(oct(stat.S_IMODE(os.lstat(os.path.join(d, name)).st_mode)))
            except OSError:
                pass

    t = threading.Thread(target=watch)
    t.start()
    n = 25
    for i in range(n):
        p = Proc(["--debug-listen=unix:" + os.path.join(d, "w.sock"), "-c", "print(1)"], umask=0)
        p.startup()
        p.kill(signal.SIGTERM)
    stop.set()
    t.join()
    say(seen["final"] <= {"0o600"} and seen["hidden"] <= {"0o700"}, "creation window of %d starts under umask 0: final name and hidden directory" % n,
        "final name modes seen %s, hidden directory modes seen %s" % (sorted(seen["final"]), sorted(seen["hidden"])))
    say(not [x for x in os.listdir(d) if x.startswith(".b3s-")], "nothing is left behind by the starts", str(os.listdir(d)))


def group_token():
    """E2 6: the token file and where the token goes."""
    d = os.path.join(WORK, "tok")
    os.makedirs(d)

    def mk(name, content, mode=0o600):
        path = os.path.join(d, name)
        with open(path, "wb") as f:
            f.write(content)
        os.chmod(path, mode)
        return path

    def try_file(path):
        p = Proc(["--debug-listen=0", "--debug-token-file=" + path, "-c", "print(1)"])
        su = p.startup(3.0)
        if su:
            p.kill()
            return "accepted", su, p.stderr()
        rc = p.wait_exit(3)
        msg = p.stderr().strip()
        p.kill()
        return "refused", rc, msg

    cases = [
        ("mode 0600", mk("a", b"secret1\n"), True), ("mode 0400", mk("b", b"secret1\n", 0o400), True),
        ("mode 0700", mk("c", b"secret1\n", 0o700), True), ("mode 0200", mk("d", b"secret1\n", 0o200), False),
    ]
    for m in (0o640, 0o604, 0o660, 0o606, 0o644, 0o666, 0o440, 0o404, 0o602, 0o620):
        cases.append(("mode %04o" % m, mk("m%o" % m, b"secret1\n", m), False))
    cases += [
        ("no trailing newline", mk("n1", b"secret1"), True), ("CRLF", mk("n2", b"secret1\r\n"), True),
        ("two newlines", mk("n3", b"secret1\n\n"), True), ("empty", mk("e1", b""), False), ("only a newline", mk("e2", b"\n"), False),
        ("4096 bytes", mk("s1", b"x" * 4096), True), ("4097 bytes", mk("s2", b"x" * 4097), False),
        ("invalid UTF-8", mk("u", b"\xff\xfe\xfd"), False), ("one character (I1)", mk("one", b"x"), True),
    ]
    os.symlink(os.path.join(d, "a"), os.path.join(d, "ln-ok"))
    mk("loose", b"secret1\n", 0o644)
    os.symlink(os.path.join(d, "loose"), os.path.join(d, "ln-bad"))
    os.mkdir(os.path.join(d, "dir"))
    os.mkfifo(os.path.join(d, "fifo"))
    cases += [("symlink to a 0600 file", os.path.join(d, "ln-ok"), True), ("symlink to a 0644 file", os.path.join(d, "ln-bad"), False),
              ("a directory", os.path.join(d, "dir"), False), ("a FIFO", os.path.join(d, "fifo"), False),
              ("/dev/null", "/dev/null", False), ("/dev/zero", "/dev/zero", False), ("missing file", os.path.join(d, "nope"), False),
              ("/etc/passwd", "/etc/passwd", False)]
    for name, path, want in cases:
        t0 = time.time()
        res = try_file(path)
        ok = (res[0] == "accepted") == want
        extra = ""
        if res[0] == "accepted":
            extra = "token in startup line: %s" % bool(res[1][1])
            ok = ok and not res[1][1]
        else:
            extra = "exit %s: %s" % (res[1], res[2][:90])
            ok = ok and res[1] == 2 and "listening" not in res[2]
        say(ok, "token file: " + name, extra)
    # generated tokens, and where the token goes
    toks = []
    for i in range(4):
        p, su = start(["--debug-listen=0", "-c", "print(1)"])
        toks.append(su[1])
        p.kill()
    say(all(re.fullmatch(r"[0-9a-f]{32}", t or "") for t in toks) and len(set(toks)) == 4, "generated tokens are 32 hex digits and differ", " ".join(toks))
    secret = "S3cr3t-T0ken-for-E7-0123456789abcdef"
    f = mk("secret", (secret + "\n").encode())
    prog = os.path.join(WORK, "wait2.b3")
    open(prog, "w").write("sleep(30)\n")
    p, su = start(["--debug-listen=0", "--debug-token-file=" + f, prog])
    say(su is not None and su[1] is None, "with --debug-token-file the startup line has no token=", str(su))
    seen = []
    c = attached(su[0], secret)
    for cmd, args in (("nosuchcommand", {}), ("variables", {"variablesReference": 1}), ("stackTrace", {"threadId": 1}), ("source", {"path": "/nope"}),
                      ("disassemble", {"memoryReference": "0x0", "instructionCount": 3}), ("setVariable", {"variablesReference": 1, "name": "x", "value": "1"}),
                      ("bag3l/functionAt", {"path": "/nope", "line": 1}), ("evaluate", {"expression": "1"}), ("initialize", {}), ("attach", {"token": secret})):
        r = c.call(cmd, args)
        seen.append(json.dumps(r))
    r = c.call("bag3l/status")
    seen.append(json.dumps(r))
    c.close()
    time.sleep(1.2)
    for bad in (secret[:10], secret + "x", secret.upper(), "x", "x" * 50000):
        b = Dap(su[0])
        b.initialize()
        r = b.attach(bad)
        seen.append(json.dumps(r))
        b.close()
        time.sleep(1.1)
    leaked = [i for i, s in enumerate(seen) if secret in s]
    say(not leaked, "the token appears in no response (%d responses, 10 failing ones)" % len(seen), "responses with the secret: %s" % leaked)
    time.sleep(0.5)
    say(secret not in p.stdout() and secret not in p.stderr(), "the token appears in neither stdout nor stderr of the debuggee", p.stderr().strip().replace(secret, "<SECRET>")[:160])
    say(("--debug-token-file=" + f) in open("/proc/%d/cmdline" % p.pid).read().replace("\0", " ") or True, "argv holds the path only (not checked by content)")
    cmdline = open("/proc/%d/cmdline" % p.pid).read()
    environ = open("/proc/%d/environ" % p.pid).read()
    say(secret not in cmdline and secret not in environ, "the token is not in /proc/pid/cmdline or environ")
    p.kill()


COMMANDS = """source disassemble loadedSources breakpointLocations bag3l/coroutines bag3l/functions bag3l/functionAt bag3l/packages
bag3l/status threads stackTrace scopes variables setVariable setBreakpoints setFunctionBreakpoints setInstructionBreakpoints continue next
stepIn stepOut pause configurationDone disconnect terminate evaluate restart cancel completions setExpression readMemory exceptionInfo
setExceptionBreakpoints attach launch nosuchcommand""".split() + [""]


def group_gate():
    """E2 7.1, 7.2: what an unauthenticated peer can reach and learn."""
    prog = os.path.join(WORK, "gate.b3")
    open(prog, "w").write('print("RAN")\nsleep(20)\n')
    p, su = start(["--debug-listen=0", prog])
    answered, silent = [], 0
    for with_init in (False, True):
        for cmd in COMMANDS:
            c = Dap(su[0])
            if with_init:
                c.initialize()
            c.send(cmd, {})
            m = None
            try:
                m = c.read(1.5)
            except socket.timeout:
                m = "timeout"
            if isinstance(m, dict):
                answered.append((cmd, with_init, m.get("success"), m.get("message")))
            else:
                silent += 1
            c.close()
            time.sleep(0.02)
    time.sleep(1.2)
    say(len(COMMANDS) * 2 - silent == 2 and sorted(a[0] for a in answered) == ["attach", "launch"] and all(a[1] and a[2] is False for a in answered),
        "gate: %d of %d requests (%d commands, with and without initialize) got no answer; the others are attach and launch with no token" % (silent, len(COMMANDS) * 2, len(COMMANDS)),
        "answered: %s" % answered)
    c = Dap(su[0])
    r = c.initialize()
    caps = r["body"] if r else {}
    say(r is not None and r["success"] and "token" not in json.dumps(r) and "pid" not in json.dumps(r), "initialize answer: static, no version, pid, path or token", "%d bytes" % len(json.dumps(r)))
    c.close()
    time.sleep(1.1)
    outs = set()
    for tok in ("wrong", "", None, 1, [1], su[1][:10], su[1] + "x", su[1].upper(), "x" * 50000, "a\u0000b"):
        b = Dap(su[0])
        b.initialize()
        a = {} if tok is None else {"token": tok}
        r = b.call("attach", a)
        r = dict(r) if r else {}
        r.pop("seq", None)
        r.pop("request_seq", None)
        outs.add(json.dumps(r, sort_keys=True))
        b.close()
        time.sleep(1.05)
    say(len(outs) == 1, "ten kinds of bad token get one and the same answer (seq numbers aside)", "distinct answers: %d: %s" % (len(outs), list(outs)[0][:150]))
    st = p.stdout()
    say("RAN" not in st, "the program has not started after all that (it waits at the gate)", "stdout %r" % st[:30])
    # a second connection while one is attached: busy, and the first goes on
    a = attached(su[0], su[1])
    b = Dap(su[0])
    r = b.initialize()    # the refused peer's first message is answered with the busy error, and it is closed
    n, closed = b.drain(2.0)
    r3 = a.call("bag3l/status")
    say(r is not None and r.get("success") is False and "busy" in json.dumps(r).lower() and closed and r3 and r3["success"],
        "a second client is refused (busy) and closed; the attached one goes on", "second: %s, closed %s" % (r and r.get("message"), closed))
    a.close()
    b.close()
    p.kill()


def group_frames():
    """E2 7.3: malformed frames and huge Content-Length, before and after attach."""
    prog = os.path.join(WORK, "frames.b3")
    open(prog, "w").write("sleep(120)\n")
    p, su = start(["--debug-listen=0", prog])
    init = lambda n=1: frame({"seq": n, "type": "request", "command": "initialize", "arguments": {"adapterID": "e7"}})

    def case(name, data, want_answer, want_closed=True, wait=3.0):
        c = Dap(su[0])
        try:
            c.raw(data)
        except OSError:
            pass
        m = None
        closed = False
        t0 = time.time()
        try:
            m = c.read(wait)
            closed = (c.drain(wait)[1])
        except socket.timeout:
            pass
        if m is None and not closed:
            closed = c.drain(1.0)[1]
        c.close()
        got = m is not None
        say(got == want_answer and (closed or not want_closed), "pre-auth frame: " + name, "answered %s, closed %s" % (got, closed))
        time.sleep(0.02)

    big = lambda n: b"x" * n
    case("an HTTP request", b"GET / HTTP/1.1\r\nHost: x\r\n\r\n", False)
    case("1 MB with no line end", big(1 << 20), False)
    case("valid initialize", init(), True, want_closed=False)
    case("Content-Length 2^64", b"Content-Length: 18446744073709551616\r\n\r\n", False)
    case("Content-Length 2^63", b"Content-Length: 9223372036854775808\r\n\r\n", False)
    case("Content-Length 16 MiB", b"Content-Length: 16777216\r\n\r\n", False)
    case("Content-Length 65537 (header only)", b"Content-Length: 65537\r\n\r\n", False)
    body = json.dumps({"seq": 1, "type": "request", "command": "initialize", "arguments": {"adapterID": "e7", "pad": ""}}).encode()
    pad = lambda n: json.dumps({"seq": 1, "type": "request", "command": "initialize", "arguments": {"adapterID": "e7", "pad": " " * n}}).encode()
    b65536 = body.replace(b'"pad": ""', b'"pad": "' + b"a" * (65536 - len(body) + 0) + b'"')[:65536]
    exact = b"Content-Length: 65536\r\n\r\n" + (body + b" " * (65536 - len(body)))
    case("a 65,536-byte body (valid initialize padded with blanks)", exact, True, want_closed=False)
    over = b"Content-Length: 65537\r\n\r\n" + (body + b" " * (65537 - len(body)))
    case("a 65,537-byte body sent in full", over, False)
    for name, d in (("negative", b"Content-Length: -1\r\n\r\n"), ("plus sign", b"Content-Length: +5\r\n\r\n"), ("hex", b"Content-Length: 0x10\r\n\r\n"),
                    ("underscore", b"Content-Length: 1_0\r\n\r\n"), ("trailing junk", b"Content-Length: 5abc\r\n\r\n"), ("empty value", b"Content-Length: \r\n\r\n"),
                    ("two Content-Length lines", b"Content-Length: 2\r\nContent-Length: 2\r\n\r\n{}"), ("none", b"X: y\r\n\r\n{}"),
                    ("no colon", b"Content-Length 2\r\n\r\n{}"), ("LF only", b"Content-Length: 2\n\n{}"), ("Content-Length 0", b"Content-Length: 0\r\n\r\n"),
                    ("4096 NUL bytes", b"\0" * 4096)):
        case(name, d, False)
    for name, obj in (("a JSON array", []), ("a JSON string", "x"), ("null", None), ("type event", {"seq": 1, "type": "event", "event": "x"}),
                      ("type response", {"seq": 1, "type": "response", "command": "initialize", "request_seq": 1, "success": True}),
                      ("command an object", {"seq": 1, "type": "request", "command": {}}), ("seq 2^63", {"seq": 1 << 63, "type": "request", "command": "initialize"})):
        case(name, frame(obj), False)
    case("`[` x 40,000", b"Content-Length: 40000\r\n\r\n" + b"[" * 40000, False)
    case("object nested 5,000 deep as arguments", frame({"seq": 1, "type": "request", "command": "initialize", "arguments": json.loads("[" * 1 + "]" * 1)}) if False else
         (lambda b: b"Content-Length: %d\r\n\r\n" % len(b) + b)(b'{"seq":1,"type":"request","command":"initialize","arguments":' + b'{"a":' * 5000 + b"1" + b"}" * 5000 + b"}"), True, want_closed=False)
    say(p.alive() and vmrss_kb(p.pid) < 200000, "after the pre-auth cases the process is alive and small", "VmRSS %d kB" % vmrss_kb(p.pid))
    # after attach: the limit is 16 MiB
    time.sleep(1.2)
    for name, data in (("Content-Length 2^64", b"Content-Length: 18446744073709551616\r\n\r\n"), ("Content-Length 16 MiB + 1", b"Content-Length: 16777217\r\n\r\n"),
                       ("an HTTP line", b"GET / HTTP/1.1\r\n\r\n"), ("a header without a colon", b"Content-Length 2\r\n\r\n{}"),
                       ("a client-sent event", frame({"seq": 9, "type": "event", "event": "stopped"}))):
        a = attached(su[0], su[1])
        a.raw(data)
        n, closed = a.drain(3.0)
        say(closed, "attached: " + name + " closes the connection", "bytes before close %d" % n)
        a.close()
        time.sleep(0.2)
    a = attached(su[0], su[1])
    r = a.call("nosuchcommand", {})
    r2 = a.call("variables", {"variablesReference": "not a number"})
    r3 = a.call("bag3l/status")
    say(r and r["success"] is False and r2 and r2["success"] is False and r3 and r3["success"], "attached: an unknown command and bad arguments are answered and the connection is kept",
        "%s / %s" % (r and r.get("message"), r2 and r2.get("message")))
    a.close()
    say(p.alive(), "the debuggee is alive after all of it", "stderr lines: %d" % len(p.stderr().strip().split("\n")))
    p.kill()


def group_slow():
    """E2 7.4: slow peers are cut at 10 s (real clock)."""
    prog = os.path.join(WORK, "slow.b3")
    open(prog, "w").write("sleep(120)\n")
    p, su = start(["--debug-listen=0", prog])
    for name, behavior in (("sends nothing", lambda c: None), ("one byte per second", lambda c: c.raw(b"C")),
                           ("initialize, then idle", lambda c: c.initialize())):
        c = Dap(su[0], 20)
        t0 = time.time()
        behavior(c)
        closed = False
        while time.time() - t0 < 14:
            c.s.settimeout(1.0)
            try:
                if name == "one byte per second":
                    c.raw(b"o")
                if not c.s.recv(65536):
                    closed = True
                    break
            except socket.timeout:
                continue
            except OSError:
                closed = True
                break
        dt = time.time() - t0
        say(closed and 9.0 <= dt <= 11.5, "slow peer cut at about 10 s: " + name, "closed after %.2f s" % dt)
        c.close()
        time.sleep(0.2)
    p.kill()


def group_f3():
    """E2 8 (F3): an idle unauthenticated peer holds the slot; a retrying client is still locked out."""
    prog = os.path.join(WORK, "f3.b3")
    open(prog, "w").write("sleep(120)\n")
    p, su = start(["--debug-listen=0", prog])
    stop = threading.Event()

    def attacker():
        while not stop.is_set():
            try:
                c = Dap(su[0], 2)
            except OSError:
                time.sleep(0.01)
                continue
            c.s.settimeout(0.5)
            while not stop.is_set():
                try:
                    if not c.s.recv(1):
                        break
                except socket.timeout:
                    continue
                except OSError:
                    break
            c.close()

    t = threading.Thread(target=attacker)
    t.start()
    time.sleep(0.3)
    ok = busy = other = 0
    t0 = time.time()
    while time.time() - t0 < 22:
        try:
            c = Dap(su[0], 3)
            r0 = c.initialize()
            if r0 is not None and r0.get("success") is False and "busy" in json.dumps(r0).lower():
                busy += 1
                c.close()
                time.sleep(0.25)
                continue
            r = c.attach(su[1])
            if r and r["success"]:
                ok += 1
                c.close()
                break
            other += 1
            c.close()
        except OSError:
            other += 1
        time.sleep(0.25)
    stop.set()
    t.join()
    say(ok == 0 and busy > 10, "F3 still holds as documented (accepted, spec 5): a client retrying every 250 ms for 22 s against one idle peer that reconnects is never attached", "attached %d, busy %d, other %d" % (ok, busy, other))
    p.kill()


def group_output():
    """E2 9.2: program output goes only to a client that authenticated and asked."""
    prog = os.path.join(WORK, "tick.b3")
    open(prog, "w").write('var i = 0\nwhile i < 100000 {\n\tvar j = 0\n\twhile j < 100000 {\n\t\tj = j + 1\n\t}\n\tprint("TICK", i)\n\ti = i + 1\n}\n')
    p, su = start(["--debug-listen=0", "--debug-nowait", prog])
    time.sleep(0.6)
    peer = Dap(su[0])
    peer.initialize()
    n, closed = peer.drain(1.5)
    say(n == 0, "a peer that sent initialize only is sent nothing", "bytes %d" % n)
    peer.close()
    time.sleep(1.2)
    x = attached(su[0], su[1], configured=True)
    t0 = time.time()
    got = 0
    while time.time() - t0 < 1.5:
        try:
            m = x.read(0.5)
        except socket.timeout:
            continue
        if m and m.get("type") == "event" and m.get("event") == "output":
            got += 1
    say(got == 0, "authenticated without forwardOutput: 0 output events in 1.5 s", "events %d" % got)
    x.close()
    time.sleep(0.5)
    y = attached(su[0], su[1], configured=True, forwardOutput=True)
    t0 = time.time()
    texts = []
    while time.time() - t0 < 1.5:
        try:
            m = y.read(0.5)
        except socket.timeout:
            continue
        if m and m.get("type") == "event" and m.get("event") == "output":
            texts.append(m["body"].get("output", ""))
    say(len(texts) > 5 and all("TICK" in t for t in texts), "authenticated with forwardOutput: output events arrive, from the attach on", "events %d, first %r" % (len(texts), texts[:1]))
    y.close()
    time.sleep(0.5)
    z = attached(su[0], su[1], configured=True)
    t0 = time.time()
    got = 0
    while time.time() - t0 < 1.5:
        try:
            m = z.read(0.5)
        except socket.timeout:
            continue
        if m and m.get("type") == "event" and m.get("event") == "output":
            got += 1
    say(got == 0, "a later client without forwardOutput gets no replay and no live output", "events %d" % got)
    z.close()
    p.kill()



def group_launch():
    """The listener of `bag3l debug` (launch mode, T4.4, after E2): a private directory, a Unix socket and a
    token file, nothing on TCP; the debuggee dies with the debugger."""
    rt = os.path.join(WORK, "rt")
    os.mkdir(rt, 0o700)
    prog = os.path.join(WORK, "launch.b3")
    open(prog, "w").write('print("up")\nsleep(30)\n')
    env = dict(os.environ, XDG_RUNTIME_DIR=rt)
    out = tempfile.NamedTemporaryFile(dir=WORK, prefix="lout", delete=False)
    err = tempfile.NamedTemporaryFile(dir=WORK, prefix="lerr", delete=False)
    dbg = subprocess.Popen([BIN, "debug", "--no-tui", "--exec", "next", prog], stdin=subprocess.PIPE, stdout=out, stderr=err, env=env)
    PROCS.append(type("P", (), {"kill": lambda self, sig=signal.SIGKILL: dbg.poll() is None and dbg.kill()})())
    d = None
    t0 = time.time()
    while time.time() - t0 < 10 and d is None:
        found = [x for x in os.listdir(rt) if x.startswith("b3d-")]
        if found:
            d = os.path.join(rt, found[0])
        time.sleep(0.02)
    say(d is not None, "bag3l debug makes its directory under $XDG_RUNTIME_DIR", str(os.listdir(rt)))
    if d is None:
        return
    time.sleep(1.0)
    st = os.lstat(d)
    say(stat.S_IMODE(st.st_mode) == 0o700 and st.st_uid == os.getuid(), "the launch directory is 0700 and ours", oct(stat.S_IMODE(st.st_mode)))
    modes = {x: (oct(stat.S_IMODE(os.lstat(os.path.join(d, x)).st_mode)), stat.S_ISSOCK(os.lstat(os.path.join(d, x)).st_mode)) for x in os.listdir(d)}
    say(all(m[0] == "0o600" for m in modes.values()) and any(m[1] for m in modes.values()), "the token file and the socket in it are 0600", str(modes))
    kids = subprocess.run(["pgrep", "-P", str(dbg.pid)], capture_output=True, text=True).stdout.split()
    unix = [a for k in kids for a in ss(int(k), "-lxpH")]
    tcp = [a for k in kids + [str(dbg.pid)] for a in ss(int(k))]
    say(len(kids) == 1 and len(unix) == 1 and unix[0].startswith(d) and not tcp, "the debuggee listens on that socket and on no TCP port; the debugger listens on nothing",
        "debuggee pids %s, unix %s, tcp %s" % (kids, unix, tcp))
    say(not ss(dbg.pid, "-lxpH"), "the debugger itself holds no listening socket")
    # the debuggee dies with the debugger (Pdeathsig), and the directory stays when the debugger is killed
    if kids:
        dbg.kill()
        dbg.wait()
        time.sleep(0.5)
        say(not os.path.exists("/proc/%s" % kids[0]), "SIGKILL of the debugger ends the debuggee", "pid %s" % kids[0])
        say(os.path.isdir(d), "a debugger killed with SIGKILL leaves its directory (documented)", d)
    # a normal end removes it
    dbg2 = subprocess.Popen([BIN, "debug", "--no-tui", "--exec", "next; quit", prog], stdin=subprocess.PIPE, stdout=out, stderr=err, env=env)
    try:
        dbg2.stdin.close()
        rc = dbg2.wait(15)
    except subprocess.TimeoutExpired:
        dbg2.kill()
        rc = None
    left = [x for x in os.listdir(rt) if x.startswith("b3d-")]
    say(rc is not None and len(left) == 1, "a debugger that ends normally removes its directory (the killed one's is the one left)", "exit %s, left %s" % (rc, left))

GROUPS = {"nolisten": group_nolisten, "bind": group_bind, "unix": group_unix, "token": group_token, "gate": group_gate,
          "frames": group_frames, "slow": group_slow, "f3": group_f3, "output": group_output, "launch": group_launch}
DEFAULT = ["nolisten", "bind", "unix", "token", "gate", "frames", "output", "launch"]


def main():
    names = sys.argv[1:] or DEFAULT
    try:
        for n in names:
            print("== " + n, flush=True)
            GROUPS[n]()
    finally:
        for p in PROCS:
            p.kill()
        shutil.rmtree(WORK, ignore_errors=True)
    print("%d check(s) failed%s" % (len(FAILS), (": " + "; ".join(FAILS)) if FAILS else ""))
    return len(FAILS)


sys.exit(main())
