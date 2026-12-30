package main

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"

	"github.com/Cakk0708/forever-chatter/internal/asr"
	"github.com/Cakk0708/forever-chatter/internal/audio"
	"github.com/Cakk0708/forever-chatter/internal/autostart"
	"github.com/Cakk0708/forever-chatter/internal/clipboard"
	"github.com/Cakk0708/forever-chatter/internal/config"
	"github.com/Cakk0708/forever-chatter/internal/engine"
	"github.com/Cakk0708/forever-chatter/internal/gamepad"
	"github.com/Cakk0708/forever-chatter/internal/model"
	"github.com/Cakk0708/forever-chatter/internal/wowsync"
)

const appVersion = "v2.0.0"

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	systray.Run(onReady, onExit)
}

var (
	cancelApp context.CancelFunc
	recDevice audio.Recorder
	sessEng   *engine.SessionEngine
)

func onReady() {
	ctx, cancel := context.WithCancel(context.Background())
	cancelApp = cancel

	cfgMgr, err := config.NewManager("")
	if err != nil {
		log.Fatalf("init config: %v", err)
	}

	recorder, err := audio.NewRecorder()
	if err != nil {
		log.Printf("[ChatterVoice] audio recorder init error: %v", err)
	}
	recDevice = recorder

	paster := clipboard.NewPaster()

	systray.SetTitle("🎙️")
	systray.SetTooltip("ChatterVoice " + appVersion + " · 魔兽世界跨平台离线语音助手")

	mTitle := systray.AddMenuItem("ChatterVoice "+appVersion+" · 魔兽手柄离线语音", "跨平台 SenseVoice 离线识别")
	mTitle.Disable()

	mPad := systray.AddMenuItem("🎮 手柄：等待连接…", "当前已连接的游戏手柄")
	mPad.Disable()

	mModel := systray.AddMenuItem("🧠 离线模型：正在检测…", "点击一键下载或重新加载 SenseVoice 离线模型")

	mLast := systray.AddMenuItem("📝 最近上屏：（暂无）", "最近一次语音纠错后上屏的文本")
	mLast.Disable()

	mKeyStatus := systray.AddMenuItem("🔑 说话键：正在同步游戏内 Chatter 设置…", "自动读取魔兽 SavedVariables/Chatter.lua 中的按键设置")
	mKeyStatus.Disable()

	systray.AddSeparator()

	// PTT Button Submenu (Auto-sync from WoW Chatter.lua by default!)
	mPTT := systray.AddMenuItem("按住说话键 (PTT)", "默认自动跟随游戏内 Chatter 设置，也可手动覆盖")
	pttOptions := []struct {
		btn   config.PTTButton
		label string
	}{
		{config.ButtonAuto, "自动跟随游戏内 Chatter 设置（推荐）"},
		{config.ButtonR3, "手动覆盖：右摇杆 R3"},
		{config.ButtonL3, "手动覆盖：左摇杆 L3"},
		{config.ButtonOptions, "手动覆盖：视图 / Select 键"},
		{config.ButtonLTR3, "手动覆盖：LT + 右摇杆 R3"},
	}
	pttItems := make(map[config.PTTButton]*systray.MenuItem)
	for _, opt := range pttOptions {
		pttItems[opt.btn] = mPTT.AddSubMenuItemCheckbox(opt.label, opt.label, cfgMgr.GetAppConfig().PTTButton == opt.btn)
	}

	// Paste Shortcut Submenu
	mPaste := systray.AddMenuItem("粘贴快捷键", "选择自动上屏时发送的粘贴快捷键")
	pasteOptions := []struct {
		mode  config.PasteShortcut
		label string
	}{
		{config.PasteAuto, "自动匹配系统（Win: Ctrl+V / Mac: Cmd+V）"},
		{config.PasteCmdV, "Command + V（macOS 默认）"},
		{config.PasteCtrlV, "Control + V（Windows / 改键模式）"},
	}
	pasteItems := make(map[config.PasteShortcut]*systray.MenuItem)
	for _, opt := range pasteOptions {
		pasteItems[opt.mode] = mPaste.AddSubMenuItemCheckbox(opt.label, opt.label, cfgMgr.GetAppConfig().PasteShortcut == opt.mode)
	}

	systray.AddSeparator()

	mEditHotwords := systray.AddMenuItem("编辑魔兽热词表 (hotwords.json)", "用系统编辑器打开热词与谐音纠错表")
	mReloadHotwords := systray.AddMenuItem("重新加载热词表", "立即刷新 hotwords.json")
	mAutoStart := systray.AddMenuItemCheckbox("开机自动启动", "登录系统时自动在托盘启动 ChatterVoice", autostart.IsEnabled())

	systray.AddSeparator()
	mQuit := systray.AddMenuItem("退出 ChatterVoice", "关闭语音助手")

	sessEng = engine.New(cfgMgr, recorder, nil, paster, func(st engine.Status) {
		if st.Recording {
			systray.SetTitle("🔴")
		} else {
			systray.SetTitle("🎙️")
		}
		if st.LastError != "" {
			mLast.SetTitle("⚠️ " + st.LastError)
		} else if st.LastText != "" {
			mLast.SetTitle("📝 最近上屏：" + st.LastText)
		}
	})

	var modelMu sync.Mutex
	downloading := false

	loadOrPromptModel := func(allowDownload bool) {
		modelMu.Lock()
		if downloading {
			modelMu.Unlock()
			return
		}
		downloading = true
		modelMu.Unlock()

		defer func() {
			modelMu.Lock()
			downloading = false
			modelMu.Unlock()
		}()

		appCfg := cfgMgr.GetAppConfig()
		paths := model.Resolve(cfgMgr.ModelsDir())
		if !paths.IsReady() {
			if !allowDownload {
				mModel.SetTitle("⬇️ 点击一键下载离线语音模型 (~150MB)")
				return
			}
			var dlErr error
			paths, dlErr = model.EnsureDownloaded(ctx, cfgMgr.ModelsDir(), func(_ int, msg string) {
				mModel.SetTitle("⬇️ " + msg)
			})
			if dlErr != nil {
				log.Printf("[ChatterVoice] model download failed: %v", dlErr)
				mModel.SetTitle("⚠️ 模型下载失败（点击重试）")
				return
			}
		}

		mModel.SetTitle("🧠 正在加载 SenseVoice 离线模型…")
		rec, recErr := asr.NewSenseVoice(paths, appCfg.Language, appCfg.NumThreads)
		if recErr != nil {
			log.Printf("[ChatterVoice] init recognizer failed: %v", recErr)
			mModel.SetTitle("⚠️ 模型加载失败（点击重试）")
			return
		}
		sessEng.SetRecognizer(rec)
		mModel.SetTitle("🧠 离线模型：SenseVoice 已就绪")
	}

	// Auto-load model if already present; otherwise prompt 1-click download.
	go loadOrPromptModel(false)

	var syncMu sync.Mutex
	lastSync := wowsync.ReadLatest(cfgMgr.GetAppConfig().WoWPath)

	buttonDisplayName := func(b config.PTTButton) string {
		switch b {
		case config.ButtonL3:
			return "L3"
		case config.ButtonOptions:
			return "视图/Select"
		case config.ButtonLTR3:
			return "LT+R3"
		case config.ButtonNone:
			return "已停用(游戏设为手动)"
		default:
			return "R3"
		}
	}

	resolveEffectiveButton := func(configured config.PTTButton, synced wowsync.Result) (config.PTTButton, string) {
		if configured != config.ButtonAuto {
			return configured, "🔑 说话键：手动覆盖 (" + buttonDisplayName(configured) + ")"
		}
		if synced.Found {
			return synced.Button, "🔑 说话键：已跟随游戏设置 (" + buttonDisplayName(synced.Button) + ")"
		}
		return config.ButtonR3, "🔑 说话键：跟随游戏设置 (未找到存档，默认 R3)"
	}

	initBtn, initLabel := resolveEffectiveButton(cfgMgr.GetAppConfig().PTTButton, lastSync)
	mKeyStatus.SetTitle(initLabel)

	// Start cross-platform GamePad monitor
	gpMon := gamepad.NewMonitor(initBtn, gamepad.Callbacks{
		OnPTTDown: func() { sessEng.Start() },
		OnPTTUp:   func() { sessEng.StopAndPaste() },
		OnCancel:  func() { sessEng.Cancel() },
		OnStatusChange: func(connected bool, names []string) {
			if connected {
				mPad.SetTitle("🎮 手柄：已连接 (" + strings.Join(names, ", ") + ")")
			} else {
				mPad.SetTitle("🎮 手柄：等待连接…")
			}
		},
	})
	go gpMon.Start(ctx)

	// Watch WoW SavedVariables/Chatter.lua so changing the key in-game (/reload) syncs automatically
	go wowsync.Watch(ctx, cfgMgr.GetAppConfig().WoWPath, 2*time.Second, func(res wowsync.Result) {
		syncMu.Lock()
		lastSync = res
		syncMu.Unlock()
		effBtn, label := resolveEffectiveButton(cfgMgr.GetAppConfig().PTTButton, res)
		gpMon.SetButton(effBtn)
		mKeyStatus.SetTitle(label)
	})

	// Handle PTT menu clicks
	for btn, item := range pttItems {
		btn, item := btn, item
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-item.ClickedCh:
					_ = cfgMgr.UpdateAppConfig(func(c *config.AppConfig) { c.PTTButton = btn })
					syncMu.Lock()
					curSync := lastSync
					syncMu.Unlock()
					effBtn, label := resolveEffectiveButton(btn, curSync)
					gpMon.SetButton(effBtn)
					mKeyStatus.SetTitle(label)
					for b, it := range pttItems {
						if b == btn {
							it.Check()
						} else {
							it.Uncheck()
						}
					}
				}
			}
		}()
	}

	// Handle Paste shortcut menu clicks
	for mode, item := range pasteItems {
		mode, item := mode, item
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-item.ClickedCh:
					_ = cfgMgr.UpdateAppConfig(func(c *config.AppConfig) { c.PasteShortcut = mode })
					for m, it := range pasteItems {
						if m == mode {
							it.Check()
						} else {
							it.Uncheck()
						}
					}
				}
			}
		}()
	}

	// Handle remaining tray actions
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-mModel.ClickedCh:
				go loadOrPromptModel(true)
			case <-mEditHotwords.ClickedCh:
				openPathInOS(cfgMgr.HotwordsPath())
			case <-mReloadHotwords.ClickedCh:
				cfgMgr.LoadHotwords()
				mLast.SetTitle("📝 已重新加载热词表")
			case <-mAutoStart.ClickedCh:
				next := !mAutoStart.Checked()
				if err := autostart.SetEnabled(next); err != nil {
					log.Printf("[ChatterVoice] autostart error: %v", err)
				} else if next {
					mAutoStart.Check()
				} else {
					mAutoStart.Uncheck()
				}
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	if cancelApp != nil {
		cancelApp()
	}
	if sessEng != nil {
		sessEng.SetRecognizer(nil)
	}
	if recDevice != nil {
		recDevice.Close()
	}
}

func openPathInOS(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		fmt.Printf("open %s: %v\n", path, err)
	}
}
