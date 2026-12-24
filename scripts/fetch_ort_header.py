
import io, os, sys, urllib.request, zipfile

URL = "https://github.com/microsoft/onnxruntime/releases/download/v1.32.0/onnxruntime-win-x64-1.32.0.zip"
OUT = r"D:/frontss/vendor/ort-release"
WANT = "onnxruntime-win-x64-1.32.0/include/onnxruntime/core/session/onnxruntime_c_api.h"

class HttpFile(io.RawIOBase):
    def __init__(self, url):
        self.url = url
        self.pos = 0
        req = urllib.request.Request(url, method="HEAD")
        with urllib.request.urlopen(req, timeout=60) as r:
            self.length = int(r.headers.get("Content-Length"))
            self.final = r.geturl()
    def seekable(self): return True
    def readable(self): return True
    def tell(self): return self.pos
    def seek(self, off, whence=0):
        if whence == 0: self.pos = off
        elif whence == 1: self.pos += off
        else: self.pos = self.length + off
        return self.pos
    def read(self, n=-1):
        if n is None or n < 0:
            n = self.length - self.pos
        if n == 0 or self.pos >= self.length:
            return b""
        end = min(self.pos + n, self.length) - 1
        req = urllib.request.Request(self.final, headers={"Range": f"bytes={self.pos}-{end}"})
        for attempt in range(5):
            try:
                with urllib.request.urlopen(req, timeout=120) as r:
                    data = r.read()
                break
            except Exception as e:
                if attempt == 4: raise
        self.pos += len(data)
        return data

f = HttpFile(URL)
print("length", f.length, flush=True)
z = zipfile.ZipFile(f)
names = z.namelist()
print("entries", len(names), flush=True)
target = [n for n in names if n.endswith("onnxruntime_c_api.h")]
print("target", target, flush=True)
if target:
    dest = os.path.join(OUT, "onnxruntime_c_api.h")
    os.makedirs(OUT, exist_ok=True)
    with open(dest, "wb") as fh:
        fh.write(z.read(target[0]))
    print("wrote", dest, os.path.getsize(dest), flush=True)
for extra in ("onnxruntime.dll", "onnxruntime.lib", "LICENSE"):
    m = [n for n in names if n.endswith("/" + extra)]
    print(extra, m[:2], flush=True)
