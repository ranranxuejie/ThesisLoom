package pyexec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunFigureScriptGeneratesEditorialPNGAndSVG(t *testing.T) {
	if _, _, err := detectPython(); err != nil {
		t.Skip("python not installed: " + err.Error())
	}
	dir := t.TempDir()
	code := `
import matplotlib.pyplot as plt
from editorial_theme import THEME, apply_editorial_rc, panel_tag, clean_axes, save_publication_figure

apply_editorial_rc(chinese=True)
fig, ax = plt.subplots(figsize=(5.5, 3.2))
methods = ["Baseline-A", "Baseline-B", "Ours"]
vals = [0.742, 0.774, 0.812]
colors = [THEME["slate_light"], THEME["sky"], THEME["coral"]]
bars = ax.barh(methods, vals, color=colors, height=0.55)
ax.set_xlim(0.70, 0.84)
ax.set_xlabel("VUS-PR")
clean_axes(ax, grid_axis="x")
panel_tag(ax, "a", "主结果对比")
for bar, v in zip(bars, vals):
    ax.text(v + 0.002, bar.get_y() + bar.get_height()/2, f"{v:.3f}", va="center", fontsize=9.5)
save_publication_figure(fig, OUT_STEM, formats=("png", "svg"), dpi=200)
print("rendered ok")
`
	res := RunFigureScript(context.Background(), dir, "Fig. 2 Main", code, 45*time.Second)
	if !res.OK {
		t.Fatalf("figure script failed: exit=%d stderr=%s", res.ExitCode, res.Stderr)
	}
	if !strings.HasSuffix(res.PrimaryImage, ".png") {
		t.Fatalf("expected png primary image, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "figures", res.PrimaryImage)); err != nil {
		t.Fatalf("primary png missing on disk: %v", err)
	}
}
