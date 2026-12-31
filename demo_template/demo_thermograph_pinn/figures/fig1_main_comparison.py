import os, sys
import matplotlib
matplotlib.use('Agg')
OUT_STEM = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fig1_main_comparison")
OUT_DIR = os.path.dirname(os.path.abspath(__file__))

import os
import numpy as np
import matplotlib.pyplot as plt
from editorial_theme import THEME, apply_editorial_rc, save_publication_figure

apply_editorial_rc()

INK = THEME['text']
methods = ["Threshold\nBMS (60 °C)", "Bi-LSTM", "TCN", "Vanilla\nTransformer", "ST-GCN", "PINN-MLP\n(single-cell)", "ThermoGraph-\nPINN (ours)"]
f1   = np.array([71.8, 86.4, 88.1, 90.2, 92.6, 91.9, 97.4])
far  = np.array([18.4, 7.9, 6.8, 5.4, 4.2, 4.5, 1.2])
lead = np.array([38.2, 89.4, 96.7, 109.5, 121.3, 116.8, 142.6])
lat  = np.array([0.1, 4.6, 3.1, 11.4, 5.2, 1.9, 2.8])

colors = [THEME['slate']] * 6 + [THEME['coral']]
x = np.arange(len(methods))

fig, axes = plt.subplots(1, 2, figsize=(11.8, 4.6), gridspec_kw={'width_ratios': [1.38, 1.0]})

# ---------------- Panel (a) ----------------
ax = axes[0]
bars = ax.bar(x, f1, width=0.62, color=colors, edgecolor='white', linewidth=0.8, zorder=3)
for i, b in enumerate(bars):
    ax.text(b.get_x() + b.get_width()/2, b.get_height() + 0.9, f"{f1[i]:.1f}",
            ha='center', va='bottom', fontsize=8.2,
            fontweight='bold' if i == 6 else 'normal',
            color=THEME['coral'] if i == 6 else INK)

ax.set_ylim(60, 110)
ax.set_ylabel("F1-score (%)", fontsize=10)
ax.set_xticks(x)
ax.set_xticklabels(methods, fontsize=7.6)
ax.grid(axis='y', linestyle=':', linewidth=0.6, alpha=0.55, zorder=0)
ax.set_axisbelow(True)

ax2 = ax.twinx()
ax2.plot(x, far, marker='o', markersize=6.5, linewidth=1.6, linestyle='--',
         color=THEME['cobalt'], markerfacecolor='white', markeredgewidth=1.6, zorder=5)
for i in range(len(x)):
    ax2.annotate(f"{far[i]:.1f}", (x[i], far[i]), textcoords='offset points',
                 xytext=(0, 9), ha='center', fontsize=7.4, color=THEME['cobalt'])
ax2.set_ylim(0, 22)
ax2.set_ylabel("False alarm rate (%)", fontsize=10, color=THEME['cobalt'])
ax2.tick_params(axis='y', colors=THEME['cobalt'])
ax2.spines['right'].set_color(THEME['cobalt'])

ax.annotate("+4.8 pts vs. ST-GCN", xy=(6, 97.4), xytext=(3.3, 104.5),
            fontsize=8.0, color=THEME['coral'],
            arrowprops=dict(arrowstyle='->', color=THEME['coral'], lw=1.1))
ax.set_title("(a) F1-score and false alarm rate", fontsize=10.5, pad=8)

# ---------------- Panel (b) ----------------
ax = axes[1]
for i in range(len(methods)):
    is_ours = (i == 6)
    ax.scatter(lat[i], lead[i], s=230 if is_ours else 95,
               color=THEME['coral'] if is_ours else THEME['sky'],
               edgecolor=THEME['coral'] if is_ours else THEME['slate'],
               linewidth=1.6, zorder=5, marker='*' if is_ours else 'o')
labels = ["BMS", "Bi-LSTM", "TCN", "Transformer", "ST-GCN", "PINN-MLP", "Ours"]
offsets = [(6, -14), (6, 6), (6, 6), (-8, 10), (8, -4), (8, 6), (-12, 12)]
for i, lb in enumerate(labels):
    ax.annotate(lb, (lat[i], lead[i]), textcoords='offset points', xytext=offsets[i],
                fontsize=7.8, color=THEME['coral'] if i == 6 else INK,
                fontweight='bold' if i == 6 else 'normal')

ax.axhline(90, color=THEME['slate'], linestyle=':', linewidth=1.0, alpha=0.85)
ax.text(12.3, 92.0, "90 s evacuation lead-time target", fontsize=7.4,
        color=THEME['slate'], ha='right')

ax.set_xlabel("Inference latency per module frame (ms)", fontsize=10)
ax.set_ylabel("Mean warning lead time (s)", fontsize=10)
ax.set_xlim(-0.6, 12.6)
ax.set_ylim(20, 160)
ax.grid(linestyle=':', linewidth=0.6, alpha=0.5)
ax.set_axisbelow(True)
ax.set_title("(b) Lead time versus inference latency", fontsize=10.5, pad=8)

fig.tight_layout()
save_publication_figure(fig, os.environ['OUT_STEM'], formats=('png', 'svg', 'pdf'), dpi=300)
print("saved fig1")
