// makeico 生成应用图标：把 icon 包绘制的多尺寸 PNG 打包成 .ico。
// 构建流程里先执行它得到 assets/logo.ico，再交给 rsrc 生成 exe 资源。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/qimchow/github-access-helper/icon"
)

func main() {
	out := flag.String("o", "assets/logo.ico", "输出的 ico 路径")
	sizes := flag.String("sizes", "16,24,32,48,64,128,256", "包含的尺寸，逗号分隔")
	flag.Parse()

	var list []int
	for _, part := range splitAndTrim(*sizes) {
		var n int
		if _, err := fmt.Sscanf(part, "%d", &n); err != nil || n < 8 || n > 256 {
			continue
		}
		list = append(list, n)
	}
	if len(list) == 0 {
		list = []int{16, 32, 48, 256}
	}

	if dir := filepath.Dir(*out); dir != "" && dir != "." {
		os.MkdirAll(dir, 0o755)
	}
	data := icon.ICO(list)
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "写入 %s 失败: %v\n", *out, err)
		os.Exit(1)
	}
	fmt.Printf("已生成 %s（%d 字节，尺寸 %v）\n", *out, len(data), list)
}

func splitAndTrim(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' || r == ' ' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
