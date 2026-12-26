package envcfg

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadFile 解析规则：KEY=VALUE、注释/空行、export 前缀、成对引号
func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := `# 注释行

PLAIN_KEY=abc123
QUOTED_KEY="with space and = eq"
SINGLE_KEY='single'
export EXPORTED_KEY=exported
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadFile(path); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	cases := map[string]string{
		"PLAIN_KEY":    "abc123",
		"QUOTED_KEY":   "with space and = eq",
		"SINGLE_KEY":   "single",
		"EXPORTED_KEY": "exported",
	}
	for k, want := range cases {
		if got := os.Getenv(k); got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
			t.Cleanup(func() { os.Unsetenv(k) })
		}
		os.Unsetenv(k)
	}
}

// TestLoadFileNoOverride 已存在的环境变量优先，.env 不覆盖
func TestLoadFileNoOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("PRESERVE_KEY=from_env_file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PRESERVE_KEY", "from_real_env")
	if err := LoadFile(path); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if got := os.Getenv("PRESERVE_KEY"); got != "from_real_env" {
		t.Fatalf("PRESERVE_KEY = %q, real env should win", got)
	}
}

// TestLoadFileInvalid 非法行（无等号/空 key）报错
func TestLoadFileInvalid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("NO_EQUALS_SIGN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadFile(path); err == nil {
		t.Fatalf("invalid line should error")
	}
}

// TestFind 向上查找：临时目录无 go.mod 时落到上层 .env 或找不到（不 panic）
func TestFind(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	// 无 .env：找不到返回 false
	if err := os.Chdir(nested); err != nil {
		t.Fatal(err)
	}
	if _, ok := Find(); ok {
		// 上层可能出现真实仓库 .env（临时目录在仓库外时不应命中）
		t.Log("Find() hit an upper-level .env outside the repo, skip assertion")
	}
	// 放置 .env：命中
	if err := os.WriteFile(filepath.Join(nested, ".env"), []byte("K=V\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := Find()
	if !ok || got != filepath.Join(nested, ".env") {
		t.Fatalf("Find() = %v %v, want nested .env", got, ok)
	}
}
