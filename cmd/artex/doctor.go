// doctor.go —— `artex doctor` 部署预检子命令。只读：不启动服务、不写 DB；
// data 目录可写性用临时文件探测并立即删除。每项打印 OK/WARN/FAIL/SKIP，
// --json 输出与认证 GET /api/system/readiness 共用的 readiness.Report。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Autumn-27/artex/config"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/readiness"
)

func runDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8787", "HTTP listen address（门控判定用，与主程序 -addr 同义）")
	dataDir := fs.String("data", filepath.Join(config.BaseDir(), "data"), "data directory（与主程序 -data 同义）")
	asJSON := fs.Bool("json", false, "输出与 /api/system/readiness 相同的 JSON 报告")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	dsn, source, dsnErr := db.DSN()
	opts := readiness.Options{
		Addr:        *addr,
		DataDir:     *dataDir,
		DBConfigErr: dsnErr,
		DBSource:    source,
	}
	if dsnErr == nil {
		opts.DBPing = func(ctx context.Context) (int, error) {
			return db.Probe(dsn)
		}
	}
	report := readiness.Collect(context.Background(), opts)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, "encode doctor report:", err)
			return 2
		}
	} else {
		fmt.Printf("ARTEX doctor —— 部署预检（只读，不启动服务、不写 DB)\n\n")
		for _, c := range report.Checks {
			fmt.Printf("[%s] %s: %s\n", strings.ToUpper(c.Status), c.Title, c.Note)
		}
		fmt.Printf("\n汇总：OK %d · WARN %d · FAIL %d · SKIP %d\n",
			report.Summary.OK, report.Summary.Warn, report.Summary.Fail, report.Summary.Skip)
		if !report.Ready {
			fmt.Println("存在 FAIL 项，请先修复再启动。")
		}
	}
	if !report.Ready {
		return 1
	}
	return 0
}
