package persist

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

type Config struct {
	Name    string
	Command string
	Args    []string
	User    string
}

// Install 按平台落地持久化：Windows 用 schtasks，Linux 用 systemd，
// 其它平台回退到 crontab。卸载走 Uninstall。
func Install(cfg Config) error {
	if cfg.Name == "" || cfg.Command == "" {
		return fmt.Errorf("name and command required")
	}
	switch runtime.GOOS {
	case "windows":
		args := []string{"/Create", "/SC", "ONLOGON", "/TN", cfg.Name, "/TR", cfg.Command}
		return exec.Command("schtasks", args...).Run()
	case "linux":
		unit := fmt.Sprintf("[Unit]\nDescription=%s\n\n[Service]\nExecStart=%s\nRestart=always\n\n[Install]\nWantedBy=multi-user.target\n", cfg.Name, cfg.Command)
		if err := writeUnit(cfg.Name, unit); err != nil {
			return err
		}
		return exec.Command("systemctl", "enable", "--now", cfg.Name).Run()
	default:
		line := fmt.Sprintf("@reboot %s", cfg.Command)
		return exec.Command("sh", "-c", fmt.Sprintf("(crontab -l 2>/dev/null; echo %q) | crontab -", line)).Run()
	}
}

func Uninstall(cfg Config) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("schtasks", "/Delete", "/TN", cfg.Name, "/F").Run()
	case "linux":
		return exec.Command("systemctl", "disable", "--now", cfg.Name).Run()
	default:
		return exec.Command("sh", "-c", "crontab -l | grep -v "+cfg.Name+" | crontab -").Run()
	}
}

func writeUnit(name, body string) error {
	path := "/etc/systemd/system/" + name + ".service"
	return os.WriteFile(path, []byte(body), 0o644)
}
