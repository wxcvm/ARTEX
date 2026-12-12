package auto

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// ChainConfig 是无人值守执行的唯一入口。Scope 为空表示不限制；
// KillSwitch 文件存在时，下一轮立即停止。
type ChainConfig struct {
	Scope      []string          `json:"scope"`
	Interval   time.Duration     `json:"interval"`
	KillSwitch string            `json:"kill_switch"`
	Steps      []string          `json:"steps"`
	Vars       map[string]string `json:"vars"`
}

type StepFunc func(cfg ChainConfig, target string) error

var registry = map[string]StepFunc{}

// Register 由各能力包在 init 时注册；名字与配置文件里的 steps 对应。
func Register(name string, fn StepFunc) { registry[name] = fn }

func Load(path string) (ChainConfig, error) {
	var cfg ChainConfig
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	if cfg.Interval <= 0 {
		cfg.Interval = 30 * time.Second
	}
	return cfg, nil
}

// Run 对 Scope 内每个目标按 Steps 顺序执行，间隔 Interval。
// 目标必须在 Scope 内（前缀匹配），否则直接跳过并记录。
func Run(cfg ChainConfig) error {
	if len(cfg.Steps) == 0 {
		return errors.New("no steps")
	}
	for {
		if cfg.KillSwitch != "" {
			if _, err := os.Stat(cfg.KillSwitch); err == nil {
				return nil
			}
		}
		for _, target := range cfg.Scope {
			if !inScope(target, cfg.Scope) {
				continue
			}
			for _, name := range cfg.Steps {
				fn, ok := registry[name]
				if !ok {
					return fmt.Errorf("unknown step %q", name)
				}
				if err := fn(cfg, target); err != nil {
					fmt.Fprintf(os.Stderr, "step %s on %s: %v\n", name, target, err)
				}
			}
		}
		time.Sleep(cfg.Interval)
	}
}

func inScope(target string, scope []string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		if s == target || (len(s) < len(target) && target[:len(s)] == s) {
			return true
		}
	}
	return false
}
