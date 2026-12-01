//go:build windows

// 낚시동 런처 — Windows 화면 (추가 라이브러리 없이 Win32 API를 직접 불러요)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

func init() { runtime.LockOSThread() }

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	pRegisterClassEx    = user32.NewProc("RegisterClassExW")
	pCreateWindowEx     = user32.NewProc("CreateWindowExW")
	pDefWindowProc      = user32.NewProc("DefWindowProcW")
	pGetMessage         = user32.NewProc("GetMessageW")
	pIsDialogMessage    = user32.NewProc("IsDialogMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessage    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pPostMessage        = user32.NewProc("PostMessageW")
	pSendMessage        = user32.NewProc("SendMessageW")
	pSetWindowText      = user32.NewProc("SetWindowTextW")
	pEnableWindow       = user32.NewProc("EnableWindow")
	pShowWindow         = user32.NewProc("ShowWindow")
	pUpdateWindow       = user32.NewProc("UpdateWindow")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pLoadCursor         = user32.NewProc("LoadCursorW")
	pLoadImage          = user32.NewProc("LoadImageW")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pAdjustWindowRectEx = user32.NewProc("AdjustWindowRectEx")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pMessageBox         = user32.NewProc("MessageBoxW")
	pGetSysColorBrush   = user32.NewProc("GetSysColorBrush")
	pCreateFont         = gdi32.NewProc("CreateFontW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	pSHBrowseForFolder  = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	pShellExecute       = shell32.NewProc("ShellExecuteW")
	pCoInitializeEx     = ole32.NewProc("CoInitializeEx")
	pCoTaskMemFree      = ole32.NewProc("CoTaskMemFree")
	pInitCommonControls = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wsOverlapped = 0x00C00000 | 0x00080000 | 0x00020000 // caption | sysmenu | minimizebox
	wsVisible    = 0x10000000
	wsChild      = 0x40000000
	wsTabstop    = 0x00010000
	wsBorder     = 0x00800000
	esAutoH      = 0x0080
	esReadonly   = 0x0800
	bsDefPush    = 0x0001
	ssNotify     = 0x0100
	ssEndEllip   = 0x4000
	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmSetFont    = 0x0030
	wmSetIcon    = 0x0080
	wmCommand    = 0x0111
	wmTimer      = 0x0113
	wmCtlColorSt = 0x0138
	wmApp        = 0x8000
	pbmSetRange  = 0x0406
	pbmSetPos    = 0x0402
	bffmInit     = 1
	bffmSetSel   = 0x0400 + 103
	idChange     = 101
	idMain       = 102
	idInfo       = 103
	timerCount   = 1
)

type wndClassEx struct {
	Size, Style                  uint32
	WndProc                      uintptr
	ClsExtra, WndExtra           int32
	Instance, Icon, Cursor, Bg   uintptr
	MenuName, ClassName          *uint16
	IconSm                       uintptr
}
type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      [2]int32
	Private uint32
}
type rect struct{ L, T, R, B int32 }
type browseInfo struct {
	Owner, Root uintptr
	Display     *uint16
	Title       *uint16
	Flags       uint32
	Fn, Param   uintptr
	Image       int32
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

var (
	hwnd, hEdit, hStatus, hProg, hMain, hChange, hInfo uintptr
	dpi                                               = 96
	fontN, fontB, fontS                               uintptr

	mu       sync.Mutex
	cfg      Config
	remote   *Remote
	phase    = "checking" // checking needInstall updating ready error launching
	status   = "업데이트를 확인하고 있어요…"
	prog     = 0
	countdn  = 0
	mainText = "게임 시작"
	mainOn   = false
)

func sc(v int) int32 { return int32(v * dpi / 96) }

func set(f func()) { mu.Lock(); f(); mu.Unlock(); pPostMessage.Call(hwnd, wmApp+1, 0, 0) }

func refresh() {
	mu.Lock()
	st, pr, mt, mo, dir, ph := status, prog, mainText, mainOn, cfg.InstallDir, phase
	info := fmt.Sprintf("런처 v%d", launcherVersion)
	if v := installedVersion(dir); v > 0 {
		info += fmt.Sprintf(" · 설치된 앱 v%d", v)
	}
	if remote != nil && remote.Launcher > launcherVersion {
		info = "런처 새 버전이 나왔어요 — 여기를 눌러 받기"
	}
	mu.Unlock()
	pSetWindowText.Call(hStatus, uintptr(unsafe.Pointer(u16(st))))
	pSetWindowText.Call(hEdit, uintptr(unsafe.Pointer(u16(dir))))
	pSetWindowText.Call(hMain, uintptr(unsafe.Pointer(u16(mt))))
	pSetWindowText.Call(hInfo, uintptr(unsafe.Pointer(u16(info))))
	b2i := func(b bool) uintptr {
		if b {
			return 1
		}
		return 0
	}
	pEnableWindow.Call(hMain, b2i(mo))
	pEnableWindow.Call(hChange, b2i(ph != "updating" && ph != "launching"))
	pSendMessage.Call(hProg, pbmSetPos, uintptr(pr), 0)
}

// 설치 상태를 보고 다음 할 일을 정해요 (mu 잠금 없이 부르기)
func evaluate() {
	mu.Lock()
	dir, rm := cfg.InstallDir, remote
	mu.Unlock()
	inst := installedVersion(dir)
	switch {
	case rm == nil && inst > 0:
		startCountdown("인터넷에 연결하지 못해서 지금 설치된 버전으로 시작해요.")
	case rm == nil:
		set(func() { phase, status, mainText, mainOn, prog = "error", "업데이트 서버에 연결하지 못했어요. 인터넷 연결을 확인해 주세요.", "다시 시도", true, 0 })
	case foreignDir(dir):
		set(func() {
			phase, status, mainText, mainOn = "error", "이 폴더에는 이미 다른 파일이 있어요. '변경…'으로 다른 설치 위치를 골라 주세요.", "다시 시도", false
		})
	case inst == 0:
		set(func() {
			phase, status, mainText, mainOn, prog = "needInstall", fmt.Sprintf("아직 설치되지 않았어요. 설치 위치를 확인하고 '설치'를 눌러 주세요. (약 %s)", humanMB(rm.Size)), "설치", true, 0
		})
	case rm.App > inst:
		startInstall(fmt.Sprintf("새 버전(v%d)이 있어요. 자동으로 업데이트할게요…", rm.App))
	default:
		startCountdown("최신 버전이에요.")
	}
}

func startCountdown(msg string) {
	set(func() { phase, countdn, mainText, mainOn, prog = "ready", 3, "게임 시작", true, 100; status = msg + " 3초 후 게임을 시작해요." })
	pPostMessage.Call(hwnd, wmApp+2, 0, 0) // 타이머는 창을 만든 스레드에서 켜야 해요
}

func stopCountdown() {
	pKillTimer.Call(hwnd, timerCount)
	mu.Lock()
	if phase == "ready" {
		countdn = 0
	}
	mu.Unlock()
}

func startCheck() {
	set(func() { phase, status, mainOn, prog = "checking", "업데이트를 확인하고 있어요…", false, 0 })
	go func() {
		rm, err := fetchRemote()
		mu.Lock()
		if err == nil {
			remote = rm
		}
		mu.Unlock()
		evaluate()
	}()
}

func startInstall(first string) {
	set(func() { phase, status, mainOn, prog = "updating", first, false, 0 })
	go func() {
		mu.Lock()
		dir, rm := cfg.InstallDir, remote
		mu.Unlock()
		_ = os.MkdirAll(filepath.Dir(dir), 0o755)
		tmp := dir + ".download"
		err := download(rm, tmp, func(d, t int64) {
			p := int(d * 85 / t)
			mu.Lock()
			changed := p != prog
			prog, status = p, fmt.Sprintf("내려받는 중… %s / %s", humanMB(d), humanMB(t))
			mu.Unlock()
			if changed {
				pPostMessage.Call(hwnd, wmApp+1, 0, 0)
			}
		})
		if err == nil {
			set(func() { status = "설치하는 중…" })
			err = install(dir, tmp, rm.App, func(d, t int) {
				if d%40 == 0 || d == t {
					set(func() { prog = 85 + d*15/t })
				}
			})
		}
		_ = os.Remove(tmp)
		switch {
		case err == errLocked:
			set(func() { phase, status, mainText, mainOn = "error", "게임이 켜져 있어서 업데이트할 수 없어요. 게임을 끄고 '다시 시도'를 눌러 주세요.", "다시 시도", true })
		case err == errForeign:
			set(func() { phase, status, mainText, mainOn = "error", "이 폴더에는 이미 다른 파일이 있어요. '변경…'으로 다른 설치 위치를 골라 주세요.", "다시 시도", false })
		case err != nil:
			set(func() { phase, status, mainText, mainOn = "error", "설치하지 못했어요 ("+err.Error()+"). '다시 시도'를 눌러 주세요.", "다시 시도", true })
		default:
			set(func() { prog = 100 })
			doLaunch()
		}
	}()
}

func doLaunch() {
	mu.Lock()
	dir := cfg.InstallDir
	exe := "낚시동.exe"
	if remote != nil {
		exe = remote.Exe
	}
	mu.Unlock()
	if err := launchGame(dir, exe); err != nil {
		set(func() { phase, status, mainText, mainOn = "needInstall", "게임 파일을 찾지 못했어요. '설치'를 눌러 다시 설치해 주세요.", "설치", remote != nil })
		return
	}
	set(func() { phase, status = "launching", "게임을 시작했어요!" })
	pPostMessage.Call(hwnd, wmClose, 0, 0)
}

var browseCB = syscall.NewCallback(func(h, m, lp, data uintptr) uintptr {
	if m == bffmInit && data != 0 {
		pSendMessage.Call(h, bffmSetSel, 1, data)
	}
	return 0
})

func pickFolder() {
	stopCountdown()
	mu.Lock()
	cur := filepath.Dir(cfg.InstallDir)
	mu.Unlock()
	buf := make([]uint16, 260)
	bi := browseInfo{Owner: hwnd, Display: &buf[0], Title: u16("낚시동을 설치할 폴더를 골라 주세요. 고른 폴더 안에 '낚시동' 폴더가 만들어져요."), Flags: 0x0041, Fn: browseCB, Param: uintptr(unsafe.Pointer(u16(cur)))}
	pidl, _, _ := pSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		evaluateIfReady()
		return
	}
	path := make([]uint16, 1024)
	pSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&path[0])))
	pCoTaskMemFree.Call(pidl)
	picked := syscall.UTF16ToString(path)
	if picked == "" {
		return
	}
	mu.Lock()
	cfg.InstallDir = installDirFor(picked)
	c := cfg
	mu.Unlock()
	_ = saveConfig(c)
	evaluate()
}

