#!/usr/bin/env python3
"""attach_client.py: a real tmux client in a pseudo-terminal, fed from a FIFO.

    attach_client.py SOCKET SESSION COLS ROWS FIFO LOG

It runs `tmux -L SOCKET -f /dev/null attach -t SESSION` with TERM=xterm-256color in a pty
of COLS x ROWS, throws away what the client draws (a copy of the bytes goes to LOG), and writes
to the pty, as raw bytes, whatever is written to FIFO, as the keyboard of an xterm would. It
ends when FIFO is closed by a writer that sends the single word "quit", or when tmux ends.

Like a terminal emulator, it answers the queries that tmux makes of the terminal when a client
attaches (device attributes, the version, the colors, the size, the color scheme, synchronized
output). That matters: while tmux waits for those answers it holds a lone Esc for 500 ms instead of
escape-time (tmux log: "increasing delay (active query)"), which no real terminal causes.

This is the one thing that `tmux send-keys` cannot do: the bytes go through tmux's own input
parser and its key tables (the prefix, the extended-keys decoder, the mouse), as the bytes
from a terminal emulator do.
"""
import fcntl
import os
import pty
import select
import struct
import sys
import termios


# What an xterm answers to each query that tmux sends (the query bytes, the reply).
REPLIES = [
    (b"\x1b[c", b"\x1b[?64;1;2;6;9;15;18;21;22c"),  # primary device attributes
    (b"\x1b[>c", b"\x1b[>41;354;0c"),  # secondary device attributes
    (b"\x1b[>q", b"\x1bP>|XTerm(354)\x1b\\"),  # terminal name and version
    (b"\x1b]10;?\x1b\\", b"\x1b]10;rgb:ffff/ffff/ffff\x1b\\"),  # foreground color
    (b"\x1b]11;?\x1b\\", b"\x1b]11;rgb:0000/0000/0000\x1b\\"),  # background color
    (b"\x1b[?2026$p", b"\x1b[?2026;2$y"),  # synchronized output: supported, off
    (b"\x1b[?996n", b"\x1b[?997;1n"),  # color scheme: dark
]


def answer(fd, data, size):
    """Writes to the pty the replies of a terminal to the queries that are in data."""
    for query, reply in REPLIES:
        if query in data:
            os.write(fd, reply)
    rows, cols = size
    if b"\x1b[18t" in data:
        os.write(fd, b"\x1b[8;%d;%dt" % (rows, cols))
    if b"\x1b[14t" in data:
        os.write(fd, b"\x1b[4;%d;%dt" % (rows * 16, cols * 8))


def main():
    sock, session, cols, rows, fifo, log = sys.argv[1:7]
    cols, rows = int(cols), int(rows)
    pid, fd = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm-256color"
        os.execvp("tmux", ["tmux", "-L", sock, "-f", "/dev/null", "attach", "-t", session])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    ffd = os.open(fifo, os.O_RDONLY | os.O_NONBLOCK)
    out = open(log, "wb")
    done = False
    while not done:
        r, _, _ = select.select([fd, ffd], [], [], 0.5)
        if fd in r:
            try:
                data = os.read(fd, 65536)
            except OSError:
                break
            if not data:
                break
            out.write(data)
            out.flush()
            answer(fd, data, (rows, cols))
        if ffd in r:
            data = os.read(ffd, 65536)
            if data == b"quit\n" or data == b"quit":
                done = True
            elif data:
                os.write(fd, data)
        try:
            p, _ = os.waitpid(pid, os.WNOHANG)
            if p:
                break
        except ChildProcessError:
            break
    try:
        os.close(fd)
    except OSError:
        pass
    try:
        os.waitpid(pid, 0)
    except ChildProcessError:
        pass


if __name__ == "__main__":
    main()
