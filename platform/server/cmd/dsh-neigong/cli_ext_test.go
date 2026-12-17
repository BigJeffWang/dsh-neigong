package main

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestExtensionProcessLifecycle(t *testing.T) {
	cmd := newExtensionCommand("echo neigong-ok")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("执行扩展命令失败：%v\n%s", err, out)
	}
	if !strings.Contains(string(out), "neigong-ok") {
		t.Fatalf("命令输出不符合预期：%q", out)
	}

	longRun := "sleep 30"
	if runtime.GOOS == "windows" {
		longRun = "ping -n 30 127.0.0.1 >nul"
	}
	longCmd := newExtensionCommand(longRun)
	if err := longCmd.Start(); err != nil {
		t.Fatalf("启动常驻命令失败：%v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- longCmd.Wait() }()

	done := make(chan struct{})
	go func() {
		stopExtensionProcess(longCmd, exited)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stopExtensionProcess 超时未返回")
	}
}
