// Package arsenal 维护 ARTEX 的能力资源目录（军火库索引）与能力链编译。
//
// 目录只承载元数据：上游地址、许可、噪声、授权档位与平台集成方式。它解决三个问题：
//
//  1. 「我们能做什么」——十类能力（exploit/evasion/implant/credential/persistence/
//     c2/automate/covert/exposure/resilience）的可检索索引；
//  2. 「这个东西怎么接进来」——integration 指向钉版清单（packaging/tools-manifest.json）
//     里的工具、skills/ 下的技能或平台内置模块，校验时逐条核对是否真的存在；
//  3. 「做这一步要什么授权」——tier（open/lab/roe）与 gate（none/scope/approval/lab）
//     两级，供 guard 的作用域强制与 intercept 审批流复用。
//
// 所有能力类别一视同仁：不设排除清单。未物化的实现由 dsh-purge 的 materialize 层
// 按模板生成，目录只负责索引与命令模板。
package arsenal

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Autumn-27/artex/tools"
)

//go:embed catalog.json
var embedded []byte

// Tier 是资源/步骤的授权档位。数值越大要求越高，编译能力链时取各步最大值。
type Tier string

const (
	TierOpen Tier = "open" // 只读/分析/公开情报，无目标侧副作用
	TierLab  Tier = "lab"  // 有载荷或破坏性副作用，只在隔离环境
	TierRoE  Tier = "roe"  // 目标侧进攻动作，需作用域 + RoE 双重满足
)

// Valid 报告档位是否是已知取值。
func (t Tier) Valid() bool { return t == TierOpen || t == TierLab || t == TierRoE }

// Rank 给档位排序（open=1, lab=2, roe=3），未知取值返回 0。
func (t Tier) Rank() int {
	switch t {
	case TierOpen:
		return 1
	case TierLab:
		return 2
	case TierRoE:
		return 3
	}
	return 0
}

// Label 返回档位的中文说明，用于 CLI 与报告。
func (t Tier) Label() string {
	switch t {
	case TierOpen:
		return "open（只读/分析）"
	case TierLab:
		return "lab（隔离实验环境）"
	case TierRoE:
		return "roe（作用域 + 授权书）"
	}
	return string(t) + "（未知档位）"
}

// Integration 描述资源如何接进平台。
type Integration struct {
	// Kind 取值：binary（钉版清单里的二进制）| skill（skills/ 下的技能）|
	// builtin（平台内置模块或仓库内文件）| external（需宿主自行安装）| manual（操作手册）
	Kind string `json:"kind"`
	// Ref 是 Kind 对应的标识：清单条目名 / 技能目录名 / 仓库相对路径 / 安装命令 / 文档锚点
	Ref string `json:"ref"`
}

// 可选覆盖元数据的校验上限：每个字段最多 16 条；每条去除首尾空白后最多 160 个
// Unicode 字符（rune）。字段整体缺省或为空切片都合法，用于兼容未标注的旧条目。
const (
	MaxCapabilityMetadataEntries    = 16
	MaxCapabilityMetadataEntryRunes = 160
)

// Resource 是目录里的一条能力资源。
type Resource struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Category    string      `json:"category"`
	Subcategory string      `json:"subcategory"`
	Summary     string      `json:"summary"`
	Upstream    string      `json:"upstream"`
	License     string      `json:"license"`
	Side        string      `json:"side"`           // operator（操作机）| target（目标侧）| both
	Platform    string      `json:"platform"`       // linux | windows | macos | cross | any
	Noise       int         `json:"noise"`          // 0..5，0=无目标侧动作，见 policy.noise
	Risk        string      `json:"risk,omitempty"` // low | medium | high | critical（缺省 = 未标）
	Tier        Tier        `json:"tier"`
	Integration Integration `json:"integration"`
	Prereqs     []string    `json:"prereqs,omitempty"`
	ATT         []string    `json:"attck,omitempty"`
	// Covers/Requires/Observables/Falsifiers 是可选的覆盖元数据：分别描述资源
	// 覆盖的能力、使用前提、可观测信号与可否定假设的证据。校验时会就地去除
	// 各条目的首尾空白；上限见 MaxCapabilityMetadataEntries/EntryRunes。
	Covers      []string `json:"covers,omitempty"`
	Requires    []string `json:"requires,omitempty"`
	Observables []string `json:"observables,omitempty"`
	Falsifiers  []string `json:"falsifiers,omitempty"`
	// Usage 是带 {{占位符}} 的命令模板（一条资源可以给多条）。runbook 层用它把能力链
	// 展开成可执行手册；没有模板的资源在 runbook 里按 integration 给执行说明。
	Usage []string `json:"usage,omitempty"`
	Notes string   `json:"notes,omitempty"`
}

