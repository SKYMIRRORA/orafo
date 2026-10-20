package council

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"orafo/internal/data"
)

type EvidenceLoader func(context.Context, data.Principal) ([]data.CouncilEvidence, []string)

// DevelopmentSource reads only fixed development summaries. A server operator
// binds a repository to ONE workspace; UI input can never select paths/commands.
func DevelopmentSource(root, workspace string) EvidenceLoader {
	return func(ctx context.Context, p data.Principal) ([]data.CouncilEvidence, []string) {
		evidence := []data.CouncilEvidence{}
		gaps := []string{}
		if root == "" || workspace == "" || p.WorkspaceID != workspace {
			return evidence, []string{"ORAFO开发工程资料尚未为当前工作室配置；业务Runtime计数不代表产品开发进度。"}
		}
		absolute, err := filepath.Abs(root)
		if err != nil {
			return evidence, []string{"开发工程目录暂不可读。"}
		}
		now := time.Now()
		stamp := now.UTC().Format(time.RFC3339Nano)
		read := func(relative string, max int64) ([]byte, error) {
			f, e := os.Open(filepath.Join(absolute, filepath.FromSlash(relative)))
			if e != nil {
				return nil, e
			}
			defer f.Close()
			b, e := io.ReadAll(io.LimitReader(f, max+1))
			if int64(len(b)) > max {
				return nil, fmt.Errorf("summary too large")
			}
			return b, e
		}
		var snapshot struct {
			GeneratedAt string `json:"generatedAt"`
			Version     string `json:"version"`
			Sources     []struct {
				Path string `json:"path"`
				Hash string `json:"sha256"`
			} `json:"sources"`
			Modules []struct {
				Name     string `json:"name"`
				Progress string `json:"progress"`
				Boundary string `json:"boundary"`
			} `json:"modules"`
			Requirements []struct {
				ID       string `json:"id"`
				Progress string `json:"progress"`
			} `json:"requirements"`
		}
		raw, err := read("docs/design/feature-progress/snapshot.json", 16<<20)
		if err != nil || json.Unmarshal(raw, &snapshot) != nil {
			gaps = append(gaps, "功能进度快照暂不可读，未推断模块完成情况。")
		} else {
			counts := map[string]int{}
			boundaries := []string{}
			for _, m := range snapshot.Modules {
				counts[m.Progress]++
				if m.Boundary != "" && len(boundaries) < 8 {
					boundaries = append(boundaries, m.Name+"："+m.Boundary)
				}
			}
			body, _ := json.Marshal(struct {
				Version          string         `json:"version"`
				Modules          int            `json:"modules"`
				Requirements     int            `json:"requirements"`
				Status           map[string]int `json:"status"`
				BoundaryExamples []string       `json:"boundaryExamples"`
				BoundaryCoverage string         `json:"boundaryCoverage"`
			}{snapshot.Version, len(snapshot.Modules), len(snapshot.Requirements), counts, boundaries, "仅前8项已记录边界示例，完整清单见原快照；文档状态不代表业务验收"})
			evidence = append(evidence, data.CouncilEvidence{ID: "development.progress", Type: "observation", Label: "ORAFO工程功能与需求快照", Detail: string(body), Source: "repository:docs/design/feature-progress/snapshot.json", ObservedAt: stamp})
			mismatch, missing := []string{}, []string{}
			allowed := map[string]bool{"README.md": true, "CLAUDE.md": true, "AGENTS.md": true, "docs/design/2026-10-需求台账.md": true, "docs/design/2026-10-20-module-progress.md": true, "docs/design/2026-10-19-features-and-progress.md": true, "docs/design/需求与进度规范.md": true}
			seen := map[string]bool{}
			for _, src := range snapshot.Sources {
				if !allowed[src.Path] {
					continue
				}
				seen[src.Path] = true
				b, e := read(src.Path, 4<<20)
				sum := sha256.Sum256(b)
				if e != nil {
					missing = append(missing, src.Path)
				} else if hex.EncodeToString(sum[:]) != src.Hash {
					mismatch = append(mismatch, src.Path)
				}
			}
			for required := range allowed {
				if !seen[required] {
					missing = append(missing, required)
				}
			}
			generated, dateErr := time.Parse(time.RFC3339Nano, snapshot.GeneratedAt)
			ageExpired := dateErr == nil && now.Sub(generated) > 24*time.Hour
			futureDated := dateErr == nil && generated.After(now.Add(5*time.Minute))
			stale := dateErr != nil || ageExpired || futureDated || len(mismatch)+len(missing) > 0
			if stale {
				gaps = append(gaps, "工程进度投影已过期或与原文摘要不一致；以上仅为历史文档观察，须重建核对。")
			}
			sort.Strings(mismatch)
			sort.Strings(missing)
			freshness, _ := json.Marshal(map[string]any{"generatedAt": snapshot.GeneratedAt, "stale": stale, "ageExpired": ageExpired, "timestampInvalid": dateErr != nil, "futureDated": futureDated, "sourceMismatchPaths": mismatch, "missingSourcePaths": missing, "scope": "仅校验这一份工程进度投影的日期和七份固定来源摘要；不评价所有文档，不证明项目构建、测试、真实模型或业务验收是否执行。"})
			evidence = append(evidence, data.CouncilEvidence{ID: "development.freshness", Type: "fact", Label: "工程快照时效", Detail: string(freshness), Source: "repository:feature-progress-source-hashes", ObservedAt: stamp})
		}
		work, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		cmd := exec.CommandContext(work, "git", "--no-optional-locks", "-c", "core.fsmonitor=false", "status", "--porcelain=v1", "-uno")
		cmd.Dir = absolute
		output, err := cmd.Output()
		if err != nil {
			gaps = append(gaps, "Git工作区摘要暂不可读，未推断提交或发布状态。")
		} else {
			changed := 0
			for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
				if strings.TrimSpace(line) != "" {
					changed++
				}
			}
			gitSummary, _ := json.Marshal(map[string]any{"trackedChanged": changed, "untrackedCollected": false, "observerPerformedBuild": false, "observerPerformedTests": false, "projectBuildEvidence": "not_collected", "projectTestEvidence": "not_collected", "scope": "仅统计Git已跟踪文件变化；观察器本次未执行构建或测试，不代表项目未执行，不证明修改正确，也不能据此判断实现或验收成败。"})
			evidence = append(evidence, data.CouncilEvidence{ID: "development.git", Type: "fact", Label: "Git已跟踪文件工作区状态", Detail: string(gitSummary), Source: "repository:git-status-porcelain-tracked", ObservedAt: stamp})
		}
		gaps = append(gaps, "开发资料采集只读进度快照和Git状态；未自动运行测试、读取源码全文、收集线上异常或执行修正。")
		return evidence, gaps
	}
}
