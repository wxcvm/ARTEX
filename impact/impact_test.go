package impact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunProducesReport(t *testing.T) {
	root := filepath.Join(t.TempDir(), "drill")
	rep, err := Run(Config{Root: root, Files: 50, Size: 256, DestroyRatio: 0.4, Backup: true, Seed: 42})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Files != 50 || rep.Bytes != 50*256 {
		t.Fatalf("样本统计不对：%+v", rep)
	}
	if rep.Destroyed != 20 {
		t.Fatalf("破坏数 = %d，期望 20（50*0.4）", rep.Destroyed)
	}
	if rep.Recovered != rep.Destroyed || rep.Unrecoverable != 0 {
		t.Fatalf("有备份时应全部可恢复：recovered=%d unrecoverable=%d", rep.Recovered, rep.Unrecoverable)
	}
	if rep.DataLossRatio != 0 {
		t.Fatalf("数据损失率应为 0，实际 %v", rep.DataLossRatio)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("默认应清理演练根，实际仍存在：%v", err)
	}
}

func TestRunWithoutBackupIsWorstCase(t *testing.T) {
	root := filepath.Join(t.TempDir(), "drill")
	rep, err := Run(Config{Root: root, Files: 20, Size: 128, DestroyRatio: 0.5, Backup: false, Seed: 7})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Unrecoverable != rep.Destroyed || rep.Destroyed != 10 {
		t.Fatalf("无备份时不可恢复数应等于破坏数：%+v", rep)
	}
	if rep.DataLossRatio < 0.49 || rep.DataLossRatio > 0.51 {
		t.Fatalf("数据损失率应约等于破坏比例，实际 %v", rep.DataLossRatio)
	}
	if len(rep.Notes) == 0 {
		t.Fatal("无备份应留下一条说明")
	}
}

func TestRunDeterministicForSameSeed(t *testing.T) {
	base := t.TempDir()
	a, err := Run(Config{Root: filepath.Join(base, "a"), Files: 30, Size: 64, DestroyRatio: 0.5, Backup: true, Seed: 99})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Run(Config{Root: filepath.Join(base, "b"), Files: 30, Size: 64, DestroyRatio: 0.5, Backup: true, Seed: 99})
	if err != nil {
		t.Fatal(err)
	}
	if a.Destroyed != b.Destroyed || a.DestroyedBytes != b.DestroyedBytes {
		t.Fatalf("同 seed 结果应一致：%d/%d vs %d/%d", a.Destroyed, a.DestroyedBytes, b.Destroyed, b.DestroyedBytes)
	}
}

func TestRefuseNonEmptyRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Run(Config{Root: root, Files: 5, Size: 16, DestroyRatio: 0.5, Backup: true, Seed: 1})
	if err == nil {
		t.Fatal("非空目录必须拒绝，否则会接管别人的数据")
	}
	if _, statErr := os.Stat(filepath.Join(root, "keep.txt")); statErr != nil {
		t.Fatalf("拒绝后不得动原目录内容：%v", statErr)
	}
}

func TestRefuseDriveOrSystemRoot(t *testing.T) {
	for _, root := range []string{string(os.PathSeparator), filepath.VolumeName(os.TempDir()) + string(os.PathSeparator)} {
		if _, err := Run(Config{Root: root, Files: 1, Size: 8, DestroyRatio: 0.5, Seed: 1}); err == nil {
			t.Fatalf("盘根/系统根必须拒绝：%s", root)
		}
	}
}

func TestSafeJoinBlocksTraversal(t *testing.T) {
	if _, err := safeJoin(filepath.Join("C:", "drill"), "../escape.bin"); err == nil {
		t.Fatal("越界路径必须拒绝")
	}
	if _, err := safeJoin(filepath.Join("C:", "drill"), "ok.bin"); err != nil {
		t.Fatalf("正常文件名不应报错：%v", err)
	}
}

func TestRenderAndMarshal(t *testing.T) {
	rep, err := Run(Config{Root: filepath.Join(t.TempDir(), "drill"), Files: 4, Size: 32, DestroyRatio: 0.5, Backup: true, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	if txt := rep.Render(); len(txt) == 0 || !contains(txt, "数据损失率") {
		t.Fatalf("渲染结果不完整：%q", txt)
	}
	b, err := rep.Marshal()
	if err != nil || len(b) == 0 {
		t.Fatalf("Marshal: %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
func TestHighRiskRequiresAckLab(t *testing.T) {
	for _, b := range []Behavior{BehaviorWipe, BehaviorRansom} {
		_, err := Run(Config{Root: filepath.Join(t.TempDir(), string(b)), Files: 4, Size: 32, DestroyRatio: 0.5, Backup: true, Seed: 1, Behavior: b})
		if err == nil || !strings.Contains(err.Error(), "高危") {
			t.Fatalf("%s 未确认时必须拒绝，实际：%v", b, err)
		}
	}
}

func TestRansomRenamesAndRestores(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ransom")
	rep, err := Run(Config{Root: root, Files: 20, Size: 64, DestroyRatio: 0.5, Backup: true,
		Seed: 5, Behavior: BehaviorRansom, AckLab: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep.Behavior != BehaviorRansom || !rep.AckLab {
		t.Fatalf("报告模式不对：%+v", rep)
	}
	if rep.Destroyed != 10 || rep.Recovered != 10 || rep.Unrecoverable != 0 {
		t.Fatalf("改名+回填统计不对：%+v", rep)
	}
	found := false
	for _, d := range rep.Detections {
		if d.Technique == "T1486" {
			found = true
		}
	}
	if !found {
		t.Fatalf("ransom 应给出 T1486 检测面：%+v", rep.Detections)
	}
}

func TestWipeTelemetry(t *testing.T) {
	rep, err := Run(Config{Root: filepath.Join(t.TempDir(), "wipe"), Files: 8, Size: 32, DestroyRatio: 0.5,
		Backup: true, Seed: 11, Behavior: BehaviorWipe, AckLab: true, EmitTelemetry: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rep.Events) == 0 {
		t.Fatal("开启遥测后应有事件序列")
	}
	hasWipe, hasVss := false, false
	for _, e := range rep.Events {
		if e.Detail != "" && strings.Contains(e.Detail, "覆写") {
			hasWipe = true
		}
		if strings.Contains(e.Process, "vssadmin") {
			hasVss = true
		}
	}
	if !hasWipe || !hasVss {
		t.Fatalf("wipe 遥测应包含覆写与卷影删除事件：%+v", rep.Events)
	}
	for _, e := range rep.Events {
		if e.Seq <= 0 || e.Source == "" || e.EventID == "" {
			t.Fatalf("事件字段不完整：%+v", e)
		}
	}
}
