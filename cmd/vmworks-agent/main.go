// Command vmworks-agent 是 vmworks 节点代理：主动外连服务端，无需开放入站端口。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/zhbmath/vmworks/internal/agent"
)

var version = "dev"

func main() {
	fs := flag.NewFlagSet("vmworks-agent", flag.ExitOnError)
	serverURL := fs.String("server", "", "服务端地址，例如 https://vm.example.com:8008")
	token := fs.String("token", "", "节点接入令牌（控制台添加节点时生成）")
	name := fs.String("name", "", "节点名称，默认使用主机名")
	insecure := fs.Bool("insecure", false, "跳过 TLS 证书校验（自签证书场景）")
	listenAddr := fs.String("listen-addr", "", "被动监听地址，例如 0.0.0.0:9000（节点无法外连时使用）")
	interval := fs.Duration("interval", 15*time.Second, "心跳间隔")
	showVersion := fs.Bool("version", false, "打印版本号")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `vmworks-agent %s - vmworks 节点代理

用法:
  vmworks-agent --server https://vm.example.com:8008 --token <token>
  vmworks-agent --listen-addr 0.0.0.0:9000 --token <token>   # 被动监听模式

可用参数:
`, version)
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
说明:
  agent 默认主动通过 WebSocket 外连服务端，节点无需开放任何入站端口。
  若节点完全无法外连，可使用 --listen-addr 让 agent 监听，再由服务端主动连入。
`)
	}
	fs.Parse(os.Args[1:]) //nolint:errcheck

	if *showVersion {
		fmt.Printf("vmworks-agent %s (go %s, %s/%s)\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return
	}
	if *serverURL == "" && *listenAddr == "" {
		fs.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	lg := log.New(os.Stdout, "", log.LstdFlags)
	ag := agent.New(agent.Config{
		ServerURL:  *serverURL,
		Token:      *token,
		Name:       *name,
		Insecure:   *insecure,
		Interval:   *interval,
		ListenAddr: *listenAddr,
		Version:    version,
		Logger:     lg,
	})

	lg.Printf("vmworks-agent %s 启动（%s/%s）", version, runtime.GOOS, runtime.GOARCH)
	if err := ag.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		lg.Printf("退出: %v", err)
		os.Exit(1)
	}
}
