// impact.go —— `artex impact drill`：破坏性影响演练子命令。
//
// 只跑自建隔离目录里的合成数据，不接触目标、不连 DB。用途是给客户/评审交付
// 「这类事件发生后有多少数据回不来、恢复要多久」的实测数字。
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/impact"
)

func runImpact(args []string) int {
	if len(args) == 0 || args[0] != "drill" {
		fmt.Print(`artex impact drill —— 破坏性影响演练（隔离目录 + 合成数据）

用法：
  artex impact drill [选项]

选项：
  --root <dir>     演练根（必须为空或不存在；默认临时目录随机路径）
  --files <n>      合成文件数（默认 500）
  --size <n>       单文件大小，支持 4k/1m（默认 4096）
  --destroy <r>    破坏比例 0..1（默认 0.3）
  --behavior <b>   delete|wipe|ransom（默认 delete；wipe/ransom 为高危，需 --ack-lab）
  --ack-lab        高危模式的显式确认（wipe/ransom 必填）
  --telemetry      输出该行为的遥测事件序列（检测工程用）
  --no-backup      不做备份副本（结果即最坏情况）
  --seed <n>       选择种子（同 seed 同结果，便于复现）
  --keep           保留演练根以便人工核对
  --json           输出 JSON

说明：删除动作只发生在演练根内，根必须带本命令写入的标记文件；
      盘根/系统目录、非空目录一律拒绝。

`)
		return 2
	}
	fs := flag.NewFlagSet("impact drill", flag.ContinueOnError)
	root := fs.String("root", "", "演练根")
	files := fs.Int("files", 500, "合成文件数")
	size := fs.String("size", "4096", "单文件大小（支持 4k/1m）")
	destroy := fs.Float64("destroy", 0.3, "破坏比例 0..1")
	behavior := fs.String("behavior", "delete", "破坏模式 delete|wipe|ransom")
	ackLab := fs.Bool("ack-lab", false, "高危模式（wipe/ransom）的显式确认")
	telemetry := fs.Bool("telemetry", false, "输出遥测事件序列")
	noBackup := fs.Bool("no-backup", false, "不做备份副本")
	seed := fs.Int64("seed", 0, "选择种子")
	keep := fs.Bool("keep", false, "保留演练根")
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	n, err := parseSize(*size)
	if err != nil {
		fmt.Fprintf(os.Stderr, "--size 解析失败：%v\n", err)
		return 2
	}
	rep, err := impact.Run(impact.Config{
		Root: *root, Files: *files, Size: n, DestroyRatio: *destroy,
		Backup: !*noBackup, Seed: *seed, Keep: *keep,
		Behavior: impact.Behavior(*behavior), AckLab: *ackLab, EmitTelemetry: *telemetry,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "演练未执行：%v\n", err)
		return 1
	}
	if *jsonOut {
		b, mErr := rep.Marshal()
		if mErr != nil {
			fmt.Fprintf(os.Stderr, "序列化失败：%v\n", mErr)
			return 1
		}
		fmt.Println(string(b))
		return 0
	}
	fmt.Print("ARTEX 破坏性影响演练\n\n")
	fmt.Print(rep.Render())
	return 0
}

// parseSize 解析 4096 / 4k / 1m 这类写法。
func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("空值")
	}
	mult := int64(1)
	switch s[len(s)-1] {
	case 'k':
		mult, s = 1024, s[:len(s)-1]
	case 'm':
		mult, s = 1024*1024, s[:len(s)-1]
	case 'g':
		mult, s = 1024*1024*1024, s[:len(s)-1]
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("必须为正数")
	}
	return n * mult, nil
}
