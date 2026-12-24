import json
hdr = json.load(open(r'D:/frontss/vendor/ort_header_members.json'))
crate = json.load(open(r'D:/frontss/vendor/ort_api_members.json'))
cn = [m['name'] for m in crate]
print('header:', len(hdr), 'crate:', len(cn))
n = min(len(hdr), len(cn))
mismatch = [k for k in range(n) if hdr[k] != cn[k]]
print('first mismatch index:', mismatch[0] if mismatch else None)
if mismatch:
    k = mismatch[0]
    print('  header[%d]=%s crate[%d]=%s' % (k, hdr[k], k, cn[k]))
    print('  header around:', hdr[max(0,k-2):k+4])
    print('  crate  around:', cn[max(0,k-2):k+4])
hs, cs = set(hdr), set(cn)
print('header-only:', [x for x in hdr if x not in cs])
print('crate-only count:', len([x for x in cn if x not in hs]))
print('crate-only:', [x for x in cn if x not in hs])
gated = [(i, m['name'], m['min']) for i, m in enumerate(crate) if m['min'] > 17]
print('crate gated first/last idx:', gated[0][0], gated[-1][0])
print('crate gated max min:', max(m['min'] for m in crate))
print('header idx of first gated crate member:', cn.index(gated[0][1]) if gated[0][1] in hs else 'n/a')