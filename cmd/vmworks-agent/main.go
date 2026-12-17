// Command vmworks-agent 是 vmworks 节点代理：主动外连服务端，无需开放入站端口。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/zhbmath/vmworks/internal/agent"
	"github.com/zhbmath/vmworks/internal/hostprep"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "prepare" {
		runPrepare(os.Args[2:])
		return
	}

	fs := flag.NewFlagSet("vmworks-agent", flag.ExitOnError)
	serverURL := fs.String("server", "", "服务端地址，例如 https://vm.example.com:8008")
	token := fs.String("token", "", "节点接入令牌（控制台添加节点时生成）")
	name := fs.String("name", "", "节点名称，默认使用主机名")
	insecure := fs.Bool("insecure", false, "跳过 TLS 证书校验（自签证书场景）")
	listenAddr := fs.String("listen-addr", "", "被动监听地址，例如 0.0.0.0:9000（节点无法外连时使用）")
	interval := fs.Duration("interval", 15*time.Second, "心跳间隔")
	autoUpdate := fs.Bool("auto-update", true, "自动跟随服务端版本升级（默认开启，设为 false 关闭）")
	updateInterval := fs.Duration("update-interval", time.Hour, "自动检查版本间隔")
	showVersion := fs.Bool("version", false, "打印版本号")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `vmworks-agent %s - vmworks 节点代理

用法:
  vmworks-agent --server https://vm.example.com:8008 --token <token>
  vmworks-agent prepare [--apply] [--reboot]   # 检查 / 配置本机虚拟化与 GPU 直通环境
  vmworks-agent --listen-addr 0.0.0.0:9000 --token <token>   # 被动监听模式

可用参数:
`, version)
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
说明:
  agent 默认主动通过 WebSocket 外连服务端，节点无需开放任何入站端口。
  若节点完全无法外连，可使用 --listen-addr 让 agent 监听，再由服务端主动连入。
  默认开启自动升级：连上服务端（以及之后每小时）会比对版本，发现与服务端不一致时
  自动从服务端 /dl/ 下载同版本二进制替换自身并重启；可用 --auto-update=false 关闭。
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
		ServerURL:      *serverURL,
		Token:          *token,
		Name:           *name,
		Insecure:       *insecure,
		Interval:       *interval,
		ListenAddr:     *listenAddr,
		Version:        version,
		AutoUpdate:     *autoUpdate,
		UpdateInterval: *updateInterval,
		Logger:         lg,
	})

	lg.Printf("vmworks-agent %s 启动（%s/%s，自动升级 %v）", version, runtime.GOOS, runtime.GOARCH, *autoUpdate)
	if err := ag.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		lg.Printf("退出: %v", err)
		os.Exit(1)
	}
}

// runPrepare 实现 `vmworks-agent prepare`：检查或配置宿主机直通环境。
func runPrepare(args []string) {
	fs := flag.NewFlagSet("vmworks-agent prepare", flag.ExitOnError)
	apply := fs.Bool("apply", false, "执行修复（安装软件包、写内核参数与模块配置、启动 libvirtd）")
	reboot := fs.Bool("reboot", false, "修复完成后重启宿主机")
	user := fs.String("user", "", "需要加入 libvirt/kvm 组的系统用户（默认当前用户）")
	kargs := fs.String("kargs", "", "额外内核参数（逗号分隔）")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return
	}

	opts := hostprep.Options{Apply: *apply, Reboot: *reboot, User: *user}
	if *kargs != "" {
		opts.ExtraArgs = strings.Split(*kargs, ",")
	}
	var rep *hostprep.Report
	if opts.Apply {
		rep = hostprep.Apply(opts)
	} else {
		rep = hostprep.Check(opts)
	}
	if *asJSON {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "序列化失败: %v\n", err)
			return
		}
		fmt.Println(string(b))
		return
	}
	fmt.Print(hostprep.FormatText(rep))
	if !rep.Supported || rep.Summary.Fail > 0 || rep.Summary.Warn > 0 {
		if !opts.Apply && rep.Supported {
			fmt.Println("提示: 加 --apply 可自动安装软件包并写入内核 / 模块配置")
		}
	}
}
