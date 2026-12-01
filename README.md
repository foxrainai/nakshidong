# 낚시동

친구들과 함께 하는 방치형 도트 낚시 게임이에요. 바탕화면 구석에 띄워 두고, 같은 방에서 같이 낚시하고, 유튜브를 같이 들어요.

## 받기 (Windows)

1. [**낚시동.exe 받기**](https://github.com/foxrainai/nakshidong/raw/main/download/%EB%82%9A%EC%8B%9C%EB%8F%99.exe) — 설치 없이 바로 실행돼요.
2. "Windows의 PC 보호" 창이 뜨면 **추가 정보 → 실행**을 눌러요. 서명 안 된 개인 프로그램이라 뜨는 경고예요.
3. 한 번 받으면 그다음부터는 **켤 때마다 자동으로 최신 버전**이 돼요. 켜 둔 동안에도 3시간마다 확인하고, 새 버전이 있으면 화면 위에 "지금 적용" 알림이 떠요.

앱 없이 브라우저로 할 때는 [낚시동.html](https://github.com/foxrainai/nakshidong/raw/main/download/%EB%82%9A%EC%8B%9C%EB%8F%99.html)을 받아 크롬으로 열어요. (위젯 모드·유튜브 같이 듣기는 앱에서만 돼요.)

## 같이 하기

- 켜면 **광장 부두**에서 만나요. 친구들끼리만 모이려면 같은 **친구 방 코드**(영문·숫자)를 넣어요.
- 채팅은 공개 중계 서버를 거쳐요. 개인정보는 쓰지 마세요.

## 저장소 구성

| 경로 | 내용 |
|---|---|
| `game/index.html` | 게임 본체. 앱이 자동 업데이트로 받아 가는 파일 |
| `version.json` | 게임 버전 번호(`v`), 파일 검사값(`sha256`), 필요한 앱 버전(`minApp`) |
| `app/` | PC 앱(Electron) 소스 — 위젯 모드, 트레이, 알림, 자동 업데이트 |
| `download/` | 친구들이 받는 exe와 html |
| `tools/publish.sh` | 업데이트 올리는 스크립트 |

## 업데이트 올리는 법

1. `game/index.html`을 새 버전으로 바꿔요.
2. `bash tools/publish.sh "바뀐 내용 한 줄"` — 버전 번호와 검사값이 갱신돼요.
3. 커밋하고 `main`에 푸시해요. 친구들 앱은 다음에 켤 때(또는 3시간 안에) 새 버전을 받아요.

앱 자체(위젯·트레이 등 `app/`)를 바꿨을 때는 `app/main.js`의 `APP_VERSION`을 올리고, `app/game-version.json`을 현재 `v`로 맞춘 뒤 exe를 다시 만들어 `download/`에 올려요. 그리고 `version.json`의 `minApp`을 새 `APP_VERSION`으로 올리면, 예전 앱에는 "새로 받아야 해요" 안내가 떠요.

### exe 만들기

```bash
cd app && cp ../game/index.html . && npm i -D electron@39 electron-builder@26
npx electron-builder --win portable --x64   # dist/낚시동.exe
```
