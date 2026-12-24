import numpy as np, cv2
from pathlib import Path

OUT = Path(r'D:/frontss/vendor/pyref')
name = 'healthy'
w, h = 256, 256
crop = np.frombuffer((OUT / (name + '_crop.rgb')).read_bytes(), dtype=np.uint8).reshape(h, w, 3)
cv2out = np.frombuffer((OUT / (name + '_cv2resize.chw')).read_bytes(), dtype=np.uint8).reshape(3, 224, 224).transpose(1, 2, 0)

def report(label, arr):
    d = np.abs(arr.astype(np.int32) - cv2out.astype(np.int32))
    print('%-28s maxDiff=%3d diffBytes=%6d mean=%.4f' % (label, d.max(), int((d != 0).sum()), d.mean()))

def axes(ow, oh, iw, ih, half=True):
    sx = iw / ow
    sy = ih / oh
    if half:
        fx = (np.arange(ow) + 0.5) * sx - 0.5
        fy = (np.arange(oh) + 0.5) * sy - 0.5
    else:
        fx = np.arange(ow) * sx
        fy = np.arange(oh) * sy
    x0 = np.floor(fx).astype(int)
    y0 = np.floor(fy).astype(int)
    ax = fx - x0
    ay = fy - y0
    x0c = np.clip(x0, 0, iw - 1)
    x1c = np.clip(x0 + 1, 0, iw - 1)
    y0c = np.clip(y0, 0, ih - 1)
    y1c = np.clip(y0 + 1, 0, ih - 1)
    return x0c, x1c, y0c, y1c, ax, ay

def bilinear_float(img, ow, oh, half=True, round_mode='round'):
    ih, iw = img.shape[:2]
    x0c, x1c, y0c, y1c, ax, ay = axes(ow, oh, iw, ih, half)
    imgf = img.astype(np.float64)
    hx = imgf[:, x0c] * (1 - ax)[None, :, None] + imgf[:, x1c] * ax[None, :, None]
    out = hx[y0c] * (1 - ay)[:, None, None] + hx[y1c] * ay[:, None, None]
    out = np.floor(out + 0.5) if round_mode == 'round' else np.floor(out)
    return np.clip(out, 0, 255).astype(np.uint8)

def fixed5(img, ow, oh, round_final=True, weight_round=False):
    ih, iw = img.shape[:2]
    x0c, x1c, y0c, y1c, ax, ay = axes(ow, oh, iw, ih, True)
    if weight_round:
        ax = np.floor(ax * 32 + 0.5).astype(int)
        ay = np.floor(ay * 32 + 0.5).astype(int)
    else:
        ax = np.floor(ax * 32).astype(int)
        ay = np.floor(ay * 32).astype(int)
    imgf = img.astype(np.int64)
    hx = imgf[:, x0c] * (32 - ax)[None, None, :] + imgf[:, x1c] * ax[None, None, :]
    out = hx[y0c] * (32 - ay)[:, None, None] + hx[y1c] * ay[:, None, None]
    out = (out + 512) >> 10 if round_final else out >> 10
    return np.clip(out, 0, 255).astype(np.uint8)

report('float half round', bilinear_float(crop, 224, 224, True, 'round'))
report('float half trunc', bilinear_float(crop, 224, 224, True, 'trunc'))
report('float nohalf round', bilinear_float(crop, 224, 224, False, 'round'))
report('fixed5 round', fixed5(crop, 224, 224, True))
report('fixed5 trunc', fixed5(crop, 224, 224, False))
report('fixed5 roundw truncf', fixed5(crop, 224, 224, False, True))
report('fixed5 roundw roundf', fixed5(crop, 224, 224, True, True))
report('cv2 INTER_LINEAR', cv2.resize(crop, (224, 224), interpolation=cv2.INTER_LINEAR))
