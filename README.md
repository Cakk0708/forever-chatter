# Forever Chatter Voice (`ChatterVoice`)

**版本：`v2.0.0`**（Go + `sherpa-onnx` SenseVoice 离线语音识别，支持 **Windows** 与 **macOS** 双端，零脚本双击即用）

配合魔兽世界 `Chatter` 插件的「手柄语音输入（`GamepadVoice`）」模块使用，实现**非战斗下按住手柄说话键录音、松手经魔兽热词纠错后自动粘贴到聊天框、按 `A` 发送、按 `B` 取消**。

---

## 玩家使用方式（零脚本、双击即用）

### 1. 下载并启动
从本仓库 GitHub Releases 下载对应系统的预编译包（由 `.github/workflows/release.yml` 自动构建）：
- **Windows**：解压 `ChatterVoice-win64.zip`，双击运行 `ChatterVoice.exe`（驻留右下角系统托盘，可在菜单中勾选「开机自动启动」）。
- **macOS**：解压 `ChatterVoice-macos-arm64.zip`，将 `ChatterVoice.app` 拖入「应用程序」后双击运行（驻留右上角菜单栏；首次需授权麦克风与辅助功能权限以便自动粘贴）。

### 2. 首次一键下载离线语音模型
- 点击托盘图标 → 点击 **「⬇️ 点击一键下载离线语音模型 (~150MB)」**。
- 程序自动在后台下载并仅解压量化版 SenseVoice 模型（`model.int8.onnx` + `tokens.txt`），下载完成后自动加载，**全程离线运行、不依赖系统听写、无需任何终端或脚本操作**。

### 3. 游戏内单点配置与操作
- **只在游戏内配置一次即可**：`ChatterVoice` 默认自动扫描并监听魔兽 `WTF/Account/*/SavedVariables/Chatter.lua`，你在游戏内 Chatter 配置页修改「手柄按住说话键」后 `/reload` 一下，桌面助手会自动同步（托盘显示 `🔑 说话键：已跟随游戏设置 (...)`），无需两边重复配置；如魔兽安装在自定义路径，可在 `config.json` 中填写 `wowPath` 指定目录。
- **按住 `R3`（右摇杆按下）**：Chatter 聊天框自动弹出语音输入栏，ChatterVoice 开始本地录音（托盘图标变 `🔴`）；
- **松开 `R3`**：本地 SenseVoice 识别 + 魔兽热词纠错后自动粘贴上屏；
- **`A (PAD1)`**：发送并收起输入栏；
- **`Y (PAD4)`**：一键清空（或直接再次按住 `R3` 自动覆盖重说）；
- **`LB / RB` 或 `X (PAD3)`**：切换发言频道；
- **`B (PAD2)`**：取消录音并关闭输入栏。

---

## 热词与谐音纠错表（`hotwords.json`）

托盘菜单点击 **「编辑魔兽热词表 (hotwords.json)」** 即可直接打开编辑，保存后点击「重新加载热词表」立即生效：
- **Windows 路径**：`%APPDATA%\ChatterVoice\hotwords.json`
- **macOS 路径**：`~/Library/Application Support/ChatterVoice/hotwords.json`

---

## 开发者本地编译与发布

```bash
go test -v ./...

# macOS 本地编译
CGO_ENABLED=1 go build -o ChatterVoice ./cmd/chattervoice

# Windows 本地编译（无黑框托盘版）
CGO_ENABLED=1 go build -ldflags "-H=windowsgui -s -w" -o ChatterVoice.exe ./cmd/chattervoice
```

> 推送 `v*` 标签（例如 `git tag v2.0.0 && git push origin v2.0.0`）或在 GitHub Actions 手动触发 `Release ChatterVoice (Windows + macOS)` 即可自动产出双端压缩包。
