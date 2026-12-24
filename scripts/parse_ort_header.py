import re, json
text = open(r'D:/frontss/vendor/onnxruntime_c_api.h', encoding='utf-8', errors='replace').read()
start = text.index('struct OrtApi {')
depth = 0
i = text.index('{', start)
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
parts = [p.strip() for p in body.split(';')]
names = []
for p in parts:
    if not p: continue
    p = re.sub(r'\s+', ' ', p)
    m = re.match(r'ORT_API2_STATUS\(\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_API_T\(\s*[A-Za-z_][A-Za-z0-9_]*\s*\*?\s*,\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_API1_STATUS\(\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    if p.startswith('ORT_') or 'ORT_API' in p:
        names.append('UNPARSED::' + p[:70])
print('members:', len(names))
for n in names[:14]: print(' ', n)
print('...')
for n in names[-6:]: print(' ', n)
bad = [n for n in names if n.startswith('UNPARSED')]
print('unparsed:', len(bad), bad[:3])
for w in ['CreateEnv','CreateSession','Run','CreateTensorWithDataAsOrtValue','GetTensorTypeAndShape','GetTensorShapeElementCount','GetTensorMutableData','ReleaseValue','ReleaseTensorTypeAndShapeInfo','GetErrorMessage','ReleaseStatus','CreateCpuMemoryInfo','SetIntraOpNumThreads','SetSessionGraphOptimizationLevel','ReleaseEnv','ReleaseSession','ReleaseSessionOptions','ReleaseMemoryInfo']:
    print(w, '->', names.index(w) if w in names else 'MISSING')
json.dump(names, open(r'D:/frontss/vendor/ort_header_members.json','w'), indent=0)