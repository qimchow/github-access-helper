//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// 非 Windows 平台仅用于开发自测：逻辑一致，写入落到临时文件。

const nl = "\n"

func isAdmin() bool { return true }

func elevate() error { return nil }

func openBrowser(url string) { fmt.Println("界面地址:", url) }

func flushDNS() error { return nil }

func hostsFilePath() string {
	if p := os.Getenv("GHH_HOSTS"); p != "" {
		return p
	}
	return filepath.Join(os.TempDir(), "github-helper-hosts")
}

func configDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "github-helper")
}

func acquireSingleInstance() bool { return true }

func messageBox(title, text string) { fmt.Println(title, text) }

func hideConsole() {}
