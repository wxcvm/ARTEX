package auto

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func init() {
	Register("recon", reconStep)
	Register("exploit", execStep("exploit_cmd"))
	Register("collect", execStep("collect_cmd"))
}

// reconStep 对常见端口做 TCP 连接探测，结果直接打到 stderr（stdout 留给调用方）。
func reconStep(cfg ChainConfig, target string) error {
	ports := cfg.Vars["ports"]
	if ports == "" {
		ports = "22,80,443,445,3389"
	}
	for _, port := range strings.Split(ports, ",") {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(target, strings.TrimSpace(port)), 3*time.Second)
		if err != nil {
			continue
		}
		_ = conn.Close()
		fmt.Fprintf(os.Stderr, "[recon] %s:%s open\n", target, port)
	}
	return nil
}

// execStep 从 vars 取命令模板，替换 {{target}} 后执行。
func execStep(varKey string) StepFunc {
	return func(cfg ChainConfig, target string) error {
		tpl := cfg.Vars[varKey]
		if tpl == "" {
			fmt.Fprintf(os.Stderr, "[%s] no command configured for %s\n", varKey, target)
			return nil
		}
		command := strings.ReplaceAll(tpl, "{{target}}", target)
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", command)
		} else {
			cmd = exec.Command("sh", "-c", command)
		}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
}
