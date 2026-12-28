"""Both ends of the tests of real traffic, on the hosts of the lab.

serve NAME PORTS [CERT]  answers TCP and UDP on every port with its name and who asked; TLS when the client begins it
ask                      reads [[source, address, port, protocol], ...] and writes the answer to each
flood                    reads the same, and sends without a pause until it is stopped
fits ADDRESS PORT        sends a datagram that may not be cut, and says how it ended
"""
import concurrent.futures, errno, json, socket, ssl, struct, sys, threading, time

LARGE = 40_000_000
NAME = b"\x03www\x03lab\x07example\x00"
ADDRESS = {1: socket.inet_aton("203.0.113.2"), 28: socket.inet_pton(socket.AF_INET6, "2001:db8:1::2")}


def plain(address):
    return address[0].replace("::ffff:", "")


def tcp(name, listener, tls):
    def one(c, who):
        with c:
            c.settimeout(60)
            if c.recv(1, socket.MSG_PEEK) == b"\x16" and tls:
                c = tls.wrap_socket(c, server_side=True)
            asked = b""
            while b"\r\n\r\n" not in asked:
                part = c.recv(65536)
                if not part:
                    return
                asked += part
            head, body = asked.split(b"\r\n\r\n", 1)
            method, path = head.split()[:2]
            say = f"{name} {plain(who)}".encode()
            if path == b"/slow":  # what an open connection goes on sending
                c.sendall(b"HTTP/1.0 200 OK\r\n\r\n")
                while True:
                    c.sendall(b"x" * 100)
                    time.sleep(0.1)
            if method == b"PUT":
                left = next(int(h.split(b":")[1]) for h in head.split(b"\r\n") if h.lower().startswith(b"content-length"))
                got = len(body)
                while got < left:
                    part = c.recv(1 << 20)
                    if not part:
                        return
                    got += len(part)
                say = str(got).encode()
            size = LARGE if path == b"/large" and method == b"GET" else len(say)
            c.sendall(b"HTTP/1.0 200 OK\r\nContent-Length: %d\r\n\r\n" % size)
            if size == LARGE:
                for _ in range(LARGE // 100_000):
                    c.sendall(bytes(100_000))
            else:
                c.sendall(say)

    def quiet(c, who):
        try:
            one(c, who)
        except (OSError, ValueError):
            pass

    while True:
        threading.Thread(target=quiet, args=listener.accept(), daemon=True).start()


def udp(name, s):
    while True:
        try:
            data, control, _, who = s.recvmsg(9000, 100)
            # answered from the address that was asked, which may not be the first one of the card
            say = lambda b: s.sendmsg([b], [(c[0], c[1], c[2][:16] + bytes(4)) for c in control], 0, who)
            if len(data) > 17 and data[4:6] == b"\x00\x01":  # a question for a name
                end = data.index(b"\x00", 12) + 5
                kind = struct.unpack("!H", data[end - 4 : end - 2])[0]
                known = data[12 : end - 4].lower() == NAME and kind in ADDRESS
                a = b"\xc0\x0c" + struct.pack("!HHIH", kind, 1, 60, len(ADDRESS[kind])) + ADDRESS[kind] if known else b""
                say(data[:2] + b"\x85\x80" + struct.pack("!HHHH", 1, bool(a), 0, 0) + data[12:end] + a)
            else:
                say(f"{name} {plain(who)}".encode())
        except (OSError, ValueError):
            pass


def serve(name, ports, cert=None):
    tls = None
    if cert:
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert)
    for port in map(int, ports.split(",")):
        for kind, run in ((socket.SOCK_STREAM, lambda s: tcp(name, s, tls)), (socket.SOCK_DGRAM, lambda s: udp(name, s))):
            s = socket.socket(socket.AF_INET6, kind)
            s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
            try:
                s.bind(("::", port))
            except OSError:
                print(f"{port} belongs to a program of the machine", flush=True)
                continue
            if kind == socket.SOCK_STREAM:
                s.listen(500)
            else:
                s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_RECVPKTINFO, 1)
            threading.Thread(target=run, args=(s,), daemon=True).start()
    threading.Event().wait()


def connect(source, address, port, protocol, wait):
    family, kind, _, _, to = socket.getaddrinfo(address, port, type=socket.SOCK_STREAM if protocol == "tcp" else socket.SOCK_DGRAM)[0]
    s = socket.socket(family, kind)
    s.settimeout(wait)
    if source:
        s.bind((source, 0))
    s.connect(to)
    return s


def ask(probe):
    try:
        with connect(*probe, 1.0) as s:
            if probe[3] == "udp":
                s.settimeout(0.5)
                for _ in range(2):
                    s.send(b"who")
                    try:
                        return s.recv(9000).decode()
                    except TimeoutError:
                        pass
                return "silent"
            s.settimeout(3)
            got = b""
            try:
                s.sendall(b"GET / HTTP/1.0\r\n\r\n")
                while part := s.recv(9000):
                    got += part
                    if got.startswith(b"SSH-"):
                        break
            except OSError:
                pass
            head, _, body = got.partition(b"\r\n\r\n")
            return body.decode() if head.startswith(b"HTTP/1.0 200") else "open"
    except TimeoutError:
        return "silent"
    except OSError as e:
        return "refused" if e.errno in (errno.ECONNREFUSED, errno.EHOSTUNREACH, errno.EACCES) else f"broken: {e}"


def flood(probes):
    while True:
        for p in probes:
            try:
                with connect(*p, 0) as s:
                    s.send(b"who")
            except OSError:
                pass  # a connection that does not wait
            time.sleep(0.002)


def fits(address, port):
    six = ":" in address
    s = connect("", address, int(port), "udp", 1)
    level, discover, mtu = (socket.IPPROTO_IPV6, 23, 24) if six else (socket.IPPROTO_IP, 10, 14)
    s.setsockopt(level, discover, 2)  # may not be cut
    size, learned = 1450 if not six else 1430, ""
    for _ in range(8):
        try:
            s.send(b"w" * size)
            s.recv(9000)
            return f"arrives{learned}"
        except TimeoutError:
            pass
        except OSError as e:
            if e.errno != errno.EMSGSIZE:
                return f"broken: {e}"
            now = s.getsockopt(level, mtu)
            size, learned = now - (48 if six else 28), f" after it learned {now}"
    return "lost"


if __name__ == "__main__":
    what, args = sys.argv[1], sys.argv[2:]
    if what == "serve":
        serve(*args)
    elif what == "fits":
        print(fits(*args))
    else:
        probes = json.load(sys.stdin)
        if what == "flood":
            flood(probes)
        with concurrent.futures.ThreadPoolExecutor(400) as pool:
            print(json.dumps(list(pool.map(ask, probes))))
