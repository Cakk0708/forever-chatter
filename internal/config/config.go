package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type PTTButton string

const (
	ButtonAuto    PTTButton = "auto"
	ButtonR3      PTTButton = "r3"
	ButtonL3      PTTButton = "l3"
	ButtonOptions PTTButton = "options"
	ButtonLTR3    PTTButton = "lt+r3"
	ButtonNone    PTTButton = "none"
)

type PasteShortcut string

const (
	PasteAuto  PasteShortcut = "auto"
	PasteCmdV  PasteShortcut = "cmd+v"
	PasteCtrlV PasteShortcut = "ctrl+v"
)

type AppConfig struct {
	PTTButton     PTTButton     `json:"pttButton"`
	PasteShortcut PasteShortcut `json:"pasteShortcut"`
	WoWPath       string        `json:"wowPath,omitempty"`
	NumThreads    int           `json:"numThreads"`
	Language      string        `json:"language"`
}

type HotwordConfig struct {
	ContextualWords []string          `json:"contextualWords"`
	Replacements    map[string]string `json:"replacements"`
}

type Manager struct {
	mu           sync.RWMutex
	dir          string
	configPath   string
	hotwordsPath string
	app          AppConfig
	hotwords     HotwordConfig
}

func DefaultAppConfig() AppConfig {
	return AppConfig{
		PTTButton:     ButtonAuto,
		PasteShortcut: PasteAuto,
		NumThreads:    2,
		Language:      "zh",
	}
}

func DefaultHotwordConfig() HotwordConfig {
	return HotwordConfig{
		ContextualWords: []string{
			"怒焰峡谷", "哀嚎洞穴", "死亡矿井", "影牙城堡", "黑暗深渊", "监狱", "诺莫瑞根",
			"剃刀沼泽", "血色修道院", "剃刀高地", "奥达曼", "祖尔法拉克", "玛拉顿", "神庙",
			"黑石深渊", "黑石塔", "斯坦索姆", "通灵学院", "熔火之心", "奥妮克希亚", "黑翼之巢",
			"法师", "术士", "牧师", "战士", "圣骑士", "萨满", "猎人", "潜行者", "盗贼", "德鲁伊",
			"奶骑", "防骑", "防战", "狂暴战", "武器战", "冰法", "火法", "奶牧", "暗牧", "奶德", "熊德",
			"回蓝", "等回蓝", "空蓝", "组我", "求组", "拉我", "集合石", "开门", "搓水", "面包",
			"治疗石", "灵魂石", "绑灵魂石", "上魔甲", "拍爪子", "加耐力", "加智力", "集火",
			"羊一下", "闷棍", "恐惧", "打断", "驱散", "解诅咒", "解毒", "巡逻怪", "OT", "ADD", "DPS", "BUFF",
		},
		Replacements: map[string]string{
			"怒炎峡谷":   "怒焰峡谷",
			"怒炎":     "怒焰",
			"哀号洞穴":   "哀嚎洞穴",
			"血色修道院儿": "血色修道院",
			"祖尔法拉客":  "祖尔法拉克",
			"斯坦索母":   "斯坦索姆",
			"回篮":     "回蓝",
			"回兰":     "回蓝",
			"空篮":     "空蓝",
			"组喔":     "组我",
			"拉喔":     "拉我",
			"集合时":    "集合石",
			"灵魂时":    "灵魂石",
			"治疗时":    "治疗石",
			"奈骑":     "奶骑",
			"防站":     "防战",
			"大密境":    "大秘境",
		},
	}
}

func AppDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	dir := filepath.Join(base, "ChatterVoice")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func NewManager(baseDir string) (*Manager, error) {
	if baseDir == "" {
		var err error
		baseDir, err = AppDataDir()
		if err != nil {
			return nil, err
		}
	} else if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, err
	}

	m := &Manager{
		dir:          baseDir,
		configPath:   filepath.Join(baseDir, "config.json"),
		hotwordsPath: filepath.Join(baseDir, "hotwords.json"),
		app:          DefaultAppConfig(),
		hotwords:     DefaultHotwordConfig(),
	}
	m.LoadAppConfig()
	m.LoadHotwords()
	return m, nil
}

func (m *Manager) Dir() string          { return m.dir }
func (m *Manager) ConfigPath() string   { return m.configPath }
func (m *Manager) HotwordsPath() string { return m.hotwordsPath }
func (m *Manager) ModelsDir() string    { return filepath.Join(m.dir, "models") }

func (m *Manager) LoadAppConfig() {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(m.configPath)
	if err == nil {
		var cfg AppConfig
		if json.Unmarshal(data, &cfg) == nil {
			if cfg.PTTButton == "" {
				cfg.PTTButton = ButtonAuto
			}
			if cfg.PasteShortcut == "" {
				cfg.PasteShortcut = PasteAuto
			}
			if cfg.NumThreads <= 0 {
				cfg.NumThreads = 2
			}
			if cfg.Language == "" {
				cfg.Language = "zh"
			}
			m.app = cfg
			return
		}
	}
	m.app = DefaultAppConfig()
	_ = m.saveAppConfigLocked()
}

func (m *Manager) saveAppConfigLocked() error {
	data, err := json.MarshalIndent(m.app, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.configPath, data, 0o644)
}

func (m *Manager) GetAppConfig() AppConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.app
}

func (m *Manager) UpdateAppConfig(fn func(*AppConfig)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.app)
	return m.saveAppConfigLocked()
}

func (m *Manager) LoadHotwords() {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := os.ReadFile(m.hotwordsPath)
	if err == nil {
		var hw HotwordConfig
		if json.Unmarshal(data, &hw) == nil {
			if hw.Replacements == nil {
				hw.Replacements = map[string]string{}
			}
			m.hotwords = hw
			return
		}
	}
	m.hotwords = DefaultHotwordConfig()
	data, err = json.MarshalIndent(m.hotwords, "", "  ")
	if err == nil {
		_ = os.WriteFile(m.hotwordsPath, data, 0o644)
	}
}

func (m *Manager) ApplyCorrections(raw string) string {
	out := strings.TrimSpace(raw)
	if out == "" {
		return ""
	}
	// Strip SenseVoice special tags like <|zh|><|NEUTRAL|><|Speech|><|woitn|>
	for {
		start := strings.Index(out, "<|")
		if start == -1 {
			break
		}
		end := strings.Index(out[start:], "|>")
		if end == -1 {
			break
		}
		out = out[:start] + out[start+end+2:]
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return ""
	}

	m.mu.RLock()
	repl := make([]struct{ k, v string }, 0, len(m.hotwords.Replacements))
	for k, v := range m.hotwords.Replacements {
		if k != "" {
			repl = append(repl, struct{ k, v string }{k, v})
		}
	}
	m.mu.RUnlock()

	sort.Slice(repl, func(i, j int) bool {
		if len(repl[i].k) != len(repl[j].k) {
			return len(repl[i].k) > len(repl[j].k)
		}
		return repl[i].k < repl[j].k
	})
	for _, pair := range repl {
		out = strings.ReplaceAll(out, pair.k, pair.v)
	}
	return strings.TrimSpace(out)
}
