import struct
import numpy as np
from pathlib import Path

PL = Path(r'D:/frontss/vendor/planes')
PY = Path(r'D:/frontss/vendor/pyref')

def load_planes(name):
    data = (PL / (name + '_planes.bin')).read_bytes()
    w, h, ystride, cstride, y0, c0 = struct.unpack('<6i', data[:24])
    off = 24
    y = np.frombuffer(data[off:off + ystride * h], dtype=np.uint8).reshape(h, ystride)[:, :w]
    off += ystride * h
    ch = (h + 1) // 2
    cw = (w + 1) // 2
    cb = np.frombuffer(data[off:off + cstride * ch], dtype=np.uint8).reshape(ch, cstride)[:, :cw]
    off += cstride * ch
    cr = np.frombuffer(data[off:off + cstride * ch], dtype=np.uint8).reshape(ch, cstride)[:, :cw]
    return y, cb, cr, (w, h)

def tri_upsample(plane, w, h):
    """Triangle filter 3:1 upsampling by two in both directions."""
    ch, cw = plane.shape
    rows = []
    for r in range(ch):
        t = plane[r].astype(np.int32)
        prev = np.concatenate(([t[0]], t[:-1]))
        nxt = np.concatenate((t[1:], [t[-1]]))
        a = (3 * t + nxt + 2) >> 2
        b = (prev + 3 * t + 1) >> 2
        rows.append(np.stack([a, b], axis=1).reshape(-1)[:w])
    up = np.stack(rows, axis=1) if False else np.array(rows)
    # up shape (ch, w), now vertical
    out = []
    for r in range(ch):
        prev = up[max(r - 1, 0)]
        nxt = up[min(r + 1, ch - 1)]
        t = up[r]
        a = (3 * t + nxt + 2) >> 2
        b = (prev + 3 * t + 1) >> 2
        out.append(a)
        out.append(b)
    return np.array(out)[:h, :w]

def nearest(plane, w, h):
    ch, cw = plane.shape
    ys = np.minimum(np.arange(h) // 2, ch - 1)
    xs = np.minimum(np.arange(w) // 2, cw - 1)
    return plane[np.ix_(ys, xs)]

def to_rgb(y, cb, cr, mode):
    y = y.astype(np.int32)
    cb = cb.astype(np.int32) - 128
    cr = cr.astype(np.int32) - 128
    if mode == 'float':
        r = y + 1.40200 * cr
        g = y - 0.34414 * cb - 0.71414 * cr
        b = y + 1.77200 * cb
        out = np.stack([r, g, b], axis=2)
        out = np.floor(out + 0.5)
    else:
        r = y + ((1.40200 * cr).astype(np.int32) + 0.5).astype(np.int32)
        g = y - ((0.34414 * cb).astype(np.int32) + 0.5).astype(np.int32) - ((0.71414 * cr).astype(np.int32) + 0.5).astype(np.int32)
        b = y + ((1.77200 * cb).astype(np.int32) + 0.5).astype(np.int32)
        out = np.stack([r, g, b], axis=2)
    return np.clip(out, 0, 255).astype(np.uint8)

for name in ['healthy', 'lesion']:
    y, cb, cr, (w, h) = load_planes(name)
    crop = np.frombuffer((PY / (name + '_crop.rgb')).read_bytes(), dtype=np.uint8).reshape(h, w, 3)
    print(name, 'crop', crop.shape, 'planes', y.shape, cb.shape)
    for upname, fn in [('nearest', nearest), ('tri', tri_upsample)]:
        cbu = fn(cb, w, h)
        cru = fn(cr, w, h)
        for mode in ['float', 'fixed']:
            rgb = to_rgb(y, cbu, cru, mode)
            d = np.abs(rgb.astype(np.int32) - crop.astype(np.int32))
            print('   %-8s %-6s maxDiff=%3d diffBytes=%6d mean=%.4f' % (upname, mode, d.max(), int((d != 0).sum()), d.mean()))
