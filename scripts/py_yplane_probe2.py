import struct
import numpy as np
from pathlib import Path
from PIL import Image

PL = Path(r'D:/frontss/vendor/planes')
ROOT = Path(r'D:/frontss/app/runtime')

def load_planes(name):
    data = (PL / (name + '_planes.bin')).read_bytes()
    w, h, ystride, cstride, y0, c0 = struct.unpack('<6i', data[:24])
    off = 24
    y = np.frombuffer(data[off:off + ystride * h], dtype=np.uint8).reshape(h, ystride)[:, :w]
    return y, w, h

for name in ['healthy', 'lesion']:
    gy, w, h = load_planes(name)
    with Image.open(ROOT / 'samples' / (name + '.jpg')) as im:
        pil = im.convert('YCbCr')
    arr = np.asarray(pil)
    py = arr[:, :, 0]
    d = np.abs(gy.astype(np.int32) - py.astype(np.int32))
    print(name, 'Y plane: maxDiff=%d diffBytes=%d mean=%.4f' % (d.max(), int((d != 0).sum()), d.mean()))
    print('   go  Y[0,:8] =', gy[0, :8])
    print('   pil Y[0,:8] =', py[0, :8])
    print('   go  Y[100,:8] =', gy[100, :8])
    print('   pil Y[100,:8] =', py[100, :8])
