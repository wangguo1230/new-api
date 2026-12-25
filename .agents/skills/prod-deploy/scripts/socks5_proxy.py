"""SOCKS5 relay used as an OpenSSH ProxyCommand on Windows.

OpenSSH on Windows has no built-in SOCKS5 support and this machine has no
nc / connect / plink, so ssh reaches the deployment hosts through this relay.

Usage (ssh expands %h and %p):

    ssh -p 10222 -o ProxyCommand="python socks5_proxy.py %h %p" root@HOST

Proxy address comes from SOCKS5_PROXY (default 127.0.0.1:7071); optional
SOCKS5_USER / SOCKS5_PASS for username/password auth. Set SOCKS5_VERBOSE=1 to
log the handshake to stderr.
"""

import os
import socket
import struct
import sys
import threading

RECV_SIZE = 65536


def log(message):
    if os.environ.get("SOCKS5_VERBOSE"):
        sys.stderr.write("[socks5] %s\n" % message)
        sys.stderr.flush()


def recv_exact(sock, size):
    data = b""
    while len(data) < size:
        chunk = sock.recv(size - len(data))
        if not chunk:
            raise ConnectionError("SOCKS5 proxy closed the connection")
        data += chunk
    return data


def connect_via_socks5(host, port, proxy_host, proxy_port, user=None, password=None):
    sock = socket.create_connection((proxy_host, proxy_port), timeout=30)
    methods = b"\x02" if user else b"\x00"
    sock.sendall(b"\x05" + bytes([len(methods)]) + methods)

    version, method = recv_exact(sock, 2)
    if version != 5:
        raise ConnectionError("unexpected SOCKS version %s from proxy" % version)
    if method == 0xFF:
        raise ConnectionError("SOCKS5 proxy rejected the offered auth methods")
    if method == 0x02:
        if not user:
            raise ConnectionError("SOCKS5 proxy requires username/password auth")
        sock.sendall(b"\x01" + bytes([len(user)]) + user.encode()
                     + bytes([len(password or "")]) + (password or "").encode())
        _, status = recv_exact(sock, 2)
        if status != 0:
            raise ConnectionError("SOCKS5 username/password auth failed")
    elif method != 0x00:
        raise ConnectionError("unsupported SOCKS5 auth method %s" % method)

    host_bytes = host.encode()
    request = b"\x05\x01\x00\x03" + bytes([len(host_bytes)]) + host_bytes + struct.pack(">H", port)
    sock.sendall(request)

    version, reply, _, atyp = recv_exact(sock, 4)
    if version != 5 or reply != 0:
        raise ConnectionError("SOCKS5 connect to %s:%s failed (reply=%s)" % (host, port, reply))
    if atyp == 1:
        recv_exact(sock, 4)
    elif atyp == 3:
        length = recv_exact(sock, 1)[0]
        recv_exact(sock, length)
    elif atyp == 4:
        recv_exact(sock, 16)
    else:
        raise ConnectionError("unknown SOCKS5 address type %s" % atyp)
    recv_exact(sock, 2)
    sock.settimeout(None)
    return sock


def pump_stdin_to_socket(sock):
    try:
        while True:
            data = os.read(0, RECV_SIZE)
            if not data:
                break
            sock.sendall(data)
    except OSError:
        pass
    finally:
        try:
            sock.shutdown(socket.SHUT_WR)
        except OSError:
            pass


def pump_socket_to_stdout(sock):
    try:
        while True:
            data = sock.recv(RECV_SIZE)
            if not data:
                break
            os.write(1, data)
    except OSError:
        pass


def main():
    if len(sys.argv) < 3:
        sys.stderr.write("usage: socks5_proxy.py <host> <port>\n")
        return 2

    host = sys.argv[1]
    port = int(sys.argv[2])
    proxy = os.environ.get("SOCKS5_PROXY", "127.0.0.1:7071")
    proxy_host, _, proxy_port = proxy.rpartition(":")
    proxy_host = proxy_host or "127.0.0.1"

    try:
        sock = connect_via_socks5(
            host,
            port,
            proxy_host,
            int(proxy_port),
            os.environ.get("SOCKS5_USER"),
            os.environ.get("SOCKS5_PASS"),
        )
    except Exception as error:  # surfaced to ssh as a ProxyCommand failure
        sys.stderr.write("socks5 relay error: %s\n" % error)
        return 1

    log("connected to %s:%s via %s" % (host, port, proxy))
    writer = threading.Thread(target=pump_stdin_to_socket, args=(sock,), daemon=True)
    writer.start()
    pump_socket_to_stdout(sock)
    try:
        sock.close()
    except OSError:
        pass
    writer.join(timeout=1)
    return 0


if __name__ == "__main__":
    sys.exit(main())
