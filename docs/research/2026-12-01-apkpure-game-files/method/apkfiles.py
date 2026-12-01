#!/usr/bin/env python3
"""Read single files out of the Android package of Limbus Company on APKPure
without downloading the package (about 1.5 GB): only byte ranges are fetched.

    apkfiles.py versions                      versions APKPure has
    apkfiles.py list [-o DIR]                 what the package and its APKs hold
    apkfiles.py get APK ENTRY -o FILE [--head N]
                                              one file of one APK; --head N stops
                                              after N bytes of the file
    apkfiles.py config                        the strings of TextAssetPatchConfig
    apkfiles.py literals -o FILE              the string literals of the game code

All of them take --version CODE (default: the newest). Nothing that is fetched
is installed or run. APKPure is a third-party mirror; see the README beside
this script for what was checked and what was not.
"""
import argparse, base64, collections, json, re, struct, sys, urllib.parse, urllib.request, zlib

PACKAGE = "com.ProjectMoon.LimbusCompany"
API = "https://api.pureapk.com/m/v3/cms/app_version?hl=en-US&package_name="
API_HEADERS = {"x-cv": "3172501", "x-sv": "29", "x-abis": "arm64-v8a", "x-gp": "1"}  # as EFForg/apkeep
# APKPure answers 403 to the default name of urllib; this one says what the client is.
AGENT = {"User-Agent": "apkfiles.py (research script; reads byte ranges)"}
BASE_APK, DATA_APK = PACKAGE + ".apk", "UnityDataAssetPack.apk"
CONFIG = "assets/bin/Data/b7795fcd99db8fe4c8b47c611c67639a"
METADATA = "assets/bin/Data/Managed/Metadata/global-metadata.dat"


def versions():
    req = urllib.request.Request(API + PACKAGE, headers={**API_HEADERS, **AGENT})
    body = urllib.request.urlopen(req, timeout=60).read()
    out = []
    for block in body.split(b"version_list")[1:]:
        mark = block.find(b"/b/XAPK/")
        start = block.rfind(b"https://", 0, mark)
        if mark < 0 or start < 2:
            continue
        # the URL is a protobuf string: its length is the varint before it
        n = (block[start - 2] & 0x7F) | (block[start - 1] << 7) if block[start - 2] & 0x80 else block[start - 1]
        url = block[start:start + n].decode("ascii", "replace")
        last = urllib.parse.parse_qs(urllib.parse.urlparse(url).query).get("c", [""])[0].split("|")[-1]
        try:
            meta = urllib.parse.parse_qs(base64.urlsafe_b64decode(last + "=" * (-len(last) % 4)).decode())
            code, size, name = int(meta["vc"][0]), int(meta["s"][0]), meta["vn"][0]
        except (KeyError, ValueError):
            continue
        dates = sorted(d.decode() for d in re.findall(rb"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\+00:00", block))
        # three dates: when the app came to APKPure, the version, until when the URL is good
        out.append({"name": name, "code": code, "size": size, "date": dates[-2] if len(dates) >= 2 else "", "url": url})
    if not out:
        sys.exit("APKPure listed no version")
    return out


class Remote:
    """A file on an HTTP server, read by byte ranges."""

    def __init__(self, url):
        self.url, self.fetched, self.requests = url, 0, 0
        resp = self._open(0, 0)
        self.size = int(resp.headers["Content-Range"].rsplit("/", 1)[1])
        self.modified = resp.headers.get("Last-Modified", "")
        self.url = resp.geturl()  # where the redirect led: later ranges go there
        resp.read()

    def _open(self, first, last):
        req = urllib.request.Request(self.url, headers={"Range": f"bytes={first}-{last}", **AGENT})
        resp = urllib.request.urlopen(req, timeout=120)
        self.requests += 1
        if resp.status != 206:
            sys.exit(f"the server answered {resp.status} to a range request: it would send the whole file")
        return resp

    def read(self, first, last):
        data = self._open(first, last).read()
        self.fetched += len(data)
        if len(data) != last - first + 1:
            sys.exit(f"asked for bytes {first}-{last}, got {len(data)}")
        return data


