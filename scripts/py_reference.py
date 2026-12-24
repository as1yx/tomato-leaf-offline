import hashlib, json, os
from pathlib import Path

import cv2
import numpy as np
from PIL import Image, ImageOps

ROOT = Path(r'D:/frontss/app/runtime')
OUT = Path(r'D:/frontss/vendor/pyref')
OUT.mkdir(parents=True, exist_ok=True)

for name in ['healthy', 'wilt', 'lesion']:
    ext = '.png' if name == 'wilt' else '.jpg'
    src = ROOT / 'samples' / (name + ext)
    with Image.open(src) as im:
        im = ImageOps.exif_transpose(im).convert('RGB')
        w, h = im.size
        d = min(w, h)
        x, y = (w - d) // 2, (h - d) // 2
        crop = np.asarray(im.crop((x, y, x + d, y + d)))
    resized = cv2.resize(crop, (224, 224), interpolation=cv2.INTER_LINEAR)
    chw = np.ascontiguousarray(resized.transpose(2, 0, 1)[None])
    (OUT / (name + '_crop.rgb')).write_bytes(np.ascontiguousarray(crop).tobytes())
    (OUT / (name + '_crop.shape')).write_text('%d %d' % crop.shape[:2])
    (OUT / (name + '_cv2resize.chw')).write_bytes(chw.tobytes())
    digest = hashlib.sha256(chw.tobytes()).hexdigest()
    ref = ROOT / 'reference' / 'tensors' / (name + '.bin')
    same = ref.read_bytes() == chw.tobytes()
    print(name, 'crop', crop.shape, 'sha256', digest, 'matches_reference', same)
    if not same:
        a = np.frombuffer(ref.read_bytes(), dtype=np.uint8).astype(np.int32)
        b = chw.astype(np.int32).ravel()
        print('   maxdiff', int(np.abs(a - b).max()), 'meandiff', float(np.abs(a - b).mean()))
