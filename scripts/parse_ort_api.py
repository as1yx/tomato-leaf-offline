import re, json

src = open(r'D:/frontss/vendor/ort_sys_lib.rs', encoding='utf-8').read().splitlines()
start = next(i for i, l in enumerate(src) if l.strip() == 'pub struct OrtApi {')
depth = 0
end = None
for i in range(start, len(src)):
    depth += src[i].count('{') - src[i].count('}')
    if depth == 0 and i > start:
        end = i
        break
body = src[start+1:end]

members = []
pending_gate = None
for line in body:
    s = line.strip()
    m = re.match(r'#\[cfg\(feature = .api-(\d+).\)\]', s)
    if m:
        pending_gate = int(m.group(1))
        continue
    if s.startswith('#[cfg(all(target_family') or s.startswith('#[cfg(not(all(target_family'):
        pending_gate = None
        continue
    m = re.match(r'pub ([A-Za-z_][A-Za-z0-9_]*)\s*:', s)
    if m:
        members.append({'name': m.group(1), 'min': pending_gate or 17})
        pending_gate = None
        continue
    if s.startswith('#[') or s.startswith('///'):
        continue

seen = set()
uniq = []
dups = []
for mem in members:
    if mem['name'] in seen:
        dups.append(mem['name'])
        continue
    seen.add(mem['name'])
    uniq.append(mem)

print('total', len(members), 'unique', len(uniq))
print('dups', dups[:12])
print('first 24:', [(m['name'], m['min']) for m in uniq[:24]])
print('last 10:', [(m['name'], m['min']) for m in uniq[-10:]])
want = ['CreateEnv','ReleaseEnv','CreateSessionOptions','SetIntraOpNumThreads','SetSessionGraphOptimizationLevel','ReleaseSessionOptions','CreateSession','ReleaseSession','CreateCpuMemoryInfo','ReleaseMemoryInfo','CreateTensorWithDataAsOrtValue','ReleaseValue','Run','GetTensorMutableData','GetErrorCode','GetErrorMessage','ReleaseStatus']
for w in want:
    idx = next((i for i, m in enumerate(uniq) if m['name'] == w), None)
    print(w, '->', idx, uniq[idx]['min'] if idx is not None else None)
json.dump(uniq, open(r'D:/frontss/vendor/ort_api_members.json', 'w'), indent=0)