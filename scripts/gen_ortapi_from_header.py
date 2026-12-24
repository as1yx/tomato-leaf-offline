import re, json
text = open(r'D:/frontss/vendor/onnxruntime_c_api.h', encoding='utf-8', errors='replace').read()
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
    m = re.match(r'ORT_API_T\(\s*[A-Za-z_][A-Za-z0-9_]*\s*\*?\s*,\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_API\(\s*[A-Za-z_][A-Za-z0-9_]*\s*\*?\s*,\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    bad.append(p[:110])
print('header members:', len(names), 'unparsed:', len(bad))
for b in bad[:10]:
    print('  BAD', b)
if bad:
    raise SystemExit('unparsed members remain')
json.dump(names, open(r'D:/frontss/vendor/ort_header_members.json','w'), indent=0)
out = []
out.append('// Code generated from the ONNX Runtime C API header. DO NOT EDIT.')
out.append('//')
out.append('// Source: include/onnxruntime/core/session/onnxruntime_c_api.h of ONNX Runtime 1.32.0')
out.append('// (ORT_API_VERSION 32) from the official 1.32.0 Windows package.')
out.append('//')
out.append('// Every entry of the OrtApi struct is a function pointer, so the offset of a member')
out.append('// is the pointer size times the number of preceding members.')
out.append('')
out.append('package ort')
out.append('')
out.append('// apiMembers lists the OrtApi struct in header order.')
out.append('var apiMembers = []string{')
for n in names:
    out.append('	' + chr(34) + n + chr(34) + ',')
out.append('}')
open(r'D:/frontss/app/server/internal/ort/ortapi_gen.go','w',encoding='utf-8').write(chr(10).join(out) + chr(10))
print('generated', len(names), 'members')