// CategorySpec 是一类能力的定义。
type CategorySpec struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Intent      string   `json:"intent"`
	DefaultTier Tier     `json:"default_tier"`
	Phases      []string `json:"phases"`
}

// PhaseSpec 是能力链模板里的一个阶段。
type PhaseSpec struct {
	Key       string   `json:"key"`
	Title     string   `json:"title"`
	Gate      string   `json:"gate"` // none | scope | approval | lab
	Intent    string   `json:"intent"`
	Resources []string `json:"resources"`
	Exit      []string `json:"exit"`
}

// PlanSpec 是一条能力链模板。
type PlanSpec struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Trigger  string      `json:"trigger"`
	Category string      `json:"category"`
	Phases   []PhaseSpec `json:"phases"`
}

// Policy 是目录的口径说明（gate/tier/noise 的语义），只作文档用途。
type Policy struct {
	Gates map[string]string `json:"gates"`
	Tiers map[string]string `json:"tiers"`
	Noise string            `json:"noise"`
}

// Catalog 是 catalog.json 的整体结构。
type Catalog struct {
	Version    string         `json:"version"`
	Comment    string         `json:"_comment"`
	Policy     Policy         `json:"policy"`
	Categories []CategorySpec `json:"categories"`
	Resources  []Resource     `json:"resources"`
	Plans      []PlanSpec     `json:"plans"`
}

// Problem 是一条校验问题。Severity 为 error 时目录不可用；warn 只是集成侧缺失。
type Problem struct {
	Severity string `json:"severity"`
	Scope    string `json:"scope"` // catalog | manifest | skills
	Ref      string `json:"ref"`
	Message  string `json:"message"`
}

// ValidationError 聚合 Load 阶段的结构问题。
type ValidationError struct {
	Problems []Problem
}

// Error 实现 error，最多列出前 10 条，避免刷屏。
func (e *ValidationError) Error() string {
	if e == nil || len(e.Problems) == 0 {
		return ""
	}
	n := len(e.Problems)
	var b strings.Builder
	fmt.Fprintf(&b, "军火库目录校验失败：%d 个问题", n)
	for i, p := range e.Problems {
		if i == 10 {
			b.WriteString("\n  …（其余省略）")
			break
		}
		fmt.Fprintf(&b, "\n  - [%s] %s: %s", p.Ref, p.Scope, p.Message)
	}
	return b.String()
}

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

var (
	validSides     = map[string]bool{"operator": true, "target": true, "both": true}
	validPlatforms = map[string]bool{"linux": true, "windows": true, "macos": true, "cross": true, "any": true}
	validKinds     = map[string]bool{"binary": true, "skill": true, "builtin": true, "external": true, "manual": true}
	validGates     = map[string]bool{"none": true, "scope": true, "approval": true, "lab": true}
	validRisks     = map[string]bool{"": true, "low": true, "medium": true, "high": true, "critical": true}
)

