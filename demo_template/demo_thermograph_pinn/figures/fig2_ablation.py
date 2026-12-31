import os, sys
import matplotlib
matplotlib.use('Agg')
OUT_STEM = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fig2_ablation")
OUT_DIR = os.path.dirname(os.path.abspath(__file__))

import os
import numpy as np
import matplotlib.pyplot as plt
from editorial_theme import THEME, apply_editorial_rc, save_publication_figure

apply_editorial_rc()
INK = THEME['text']

variants = ["Full\nThermoGraph-PINN", "w/o PDE residual\n($\\lambda_{phys}=0$)",
            "w/o graph coupling\n(isolated nodes)", "w/o monotonic loss\n($\\lambda_{lead}=0$)",
            "w/o $\\Delta V$ feature"]
f1   = np.array([97.4, 93.5, 92.1, 95.8, 94.2])
far  = np.array([1.2, 3.8, 4.4, 2.1, 2.9])
lead = np.array([142.6, 124.1, 115.4, 128.9, 119.7])

d_f1   = f1[0] - f1
d_lead = lead[0] - lead
y = np.arange(len(variants))[::-1]

fig, axes = plt.subplots(1, 2, figsize=(11.8, 4.3), gridspec_kw={'width_ratios': [1.15, 1.0]})

# ---------- Panel (a): grouped horizontal bars ----------
ax = axes[0]
h = 0.36
ax.barh(y + h/2, f1, height=h, color=[THEME['coral']] + [THEME['sky']]*4,
        edgecolor='white', linewidth=0.8, zorder=3, label='F1-score (%)')
ax.barh(y - h/2, far, height=h, color=[THEME['navy']] + [THEME['slate_light']]*4,
        edgecolor='white', linewidth=0.8, zorder=3, label='False alarm rate (%)')
for i in range(len(variants)):
    ax.text(f1[i] + 0.7, y[i] + h/2, f"{f1[i]:.1f}", va='center', fontsize=7.8,
            color=THEME['coral'] if i == 0 else INK,
            fontweight='bold' if i == 0 else 'normal')
    ax.text(far[i] + 0.7, y[i] - h/2, f"{far[i]:.1f}", va='center', fontsize=7.8,
            color=THEME['navy'] if i == 0 else INK,
            fontweight='bold' if i == 0 else 'normal')
ax.set_yticks(y)
ax.set_yticklabels(variants, fontsize=8.0)
ax.set_xlim(0, 112)
ax.set_xlabel("Metric value (%)", fontsize=10)
ax.grid(axis='x', linestyle=':', linewidth=0.6, alpha=0.5, zorder=0)
ax.set_axisbelow(True)
ax.legend(fontsize=7.8, loc='lower right', frameon=False)
ax.set_title("(a) F1-score and false alarm rate", fontsize=10.5, pad=8)

# ---------- Panel (b): degradation dumbbell ----------
ax = axes[1]
yy = y[1:]
ax.hlines(yy, 0, d_f1[1:], color=THEME['coral'], linewidth=2.2, alpha=0.85, zorder=3)
ax.scatter(d_f1[1:], yy, s=95, color=THEME['coral'], edgecolor='white', linewidth=1.2, zorder=5)
for i in range(1, len(variants)):
    ax.annotate(f"-{d_f1[i]:.1f} pts", (d_f1[i], y[i]), textcoords='offset points',
                xytext=(8, 0), va='center', fontsize=7.8, color=THEME['coral'])

ax2 = ax.twiny()
ax2.hlines(yy - 0.0, 0, d_lead[1:], color=THEME['cobalt'], linewidth=2.2, alpha=0.55,
           linestyle='--', zorder=2)
ax2.scatter(d_lead[1:], yy, s=70, marker='D', color=THEME['cobalt'],
            edgecolor='white', linewidth=1.0, zorder=4)
for i in range(1, len(variants)):
    ax2.annotate(f"-{d_lead[i]:.1f} s", (d_lead[i], y[i]), textcoords='offset points',
                 xytext=(8, -11), va='center', fontsize=7.8, color=THEME['cobalt'])

ax.set_yticks(yy)
ax.set_yticklabels([""] * len(yy))
ax.set_xlim(0, 34)
ax2.set_xlim(0, 34)
ax.set_xlabel("F1-score degradation (percentage points)", fontsize=9.5, color=THEME['coral'])
ax2.set_xlabel("Mean lead-time degradation (s)", fontsize=9.5, color=THEME['cobalt'])
ax.tick_params(axis='x', colors=THEME['coral'])
ax2.tick_params(axis='x', colors=THEME['cobalt'])
ax.grid(axis='x', linestyle=':', linewidth=0.6, alpha=0.45, zorder=0)
ax.set_axisbelow(True)
ax.set_title("(b) Degradation relative to the full model", fontsize=10.5, pad=22)

fig.tight_layout()
save_publication_figure(fig, os.environ['OUT_STEM'], formats=('png', 'svg', 'pdf'), dpi=300)
print("saved fig2")
