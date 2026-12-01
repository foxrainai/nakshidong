# 낚시동

친구들과 함께 하는 방치형 도트 낚시 게임이에요. 바탕화면 구석에 띄워 두고, 같은 방에서 같이 낚시하고, 유튜브를 같이 들어요.

## 받기 (Windows)

1. [**낚시동 런처.zip 받기**](https://github.com/foxrainai/nakshidong/raw/main/download/%EB%82%9A%EC%8B%9C%EB%8F%99%20%EB%9F%B0%EC%B2%98.zip) (약 3MB)
2. 압축을 풀어서 나온 `낚시동 런처.exe`를 원하는 폴더에 두고 실행해요. "Windows의 PC 보호" 창이 뜨면 **추가 정보 → 실행**을 눌러요.
3. 처음 실행하면 **설치 위치**가 보여요. 기본은 런처가 있는 폴더 안의 `낚시동` 폴더이고, **변경…**으로 바꿀 수 있어요. **설치**를 누르면 게임(약 120MB)을 받아서 설치하고 바로 켜요.
4. 다음부터는 **런처를 실행**하면 돼요.
   - 앱 새 버전이 있으면 자동으로 업데이트하고 게임을 켜요.
   - 최신이면 3초 뒤 바로 게임을 켜요.
   - 게임 내용 업데이트(물고기·밸런스 등)는 게임 안에서도 자동으로 받아요.

진행 상황은 설치 위치와 상관없이 PC에 따로 저장돼서, 설치 위치를 바꾸거나 다시 설치해도 그대로예요.

앱 없이 브라우저로 할 때는 [낚시동.html](https://github.com/foxrainai/nakshidong/raw/main/download/%EB%82%9A%EC%8B%9C%EB%8F%99.html)을 받아 크롬으로 열어요. (위젯 모드·유튜브 같이 듣기는 앱에서만 돼요.)

<details><summary>예전 한 파일짜리 버전</summary>

[낚시동.zip](https://github.com/foxrainai/nakshidong/raw/main/download/%EB%82%9A%EC%8B%9C%EB%8F%99.zip) — 켤 때마다 압축을 풀어서 느려요. 런처가 안 될 때만 쓰세요.
</details>

## 같이 하기

- 켜면 **광장 부두**에서 만나요. 친구들끼리만 모이려면 같은 **친구 방 코드**(영문·숫자)를 넣어요.
- 채팅은 공개 중계 서버를 거쳐요. 개인정보는 쓰지 마세요.

## 저장소 구성

| 경로 | 내용 |
|---|---|
| `game/index.html` | 게임 본체. 앱이 자동 업데이트로 받아 가는 파일 |
| `version.json` | 게임 버전 번호(`v`), 파일 검사값(`sha256`), 필요한 앱 버전(`minApp`) |
| `app/` | PC 앱(Electron) 소스 — 위젯 모드, 트레이, 알림, 자동 업데이트 |
| `app-version.json` | 런처가 보는 앱 버전(`app`), 압축 파일 조각 목록(`parts`), 검사값(`sha256`) |
| `app-dist/` | 설치형 앱 압축 파일 조각 (GitHub 파일 크기 제한 때문에 45MB씩 나눠요) |
| `launcher/` | 런처 소스 (Go, 추가 라이브러리 없이 Win32 API 사용) |
| `download/` | 친구들이 받는 파일: `낚시동 런처.zip`, `낚시동.html` (exe는 항상 압축 파일로 올려요) |
| `tools/publish.sh` | 업데이트 올리는 스크립트 |

## 업데이트 올리는 법

1. `game/index.html`을 새 버전으로 바꿔요.
2. `bash tools/publish.sh "바뀐 내용 한 줄"` — 버전 번호와 검사값이 갱신돼요.
3. 커밋하고 `main`에 푸시해요. 친구들 앱은 다음에 켤 때(또는 3시간 안에) 새 버전을 받아요.

앱 자체(위젯·트레이 등 `app/`)를 바꿨을 때는:

1. `app/main.js`의 `APP_VERSION`을 1 올리고, `app/game-version.json`을 지금 `version.json`의 `v`로 맞춰요.
2. 앱 폴더를 만들어요: `cd app && cp ../game/index.html . && npx electron-builder --win dir --x64` → `app/dist/win-unpacked`
3. 그 폴더 안의 내용을 zip으로 묶고(`cd dist/win-unpacked && zip -r -9 /tmp/app-N.zip .`), `split -b 45000000 -d -a 3 /tmp/app-N.zip app-dist/app-N.zip.`으로 나눠요. 예전 조각은 지워요.
4. `app-version.json`의 `app`, `size`, `sha256`(zip 전체), `parts`를 갱신해요.
5. `version.json`의 `minApp`을 새 `APP_VERSION`으로 올려요. 예전 앱에는 "런처로 업데이트" 안내가 떠요.

런처를 바꿨을 때는 `launcher/core.go`의 `launcherVersion`을 올리고 다시 빌드해서 `download/낚시동 런처.zip`(exe를 압축)을 갱신한 뒤, `app-version.json`의 `launcher`를 같은 값으로 올려요. 예전 런처 창에 "런처 새 버전" 안내가 떠요.

### 런처 만들기

```bash
cd launcher
x86_64-w64-mingw32-windres --preprocessor=gcc --preprocessor-arg=-E --preprocessor-arg=-xc --preprocessor-arg=-DRC_INVOKED -c 65001 -O coff -F pe-x86-64 rsrc.rc -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o "낚시동 런처.exe" .
go test ./...    # 설치·업데이트 로직 테스트 (리눅스에서도 돼요)
```