// Load 解析并校验目录。未知字段直接报错——catalog.json 的结构变更必须同步本包。
func Load(r io.Reader) (*Catalog, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var c Catalog
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("解析 catalog: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

var (
	defaultOnce sync.Once
	defaultCat  *Catalog
	defaultErr  error
)

// Default 返回内嵌目录（只解析一次）。返回的指针只读，调用方不要改。
func Default() (*Catalog, error) {
	defaultOnce.Do(func() {
		defaultCat, defaultErr = Load(bytes.NewReader(embedded))
	})
	return defaultCat, defaultErr
}

// Validate 做结构校验：标识唯一、枚举取值合法、能力链引用的资源都存在。
// 集成侧（二进制/技能是否真的装了）由 ValidateAgainst 负责。
func (c *Catalog) Validate() error {
	var probs []Problem
	err := func(ref, format string, args ...any) {
		probs = append(probs, Problem{Severity: "error", Scope: "catalog", Ref: ref, Message: fmt.Sprintf(format, args...)})
	}
	normalizeList := func(ref, field string, values []string) []string {
		if len(values) == 0 {
			return nil
		}
		if len(values) > MaxCapabilityMetadataEntries {
			err(ref, "%s 条目数 %d 超过上限 %d", field, len(values), MaxCapabilityMetadataEntries)
		}
		out := make([]string, len(values))
		for i, raw := range values {
			v := strings.TrimSpace(raw)
			out[i] = v
			if v == "" {
				err(ref, "%s[%d] 不能为空", field, i)
				continue
			}
			if n := utf8.RuneCountInString(v); n > MaxCapabilityMetadataEntryRunes {
				err(ref, "%s[%d] 长度 %d 超过上限 %d 字符", field, i, n, MaxCapabilityMetadataEntryRunes)
			}
		}
		return out
	}
	if strings.TrimSpace(c.Version) == "" {
		err("version", "version 不能为空")
	}
	cats := map[string]bool{}
	for _, cat := range c.Categories {
		if !slugRE.MatchString(cat.Key) {
			err("category:"+cat.Key, "key 必须是 kebab-case 小写标识")
		}
		if cats[cat.Key] {
			err("category:"+cat.Key, "分类重复")
		}
		cats[cat.Key] = true
		if strings.TrimSpace(cat.Title) == "" {
			err("category:"+cat.Key, "title 不能为空")
		}
		if !cat.DefaultTier.Valid() {
			err("category:"+cat.Key, "default_tier %q 非法", cat.DefaultTier)
		}
	}
	if len(cats) == 0 {
		err("categories", "至少需要一个分类")
	}

	ids := map[string]bool{}
	for i := range c.Resources {
		r := &c.Resources[i]
		switch {
		case !slugRE.MatchString(r.ID):
			err("resource:"+r.ID, "id 必须是 kebab-case 小写标识")
		case ids[r.ID]:
			err("resource:"+r.ID, "id 重复")
		}
		ids[r.ID] = true
		if strings.TrimSpace(r.Name) == "" {
			err("resource:"+r.ID, "name 不能为空")
		}
		if !cats[r.Category] {
			err("resource:"+r.ID, "category %q 未在 categories 中定义", r.Category)
		}
		if !validRisks[r.Risk] {
			err("resource:"+r.ID, "risk %q 非法（low|medium|high|critical）", r.Risk)
		}
		if !r.Tier.Valid() {
			err("resource:"+r.ID, "tier %q 非法", r.Tier)
		}
		if r.Noise < 0 || r.Noise > 5 {
			err("resource:"+r.ID, "noise 必须在 0..5（当前 %d）", r.Noise)
		}
		if !validSides[r.Side] {
			err("resource:"+r.ID, "side %q 非法", r.Side)
		}
		if !validPlatforms[r.Platform] {
			err("resource:"+r.ID, "platform %q 非法", r.Platform)
		}
		if !validKinds[r.Integration.Kind] {
			err("resource:"+r.ID, "integration.kind %q 非法", r.Integration.Kind)
		}
		if strings.TrimSpace(r.Integration.Ref) == "" {
			err("resource:"+r.ID, "integration.ref 不能为空")
		}
		if r.Integration.Kind == "external" && !strings.HasPrefix(r.Upstream, "https://") {
			err("resource:"+r.ID, "external 资源必须有 https 上游地址")
		}
		if strings.TrimSpace(r.License) == "" {
			err("resource:"+r.ID, "license 不能为空（不确定请写 unknown）")
		}
		ref := "resource:" + r.ID
		r.Covers = normalizeList(ref, "covers", r.Covers)
		r.Requires = normalizeList(ref, "requires", r.Requires)
		r.Observables = normalizeList(ref, "observables", r.Observables)
		r.Falsifiers = normalizeList(ref, "falsifiers", r.Falsifiers)
		for i, u := range r.Usage {
			if strings.TrimSpace(u) == "" {
				err("resource:"+r.ID, "usage[%d] 不能为空", i)
				continue
			}
			if strings.Count(u, "{{") != len(placeholderRE.FindAllString(u, -1)) {
				err("resource:"+r.ID, "usage[%d] 占位符语法非法（只支持 {{name}}，小写字母开头）", i)
			}
		}
	}

	planIDs := map[string]bool{}
	for _, p := range c.Plans {
		if !slugRE.MatchString(p.ID) {
			err("plan:"+p.ID, "id 必须是 kebab-case 小写标识")
		}
		if planIDs[p.ID] {
			err("plan:"+p.ID, "id 重复")
		}
		planIDs[p.ID] = true
		if p.Category != "" && !cats[p.Category] {
			err("plan:"+p.ID, "category %q 未定义", p.Category)
		}
		if len(p.Phases) == 0 {
			err("plan:"+p.ID, "至少需要一个阶段")
		}
		seen := map[string]bool{}
		for _, ph := range p.Phases {
			if !slugRE.MatchString(ph.Key) {
				err("plan:"+p.ID, "阶段 key %q 非法", ph.Key)
			}
			if seen[ph.Key] {
				err("plan:"+p.ID, "阶段 key %q 重复", ph.Key)
			}
			seen[ph.Key] = true
			if !validGates[ph.Gate] {
				err("plan:"+p.ID+"/"+ph.Key, "gate %q 非法", ph.Gate)
			}
			if len(ph.Resources) == 0 {
				err("plan:"+p.ID+"/"+ph.Key, "阶段至少引用一个资源")
			}
			for _, rid := range ph.Resources {
				if !ids[rid] {
					err("plan:"+p.ID+"/"+ph.Key, "引用了不存在的资源 %q", rid)
				}
			}
		}
	}

	if len(probs) == 0 {
		return nil
	}
	sort.SliceStable(probs, func(i, j int) bool {
		if probs[i].Ref != probs[j].Ref {
			return probs[i].Ref < probs[j].Ref
		}
		return probs[i].Message < probs[j].Message
	})
	return &ValidationError{Problems: probs}
}

// ValidateAgainst 核对目录与部署实况：
//   - kind=binary 的 ref 必须出现在钉版清单（manifest 为 nil 时降级为一条 warn）；
//   - kind=skill 的 ref 必须是 skillDir 下真实存在的目录（技能可裁剪，缺失只 warn）。
//
// 内置（builtin）与外部（external/manual）不做存在性检查：前者是仓库内路径，
// 后者本来就由宿主自行准备。返回的问题里 error 表示目录与清单不自洽。
func (c *Catalog) ValidateAgainst(manifest *tools.Manifest, skillDir string) []Problem {
	var probs []Problem
	names := map[string]bool{}
	if manifest != nil {
		for _, e := range manifest.Tools {
			names[e.Name] = true
		}
	}
	for _, r := range c.Resources {
		switch r.Integration.Kind {
		case "binary":
			if manifest == nil {
				probs = append(probs, Problem{"warn", "manifest", r.ID, "钉版清单不可用，跳过二进制存在性校验"})
				continue
			}
			if !names[r.Integration.Ref] {
				probs = append(probs, Problem{"error", "manifest", r.ID, fmt.Sprintf("清单里没有工具 %q", r.Integration.Ref)})
			}
		case "skill":
			if strings.TrimSpace(skillDir) == "" {
				continue
			}
			p := filepath.Join(skillDir, r.Integration.Ref)
			if st, err := os.Stat(p); err != nil || !st.IsDir() {
				probs = append(probs, Problem{"warn", "skills", r.ID, fmt.Sprintf("技能目录不存在：%s", r.Integration.Ref)})
			}
		}
	}
	sort.SliceStable(probs, func(i, j int) bool {
		if probs[i].Severity != probs[j].Severity {
			return probs[i].Severity < probs[j].Severity
		}
		return probs[i].Ref < probs[j].Ref
	})
	return probs
}

// Resource 按 id 取资源。
func (c *Catalog) Resource(id string) (Resource, bool) {
	for _, r := range c.Resources {
		if r.ID == id {
			return r, true
		}
	}
	return Resource{}, false
}

// Category 按 key 取分类定义。
func (c *Catalog) Category(key string) (CategorySpec, bool) {
	for _, cat := range c.Categories {
		if cat.Key == key {
			return cat, true
		}
	}
	return CategorySpec{}, false
}

// SortedResources 返回按 id 排序的资源副本，保证输出确定。
func (c *Catalog) SortedResources() []Resource {
	out := make([]Resource, len(c.Resources))
	copy(out, c.Resources)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