func evaluateIfReady() {
	mu.Lock()
	ph := phase
	mu.Unlock()
	if ph == "ready" {
		set(func() { status = "준비됐어요. '게임 시작'을 눌러 주세요." })
	}
}

func onMain() {
	mu.Lock()
	ph := phase
	mu.Unlock()
	switch ph {
	case "needInstall":
		startInstall("내려받기를 시작해요…")
	case "ready":
		stopCountdown()
		doLaunch()
	case "error":
		startCheck()
	}
}

var wndProc = syscall.NewCallback(func(h, m, wp, lp uintptr) uintptr {
	switch m {
	case wmApp + 1:
		refresh()
		return 0
	case wmApp + 2:
		pSetTimer.Call(h, timerCount, 1000, 0)
		return 0
	case wmCommand:
		switch wp & 0xffff {
		case idChange:
			pickFolder()
		case idMain:
			onMain()
		case idInfo:
			mu.Lock()
			rm := remote
			mu.Unlock()
			if rm != nil && rm.Launcher > launcherVersion {
				url := rm.LauncherURL
				if url == "" {
					url = "https://github.com/foxrainai/nakshidong"
				}
				pShellExecute.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(url))), 0, 0, 1)
			}
		}
		return 0
	case wmTimer:
		mu.Lock()
		if phase != "ready" || countdn <= 0 {
			mu.Unlock()
			pKillTimer.Call(h, timerCount)
			return 0
		}
		countdn--
		n := countdn
		if n > 0 {
			status = fmt.Sprintf("최신 버전이에요. %d초 후 게임을 시작해요.", n)
		}
		mu.Unlock()
		if n <= 0 {
			pKillTimer.Call(h, timerCount)
			doLaunch()
		} else {
			refresh()
		}
		return 0
	case wmCtlColorSt:
		pSetBkMode.Call(wp, 1)
		if lp == hInfo {
			pSetTextColor.Call(wp, 0x00806040)
		}
		r, _, _ := pGetSysColorBrush.Call(15)
		return r
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, m, wp, lp)
	return r
})

