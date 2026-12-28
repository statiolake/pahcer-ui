// Command pahcer-core は、ほかのプログラムの画面に Pahcer UI の処理を貸す。
// 標準入出力の JSON の行だけでやり取りし、ウインドウもポートも開かない。
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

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

	// 画面とのつながりが切れても、走っている実行は続ける。無視ではなく受け取ることに
	// するのは、無視する設定は子のプロセスに引き継がれるから。
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	stop := make(chan struct{})
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-asked
		signal.Stop(asked) // もう一度頼まれたら、待たずに終わる
		close(stop)
	}()

	if err := server.Attach(*folder, os.Stdin, os.Stdout, stop); err != nil {
		fmt.Fprintln(os.Stderr, "pahcer-core:", err)
		os.Exit(1)
	}
}
