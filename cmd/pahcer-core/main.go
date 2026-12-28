// Command pahcer-core は、ほかのプログラムの画面に Pahcer UI の処理を貸す。
// 標準入出力の JSON の行だけでやり取りし、ウインドウもポートも開かない。
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/statiolake/vscode-pahcer-ui/internal/server"
)

func main() {
	folder := flag.String("folder", ".", "見せるフォルダ。その下のコンテストも扱う")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: pahcer-core [-folder <dir>]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := server.Attach(*folder, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pahcer-core:", err)
		os.Exit(1)
	}
}