class Zip:
    """A zip that lies in remote at base, length bytes long. Only its directory is read."""

    def __init__(self, remote, base, length):
        self.remote, self.base = remote, base
        tail_len = min(length, 66000)
        tail = remote.read(base + length - tail_len, base + length - 1)
        pos = tail.rfind(b"PK\x05\x06")
        if pos < 0:
            sys.exit("not a zip")
        _, cd_size, cd_off = struct.unpack_from("<HII", tail, pos + 10)
        cd = remote.read(base + cd_off, base + cd_off + cd_size - 1)
        self.entries, p = {}, 0  # name -> (method, compressed size, size, offset of the local header)
        while cd[p:p + 4] == b"PK\x01\x02":
            method, = struct.unpack_from("<H", cd, p + 10)
            csize, usize, nlen, elen, clen = struct.unpack_from("<IIHHH", cd, p + 20)
            off, = struct.unpack_from("<I", cd, p + 42)
            self.entries[cd[p + 46:p + 46 + nlen].decode("utf-8", "replace")] = (method, csize, usize, off)
            p += 46 + nlen + elen + clen

    def data_start(self, name):
        off = self.base + self.entries[name][3]
        nlen, elen = struct.unpack_from("<HH", self.remote.read(off, off + 29), 26)
        return off + 30 + nlen + elen

    def inner(self, name):
        method, csize, _, _ = self.entries[name]
        if method != 0:
            sys.exit(f"{name} is compressed in the package: it cannot be read in place")
        return Zip(self.remote, self.data_start(name), csize)

    def read(self, name, head=None):
        """The file name, or with head at least its first head bytes (all of it if it is shorter)."""
        if name not in self.entries:
            sys.exit(f"no {name} in this archive")
        method, csize, usize, _ = self.entries[name]
        start = self.data_start(name)
        want = usize if head is None else min(head, usize)
        if method == 0:
            return self.remote.read(start, start + want - 1) if want else b""
        inflate, out, pos = zlib.decompressobj(-15), b"", 0
        while len(out) < want and pos < csize:  # a deflated file can only be read from its start
            # small steps first, for a caller that wants only the head; then large ones
            step = (256 << 10) if pos < (1 << 20) else (8 << 20)
            chunk = self.remote.read(start + pos, start + min(pos + step, csize) - 1)
            pos += len(chunk)
            out += inflate.decompress(chunk)
        return out


def package(args):
    vs = versions()
    if args.version:
        vs = [v for v in vs if v["code"] == args.version] or sys.exit(f"APKPure lists no version code {args.version}")
    v = max(vs, key=lambda v: (v["code"], v["date"]))
    remote = Remote(v["url"])
    if remote.size != v["size"]:
        sys.exit(f"APKPure lists {v['name']} with {v['size']} bytes but serves {remote.size}: not the listed file")
    print(f"# {v['name']} ({v['code']}), {v['size']:,} bytes, APKPure date {v['date']}, file modified {remote.modified}", file=sys.stderr)
    return remote, Zip(remote, 0, remote.size)


def done(remote):
    print(f"# fetched {remote.fetched:,} bytes in {remote.requests} requests", file=sys.stderr)


def cmd_versions(args):
    for v in sorted(versions(), key=lambda v: (v["code"], v["date"]), reverse=True):
        print(f"{v['name']}\t{v['code']}\t{v['size']}\t{v['date']}")


