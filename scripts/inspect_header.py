import re, json
text = open(r'D:/frontss/vendor/onnxruntime_c_api.h', encoding='utf-8', errors='replace').read()
lines = text.splitlines()
for i, l in enumerate(lines):
    if 'ORT_API_CALL* Run)' in l or re.search(r'\bRun\)\(_In_ OrtSession', l):
        print('RUN DECL line', i+1, ':', l.strip()[:260])
        for k in range(i, min(i+12, len(lines))):
            print('   ', lines[k].strip()[:200])
        break
print()
start = text.index('struct OrtApi {')
i = text.index('{', start)
depth = 0
j = i
while True:
    if text[j] == '{': depth += 1
    elif text[j] == '}':
        depth -= 1
        if depth == 0: break
    j += 1
body = text[i+1:j]
body = re.sub(r'/\*.*?\*/', ' ', body, flags=re.S)
body = re.sub(r'//[^\n]*', ' ', body)
parts = [re.sub(r'\s+', ' ', p.strip()) for p in body.split(';')]
names, bad = [], []
for p in parts:
    if not p: continue
    m = re.search(r'\(\s*ORT_API_CALL\s*\*\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_CLASS_RELEASE\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)', p)
    if m:
        names.append('Release' + m.group(1)); continue
    m = re.match(r'ORT_API2_STATUS\(\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_API\(\s*[A-Za-z_][A-Za-z0-9_]*\s*\*?\s*,\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    bad.append(p[:110])
print('header members:', len(names), 'unparsed:', len(bad))
for b in bad[:10]: print('  BAD', b)
json.dump(names, open(r'D:/frontss/vendor/ort_header_members.json','w'), indent=0)
print()
print('header 85..100:', names[85:101])
crate = json.load(open(r'D:/frontss/vendor/ort_api_members.json'))
cn = [m['name'] for m in crate]
print('crate  85..100:', cn[85:101])
for w in ['CreateEnv','CreateSession','Run','CreateTensorWithDataAsOrtValue','GetTensorTypeAndShape','GetTensorShapeElementCount','GetTensorMutableData','ReleaseValue','ReleaseTensorTypeAndShapeInfo','GetErrorMessage','ReleaseStatus','CreateCpuMemoryInfo','SetIntraOpNumThreads','SetSessionGraphOptimizationLevel','ReleaseEnv','ReleaseSession','ReleaseSessionOptions','ReleaseMemoryInfo']:
    print('%-34s header=%s crate=%s' % (w, names.index(w) if w in names else '-', cn.index(w) if w in cn else '-'))