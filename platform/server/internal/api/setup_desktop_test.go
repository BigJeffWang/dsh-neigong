package api_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFakeExecutable(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestSetupDesktopShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath("sh"); err != nil {
			t.Skip("Windows 环境未找到 sh，跳过 setup.sh 集成测试")
		}
	}
	ts, admin := setupScriptServer(t)
	code, body := admin.do("POST", "/api/admin/connect/publish", map[string]bool{"force": true}, nil)
	expect(t, "发布接入插件", code, 200, body)
	script := getScript(t, ts.URL, "/setup.sh")
	root := t.TempDir()
	app := filepath.Join(root, "DeepSeek Harness.app")
	writeFakeExecutable(t, filepath.Join(app, "Contents/Resources/runtime/cli/bin/dsh"), `printf 'dsh %s\n' "$*" >> "$FAKE_LOG"`+"\n")
	writeFakeExecutable(t, filepath.Join(app, "Contents/Resources/runtime/primary-runtime/dependencies/node/bin/node"), `printf 'node %s\n' "$*" >> "$FAKE_LOG"`+"\n")
	bin := filepath.Join(root, "bin")
	writeFakeExecutable(t, filepath.Join(bin, "uname"), "printf 'Darwin\\n'\n")
	writeFakeExecutable(t, filepath.Join(bin, "curl"), "printf '{}\\n'\n")
	writeFakeExecutable(t, filepath.Join(bin, "sleep"), "printf 'sleep %s\\n' \"$*\" >> \"$FAKE_LOG\"\n")
	writeFakeExecutable(t, filepath.Join(bin, "pgrep"), `n=0
if [ -f "$FAKE_PGREP_DONE" ]; then n=$(cat "$FAKE_PGREP_DONE"); fi
n=$((n + 1))
printf '%s\n' "$n" > "$FAKE_PGREP_DONE"
if [ "$n" -le 2 ]; then exit 0; fi
exit 1`+"\n")
	home := filepath.Join(root, "home")
	dshHome := filepath.Join(root, "dsh-home")
	if err := os.MkdirAll(filepath.Join(dshHome, "profiles", "desktop"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	npmrc := filepath.Join(home, ".npmrc")
	original := "foo=bar\n@other:registry=https://other.example/npm/\nregistry=" + ts.URL + "/npm/\n@company:registry=https://old.example/npm/\n"
	if err := os.WriteFile(npmrc, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	// profile 里已有的其它行保留，dsh-neigong 管的几行被替换而不是追加
	key := strings.TrimPrefix(ts.URL, "http:") + "/npm/:_authToken"
	profileNpmrc := filepath.Join(dshHome, "profiles", "desktop", ".npmrc")
	if err := os.WriteFile(profileNpmrc, []byte("store-dir=/tmp/store\nregistry=https://old.example/npm/\n"+key+"=OLD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(root, "setup.sh")
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "calls.log")
	pgrepDone := filepath.Join(root, "pgrep.done")
	cmd := exec.Command("sh", scriptPath, "--token", "ent_at_test")
	cmd.Env = []string{"HOME=" + home, "DSH_HOME=" + dshHome, "DSH_DESKTOP_APP=" + app, "PATH=" + bin + ":/usr/bin:/bin", "FAKE_LOG=" + log, "FAKE_PGREP_DONE=" + pgrepDone}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Desktop 脚本执行失败：%v\n%s", err, output)
	}
	if !strings.Contains(string(output), "请按 ⌘Q") {
		t.Fatalf("Desktop 运行中应提示完全退出：%s", output)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "dsh plugin --profile desktop add @company/dsh-enterprise-connect@latest") || !strings.Contains(string(calls), "sleep 2") {
		t.Fatalf("内置 dsh 参数或等待行为不对：%s", calls)
	}
	global, err := os.ReadFile(npmrc)
	if err != nil || string(global) != original {
		t.Fatalf("~/.npmrc 不应被改动：%q %v", global, err)
	}
	if !strings.Contains(string(output), "~/.npmrc 里还有旧版接入脚本写的 dsh-neigong 配置") {
		t.Fatalf("应提示清理旧配置：%s", output)
	}
	if strings.Contains(string(output), "ent_at_test") {
		t.Fatalf("输出里不应出现令牌：%s", output)
	}
	data, err := os.ReadFile(profileNpmrc)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "registry=") != 2 || strings.Contains(text, "OLD") || strings.Contains(text, "old.example") || !strings.HasPrefix(text, "store-dir=/tmp/store\n") {
		t.Fatalf("profile .npmrc 应保留其它行、替换旧值：%s", text)
	}
	for _, want := range []string{"\nregistry=" + ts.URL + "/npm/\n", "@company:registry=" + ts.URL + "/npm/\n", key + "=ent_at_test\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("profile .npmrc 缺少 %q：%s", want, text)
		}
	}
	info, err := os.Stat(profileNpmrc)
	if err != nil {
		t.Fatalf("读取 profile .npmrc 失败：%v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("profile .npmrc 权限应为 600：%v", info)
	}

	noProfileHome := filepath.Join(root, "no-profile-home")
	noProfileDSH := filepath.Join(root, "no-profile-dsh")
	if err := os.MkdirAll(noProfileHome, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("sh", scriptPath, "--token", "ent_at_test")
	cmd.Env = []string{"HOME=" + noProfileHome, "DSH_HOME=" + noProfileDSH, "DSH_DESKTOP_APP=" + app, "PATH=" + bin + ":/usr/bin:/bin", "FAKE_LOG=" + log, "FAKE_PGREP_DONE=" + pgrepDone}
	output, err = cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("缺 profile 应退出 1：%v\n%s", err, output)
	}
	if !strings.Contains(string(output), "请先打开一次 Agent 再完全退出，然后重新运行本命令") {
		t.Fatalf("缺 profile 提示不对：%s", output)
	}

	// DSH-Neigong.app 默认使用 $HOME/.dsh-neigong，不触碰原版 $HOME/.dsh
	neigongApp := filepath.Join(root, "DSH-Neigong.app")
	writeFakeExecutable(t, filepath.Join(neigongApp, "Contents/Resources/runtime/cli/bin/dsh"), `printf 'neigong-dsh %s\n' "$*" >> "$FAKE_LOG"`+"\n")
	writeFakeExecutable(t, filepath.Join(neigongApp, "Contents/Resources/runtime/primary-runtime/dependencies/node/bin/node"), `printf 'neigong-node %s\n' "$*" >> "$FAKE_LOG"`+"\n")
	neigongHome := filepath.Join(root, "neigong-home")
	if err := os.MkdirAll(filepath.Join(neigongHome, ".dsh-neigong", "profiles", "desktop"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(neigongHome, ".dsh", "profiles", "desktop"), 0o700); err != nil {
		t.Fatal(err)
	}
	origDshNpmrc := filepath.Join(neigongHome, ".dsh", "profiles", "desktop", ".npmrc")
	if err := os.WriteFile(origDshNpmrc, []byte("registry=https://upstream.example/npm/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	neigongPgrep := filepath.Join(root, "neigong-pgrep.done")
	if err := os.WriteFile(neigongPgrep, []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("sh", scriptPath, "--token", "ent_at_neigong_test")
	cmd.Env = []string{"HOME=" + neigongHome, "DSH_DESKTOP_APP=" + neigongApp, "PATH=" + bin + ":/usr/bin:/bin", "FAKE_LOG=" + log, "FAKE_PGREP_DONE=" + neigongPgrep}
	output, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("DSH-Neigong Desktop 脚本执行失败：%v\n%s", err, output)
	}
	neigongNpmrc, err := os.ReadFile(filepath.Join(neigongHome, ".dsh-neigong", "profiles", "desktop", ".npmrc"))
	if err != nil || !strings.Contains(string(neigongNpmrc), "ent_at_neigong_test") {
		t.Fatalf("DSH-Neigong profile .npmrc 应写入 ~/.dsh-neigong：%q %v", neigongNpmrc, err)
	}
	untouched, err := os.ReadFile(origDshNpmrc)
	if err != nil || string(untouched) != "registry=https://upstream.example/npm/\n" {
		t.Fatalf("原版 ~/.dsh 不应被 DSH-Neigong 接入脚本修改：%q %v", untouched, err)
	}

	// DSH-Neigong.app 在无 --token 的浏览器设备登录分支也必须把 DSH_HOME 导出为 ~/.dsh-neigong，
	// 确保 setupDeviceJS 把 token.pending 写入 ~/.dsh-neigong/dsh-ent/token.pending 而不触碰 ~/.dsh
	deviceHome := filepath.Join(root, "neigong-device-home")
	if err := os.MkdirAll(filepath.Join(deviceHome, ".dsh-neigong", "profiles", "desktop"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(deviceHome, ".dsh", "profiles", "desktop"), 0o700); err != nil {
		t.Fatal(err)
	}
	deviceApp := filepath.Join(root, "device-app", "DSH-Neigong.app")
	writeFakeExecutable(t, filepath.Join(deviceApp, "Contents/Resources/runtime/cli/bin/dsh"), `printf 'device-dsh DSH_HOME=%s %s\n' "$DSH_HOME" "$*" >> "$FAKE_LOG"`+"\n")
	writeFakeExecutable(t, filepath.Join(deviceApp, "Contents/Resources/runtime/primary-runtime/dependencies/node/bin/node"), `mkdir -p "$DSH_HOME/dsh-ent" && printf 'ent_at_device_neigong\n' > "$DSH_HOME/dsh-ent/token.pending"`+"\n")
	devicePgrep := filepath.Join(root, "neigong-device-pgrep.done")
	if err := os.WriteFile(devicePgrep, []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("sh", scriptPath)
	cmd.Env = []string{
		"HOME=" + deviceHome,
		"DSH_DESKTOP_APP=" + deviceApp,
		"DSH_NEIGONG_SETUP_INTERACTIVE=1",
		"PATH=" + bin + ":/usr/bin:/bin",
		"FAKE_LOG=" + log,
		"FAKE_PGREP_DONE=" + devicePgrep,
	}
	output, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("DSH-Neigong 设备登录脚本执行失败：%v\n%s", err, output)
	}
	pendingPath := filepath.Join(deviceHome, ".dsh-neigong", "dsh-ent", "token.pending")
	pendingBytes, err := os.ReadFile(pendingPath)
	if err != nil || strings.TrimSpace(string(pendingBytes)) != "ent_at_device_neigong" {
		t.Fatalf("token.pending 应写入 ~/.dsh-neigong/dsh-ent/token.pending：%q %v", pendingBytes, err)
	}
	pInfo, err := os.Stat(pendingPath)
	if err != nil {
		t.Fatalf("读取 token.pending 失败：%v", err)
	}
	if runtime.GOOS != "windows" && pInfo.Mode().Perm() != 0o600 {
		t.Fatalf("token.pending 权限应为 600：%v", pInfo)
	}
	if _, err := os.Stat(filepath.Join(deviceHome, ".dsh", "dsh-ent")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("原版 ~/.dsh 不应被设备登录脚本创建 dsh-ent 目录：%v", err)
	}
}