func child(class, text string, style uint32, x, y, w, h int, id uintptr, font uintptr) uintptr {
	r, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
		uintptr(wsChild|wsVisible|style), uintptr(sc(x)), uintptr(sc(y)), uintptr(sc(w)), uintptr(sc(h)), hwnd, id, 0, 0)
	pSendMessage.Call(r, wmSetFont, font, 1)
	return r
}

func mkFont(pt int, bold bool) uintptr {
	wgt := uintptr(400)
	if bold {
		wgt = 700
	}
	h := -int32(pt * dpi / 72)
	r, _, _ := pCreateFont.Call(uintptr(h), 0, 0, 0, wgt, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Malgun Gothic"))))
	return r
}

func main() {
	pCoInitializeEx.Call(0, 2)
	icc := [2]uint32{8, 0x20 | 0xff}
	pInitCommonControls.Call(uintptr(unsafe.Pointer(&icc)))
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d > 0 {
			dpi = int(d)
		}
	}
	cfg = loadConfig()
	inst, _, _ := pGetModuleHandle.Call(0)
	icon, _, _ := pLoadImage.Call(inst, 1, 1, 0, 0, 0x40) // 리소스 1번 아이콘, 기본 크기
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	bg, _, _ := pGetSysColorBrush.Call(15)
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: wndProc, Instance: inst, Icon: icon, Cursor: cursor, Bg: bg, ClassName: u16("NakshidongLauncher"), IconSm: icon}
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	cw, ch := 500, 262
	rc := rect{0, 0, sc(cw), sc(ch)}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), wsOverlapped, 0, 0)
	ww, wh := rc.R-rc.L, rc.B-rc.T
	sw, _, _ := pGetSystemMetrics.Call(0)
	shh, _, _ := pGetSystemMetrics.Call(1)
	hwnd, _, _ = pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16("NakshidongLauncher"))), uintptr(unsafe.Pointer(u16("낚시동 런처"))), wsOverlapped,
		uintptr((int32(sw)-ww)/2), uintptr((int32(shh)-wh)/2), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	pSendMessage.Call(hwnd, wmSetIcon, 1, icon)
	pSendMessage.Call(hwnd, wmSetIcon, 0, icon)
	fontN, fontB, fontS = mkFont(10, false), mkFont(16, true), mkFont(9, false)

	child("STATIC", "낚시동", 0, 20, 14, 460, 34, 0, fontB)
	child("STATIC", "설치 위치", 0, 20, 58, 460, 20, 0, fontN)
	hEdit = child("EDIT", "", wsBorder|esAutoH|esReadonly, 20, 80, 362, 28, 0, fontN)
	hChange = child("BUTTON", "변경…", wsTabstop, 390, 79, 90, 30, idChange, fontN)
	hStatus = child("STATIC", "", ssEndEllip&0, 20, 120, 460, 44, 0, fontN)
	hProg = child("msctls_progress32", "", 0, 20, 170, 460, 18, 0, fontN)
	pSendMessage.Call(hProg, pbmSetRange, 0, 100)
	hInfo = child("STATIC", "", ssNotify, 20, 214, 290, 22, idInfo, fontS)
	hMain = child("BUTTON", "게임 시작", wsTabstop|bsDefPush, 330, 206, 150, 38, idMain, fontN)

	pShowWindow.Call(hwnd, 5)
	pUpdateWindow.Call(hwnd)
	refresh()
	startCheck()

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessage.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	_ = pMessageBox
	_ = pDestroyWindow
}
