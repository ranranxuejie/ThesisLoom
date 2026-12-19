package verify

import (
	"strings"
	"testing"
)

func TestExperimentFactSheetDetectsOverlapsAndProtocolAlerts(t *testing.T) {
	mat := `### 表 2 主结果对比
| 方法 | PSM VUS-PR | SWaT-LowSNR VUS-PR |
| --- | --- | --- |
| PatchTST-AD* | 0.761 ± 0.006 | 0.720 ± 0.008 |
| Mamba-TSAD | 0.791 ± 0.004 | 0.774 ± 0.005 |
| SpecGate-Net | 0.794 ± 0.004 | 0.812 ± 0.005 |

> 注：PatchTST-AD* 沿用其默认窗口 W=32，其余方法使用 W=100。未做统计显著性检验。
> EdgeLine-A1 测试集仅含 18 个异常事件段。
> 训练耗时为 4.82 h，慢于 Mamba-TSAD 的 2.35 h。
`
	fs := BuildExperimentFactSheet(mat, []string{"Xu2022AnomalyTransformer", "Mathur2016SWaT"}, []string{"figures/fig1_architecture.png"})
	if fs.TableCount != 1 {
		t.Fatalf("expected 1 table, got %d", fs.TableCount)
	}
	if len(fs.OverlappingPairs) != 1 || fs.OverlappingPairs[0].Column != "PSM VUS-PR" {
		t.Fatalf("expected PSM overlap alert only, got %+v", fs.OverlappingPairs)
	}
	block := fs.RenderPromptBlock()
	for _, want := range []string{"PSM VUS-PR", "W=32", "n=18", "训练耗时"} {
		if !strings.Contains(block, want) {
			t.Fatalf("expected %q in rendered factsheet, got:\n%s", want, block)
		}
	}
}

func TestDirectionalComparisonGateCatchesInversion(t *testing.T) {
	prose := "其离线训练耗时为 4.82 h，慢于 PatchTST-AD 的 1.42 h 与 Mamba-TSAD 的 2.35 h，仅快于 AnomalyTransformer 的 3.65 h。"
	issues := CheckDirectionalComparisons("exp_eff", prose)
	if len(issues) != 1 {
		t.Fatalf("expected exactly 1 directional inversion, got %+v", issues)
	}
	if issues[0].LeftVal != 4.82 || issues[0].RightVal != 3.65 || issues[0].Operator != "仅快于" {
		t.Fatalf("unexpected directional issue: %+v", issues[0])
	}
}

func TestSplitSentencesPreservesDecimals(t *testing.T) {
	s := "nRMSE 由 0.0842 降至 0.0418，见 Fig. 2 所示。下一句独立成句。"
	parts := SplitSentencesSafe(s)
	if len(parts) != 2 {
		t.Fatalf("expected 2 sentences preserving decimals and Fig., got %d: %#v", len(parts), parts)
	}
}
