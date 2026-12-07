package keymap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

// DefaultKeymapFileName 定义仓库根目录下的快捷键配置文件名。
const DefaultKeymapFileName = "keymap.json"

// findGoModUpward 从给定起始路径向上逐级查找包含 go.mod 的仓库根目录。
func findGoModUpward(startPath string) (string, bool) {
	if startPath == "" {
		return "", false
	}
	dir := filepath.Clean(startPath)
	info, err := os.Stat(dir)
	if err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// ResolveRepoConfigPath 定位当前仓库根目录下的配置文件路径。
// 优先通过 runtime.Caller(0) 向上查找 go.mod，保证以 macOS .app 从根目录 "/" 启动时仍能命中仓库目录；
// 找不到时依次回落到可执行文件目录、os.Getwd() 向上查找以及当前工作目录。
func ResolveRepoConfigPath(filename string) string {
	if filename == "" {
		filename = DefaultKeymapFileName
	}

	if _, callerFile, _, ok := runtime.Caller(0); ok {
		if root, found := findGoModUpward(filepath.Dir(callerFile)); found {
			return filepath.Join(root, filename)
		}
	}

	if exePath, err := os.Executable(); err == nil {
		if root, found := findGoModUpward(filepath.Dir(exePath)); found {
			return filepath.Join(root, filename)
		}
	}

	if cwd, err := os.Getwd(); err == nil {
		if root, found := findGoModUpward(cwd); found {
			return filepath.Join(root, filename)
		}
		return filepath.Join(cwd, filename)
	}

	return filename
}

// NormalizeConfig 将读取到的局部配置与默认 33 条快捷键合并补全，防止缺项或切片空值。
func NormalizeConfig(raw KeymapConfig) KeymapConfig {
	merged := DefaultKeymapConfig()
	for id, b := range raw.Bindings {
		if b.Code == "" {
			continue
		}
		merged.Bindings[id] = KeyBinding{
			Code:      b.Code,
			KeyLabel:  b.KeyLabel,
			Modifiers: SortModifiers(b.Modifiers),
		}
	}
	merged.SelectionModifier = raw.SelectionModifier
	return merged
}

// LoadKeymapConfigFile 从指定 JSON 文件读取快捷键配置；文件不存在时返回默认配置。
func LoadKeymapConfigFile(path string) (KeymapConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultKeymapConfig(), nil
		}
		return DefaultKeymapConfig(), err
	}
	var raw struct {
		Bindings          map[CommandID]KeyBinding `json:"bindings"`
		SelectionModifier *KeyModifier             `json:"selectionModifier"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return DefaultKeymapConfig(), err
	}
	selMod := ModShift
	if raw.SelectionModifier != nil {
		selMod = *raw.SelectionModifier
	}
	return NormalizeConfig(KeymapConfig{
		Bindings:          raw.Bindings,
		SelectionModifier: selMod,
	}), nil
}

// SaveKeymapConfigFile 将完整的快捷键配置以格式化 JSON 写入指定仓库文件路径。
func SaveKeymapConfigFile(path string, cfg KeymapConfig) error {
	normalized := NormalizeConfig(cfg)
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