def cmd_list(args):
    remote, outer = package(args)
    for name, (method, csize, usize, _) in outer.entries.items():
        print(f"{name}\t{usize}\t{'stored' if method == 0 else 'deflated'}")
        if not name.endswith(".apk"):
            continue
        entries = outer.inner(name).entries
        kinds = collections.Counter()
        for n, e in entries.items():
            kind = re.sub(r"[0-9a-f]{32}", "<32 hex>", re.sub(r"\.split\d+$", ".split*", n))
            kind = re.sub(r"^(assets/aa/)[^/]+/.*\.bundle$", r"\1<token>/*.bundle", kind)
            kind = re.sub(r"^(res|META-INF|kotlin|lib/[^/]+)/.*", r"\1/*", kind)
            kinds[kind] += e[2]
        for kind, size in sorted(kinds.items(), key=lambda x: -x[1])[:args.top]:
            print(f"    {size:>13,}  {kind}")
        if args.out:
            with open(f"{args.out}/{name}.tsv", "w", encoding="utf-8") as f:
                for n, e in sorted(entries.items()):
                    f.write(f"{n}\t{e[2]}\t{'stored' if e[0] == 0 else 'deflated'}\n")
    done(remote)


def cmd_get(args):
    remote, outer = package(args)
    data = outer.inner(args.apk).read(args.entry, args.head)
    with open(args.out, "wb") as f:
        f.write(data)
    done(remote)


def key_bytes(text):
    """The bytes of text if it is base64 of 16 or 32 bytes, as a key or an IV is. Two values of the
    config are such, the key material of the encrypted static data; they are not printed."""
    if not re.fullmatch(r"[A-Za-z0-9+/]{22,43}={1,2}", text):
        return b""
    try:
        raw = base64.b64decode(text, validate=True)
    except ValueError:
        return b""
    return raw if len(raw) in (16, 32) else b""


def cmd_config(args):
    remote, outer = package(args)
    data = outer.inner(DATA_APK).read(CONFIG)
    for m in re.finditer(rb"[ -~]{4,}", data):
        s = m.start()
        n = struct.unpack_from("<I", data, s - 4)[0] if s >= 4 else 0
        if not 0 < n <= len(m.group(0)):
            continue  # not a string of the object (the header of the file)
        text = data[s:s + n].decode()
        print(f"<base64 of {len(key_bytes(text))} bytes, not shown>" if key_bytes(text) else text)
    done(remote)


def cmd_literals(args):
    remote, outer = package(args)
    apk = outer.inner(BASE_APK)
    head = apk.read(METADATA, 32)
    magic, version, table_off, table_size, count, data_off, data_size = struct.unpack_from("<IiIIIII", head)
    if magic != 0xFAB11BAF:
        sys.exit(f"global-metadata.dat starts with {magic:08x}, not the IL2CPP magic: it is not in the plain format")
    data = apk.read(METADATA, data_off + data_size)
    # each entry of the table is the offset of a literal in the data; a literal ends where the next
    # starts, and the last entry is the end of the data
    offsets = list(struct.unpack_from(f"<{count}I", data, table_off))
    if offsets[-1] != data_size:
        offsets.append(data_size)
    with open(args.out, "w", encoding="utf-8") as f:
        for a, b in zip(offsets, offsets[1:]):
            f.write(json.dumps(data[data_off + a:data_off + b].decode("utf-8", "replace"), ensure_ascii=False) + "\n")
    print(f"# metadata version {version}, {len(offsets) - 1} literals, {data_size:,} bytes", file=sys.stderr)
    done(remote)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--version", type=int, help="version code, e.g. 501 (default: the newest)")
    sub = p.add_subparsers(dest="cmd", required=True)
    sub.add_parser("versions").set_defaults(run=cmd_versions)
    s = sub.add_parser("list"); s.add_argument("-o", "--out"); s.add_argument("--top", type=int, default=12); s.set_defaults(run=cmd_list)
    s = sub.add_parser("get"); s.add_argument("apk"); s.add_argument("entry"); s.add_argument("-o", "--out", required=True)
    s.add_argument("--head", type=int); s.set_defaults(run=cmd_get)
    sub.add_parser("config").set_defaults(run=cmd_config)
    s = sub.add_parser("literals"); s.add_argument("-o", "--out", required=True); s.set_defaults(run=cmd_literals)
    args = p.parse_args()
    args.run(args)


if __name__ == "__main__":
    main()
