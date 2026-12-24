import re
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
for idx, p in enumerate(parts[:12]):
    if p:
        print(idx, '::', p[:300])
        print()