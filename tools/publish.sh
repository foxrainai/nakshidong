#!/usr/bin/env bash
# 게임 업데이트 올리기: game/index.html을 새 파일로 바꾼 뒤 실행해요.
#   bash tools/publish.sh "업데이트 내용 한 줄"
# version.json의 v를 1 올리고 sha256을 다시 계산해요. 그다음 커밋하고 푸시하면 끝이에요.
set -euo pipefail
cd "$(dirname "$0")/.."
NOTE="${1:-업데이트}"
python3 - "$NOTE" <<'PY'
import json,hashlib,sys
j=json.load(open('version.json'))
b=open('game/index.html','rb').read()
assert '<title>낚시동</title>'.encode() in b, 'game/index.html에 <title>낚시동</title>이 있어야 해요'
j['v']=int(j['v'])+1; j['sha256']=hashlib.sha256(b).hexdigest(); j['note']=sys.argv[1][:200]
json.dump(j,open('version.json','w'),ensure_ascii=False,indent=2); open('version.json','a').write('\n')
print('version', j['v'])
PY
cp game/index.html download/낚시동.html
