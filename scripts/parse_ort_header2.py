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
    m = re.match(r'ORT_API2_STATUS\(\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_API\(\s*[A-Za-z_][A-Za-z0-9_]*\s*\*?\s*,\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    m = re.match(r'ORT_CLASS_RELEASE\(\s*[A-Za-z_][A-Za-z0-9_]*\s*,\s*([A-Za-z_][A-Za-z0-9_]*)', p)
    if m:
        names.append(m.group(1)); continue
    if 'ORT_API_CALL' in p or p.startswith('ORT_'):
        bad.append(p[:100])
print('header members:', len(names), 'unparsed:', len(bad))
for b in bad[:8]: print('  BAD', b)
crate = json.load(open(r'D:/frontss/vendor/ort_api_members.json'))
cn = [m['name'] for m in crate]
cs = set(cn)
hs = set(names)
print('crate members:', len(cn))
print('header-only:', [n for n in names if n not in cs][:25])
print('crate-only:', [n for n in cn if n not in hs][:25])
print('first order mismatch:', next((k for k,(a,b) in enumerate(zip(names,cn)) if a!=b), None))
for k,(a,b) in enumerate(zip(names,cn)):
    if a!=b:
        print('   idx',k,'header',a,'crate',b); break
json.dump(names, open(r'D:/frontss/vendor/ort_header_members.json','w'), indent=0)