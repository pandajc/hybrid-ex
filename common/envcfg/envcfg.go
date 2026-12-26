// Package envcfg 从 .env 文件加载环境变量（KEY=VALUE 行格式）：
// 项目不硬编码任何私钥，私钥统一放 .env（gitignore，模板见根目录 .env.example）。
//
// 查找规则：从当前目录起向上逐层找 .env，到含 go.mod 的仓库根为止（各服务以
// 自身目录为工作目录运行，向上查找统一落到仓库根 .env）；同时支持显式路径。
//
// 覆盖规则：已存在的环境变量优先，.env 不覆盖（部署环境可直接用真实环境变量
// 注入，无需改动文件）。找不到 .env 时静默返回（部署环境只依赖真实环境变量是
// 合法场景），读取失败（格式/IO 错误）返回 error。
package envcfg

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Load 向上查找 .env 并加载。优先级：显式调用方传入的真实环境变量 > .env。
func Load() error {
	path, ok := Find()
	if !ok {
		return nil
	}
	return LoadFile(path)
}

// Find 从当前目录向上查找 .env（到含 go.mod 的仓库根为止），未找到返回 false。
// 服务目录内的 .env 优先于仓库根（更近者生效）。
func Find() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".env")); err == nil {
			return filepath.Join(dir, ".env"), true
		}
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			// 到达仓库根（go.mod 所在目录），不再向上
			return "", false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false // 文件系统根
		}
		dir = parent
	}
}

// LoadFile 解析指定 .env 并注入环境变量（已存在的不覆盖）。
// 行格式：KEY=VALUE；支持 export 前缀与成对引号值；空行与 # 开头注释行跳过。
func LoadFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: invalid line %q", path, lineNo, line)
		}
		key = strings.TrimSpace(key)
		value = unquote(strings.TrimSpace(value))
		if key == "" {
			return fmt.Errorf("%s:%d: empty key", path, lineNo)
		}
		if _, exists := os.LookupEnv(key); exists {
			continue // 真实环境变量优先
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("%s:%d: set %s: %w", path, lineNo, key, err)
		}
	}
	return sc.Err()
}

// unquote 去除成对的单/双引号（无引号原样返回）。
func unquote(v string) string {
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}
