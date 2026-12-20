//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	shell32              = syscall.NewLazyDLL("shell32.dll")
	user32               = syscall.NewLazyDLL("user32.dll")
	procIsUserAnAdmin    = shell32.NewProc("IsUserAnAdmin")
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")
	procCreateMutexW     = kernel32.NewProc("CreateMutexW")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	procShowWindow       = user32.NewProc("ShowWindow")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	mutexHandle          uintptr
)

const swShownormal = 1

// nl hosts 文件在 Windows 下使用 CRLF 换行。
const nl = "\r\n"

func isAdmin() bool {
	r, _, _ := procIsUserAnAdmin.Call()
	return r != 0
}

func shellExec(op, file, params string, show int32) error {
	o, err := syscall.UTF16PtrFromString(op)
	if err != nil {
		return err
	}
	f, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	p, err := syscall.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	r, _, e := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(o)),
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(p)),
		0,
		uintptr(show))
	if r <= 32 {
		return fmt.Errorf("ShellExecute 失败: %v (code=%d)", e, r)
	}
	return nil
}

// elevate 以管理员身份重新启动自身（写入 hosts 需要管理员权限）。
func elevate() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return shellExec("runas", exe, "", swShownormal)
}

func openBrowser(url string) {
	_ = shellExec("open", url, "", swShownormal)
}

func flushDNS() error {
	bin := "ipconfig"
	if root := os.Getenv("SystemRoot"); root != "" {
		if p := filepath.Join(root, "System32", "ipconfig.exe"); fileExists(p) {
			bin = p
		}
	}
	cmd := exec.Command(bin, "/flushdns")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, string(out))
	}
	return nil
}

func hostsFilePath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "drivers", "etc", "hosts")
}

func configDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.Getenv("LOCALAPPDATA")
	}
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "GitHubHelper")
}

// acquireSingleInstance 通过命名互斥体保证只有一个实例在改 hosts。
func acquireSingleInstance() bool {
	name, err := syscall.UTF16PtrFromString(`Local\GitHubAccessHelper_v1`)
	if err != nil {
		return true
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true
	}
	const errorAlreadyExists = 183
	if errno, ok := callErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		return false
	}
	mutexHandle = h
	return true
}

func messageBox(title, text string) {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return
	}
	const mbIconError = 0x00000010
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func hideConsole() {
	h, _, _ := procGetConsoleWindow.Call()
	if h != 0 {
		_, _, _ = procShowWindow.Call(h, 0) // SW_HIDE
	}
}
