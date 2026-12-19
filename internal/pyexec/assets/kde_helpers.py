"""Pure-NumPy statistical helpers (zero scipy/sklearn dependency)."""
import numpy as np


def kde_1d(samples, x_grid, bw_factor=1.0):
    arr = np.asarray(samples, dtype=float)
    arr = arr[np.isfinite(arr)]
    n = len(arr)
    std = np.std(arr, ddof=1)
    iqr = np.subtract(*np.percentile(arr, [75, 25]))
    sigma = min(std, iqr / 1.349) if iqr > 0 else std
    h = max(bw_factor * 0.9 * sigma * (n ** (-0.2)), 1e-6)
    out = np.zeros_like(x_grid, dtype=float)
    inv_norm = 1.0 / (n * h * np.sqrt(2.0 * np.pi))
    for i in range(0, n, 2000):
        diff = (x_grid[:, None] - arr[None, i:i + 2000]) / h
        out += np.exp(-0.5 * diff * diff).sum(axis=1)
    return out * inv_norm


def kde_2d(x, y, xg, yg, bw_factor=1.0):
    x = np.asarray(x, dtype=float)
    y = np.asarray(y, dtype=float)
    n = len(x)
    hx = max(bw_factor * np.std(x, ddof=1) * (n ** (-1.0 / 6.0)), 1e-6)
    hy = max(bw_factor * np.std(y, ddof=1) * (n ** (-1.0 / 6.0)), 1e-6)
    kx = np.exp(-0.5 * ((xg[:, None] - x[None, :]) / hx) ** 2)
    ky = np.exp(-0.5 * ((yg[:, None] - y[None, :]) / hy) ** 2)
    return (ky @ kx.T) / (n * 2.0 * np.pi * hx * hy)


def kruskal_wallis_3groups(g1, g2, g3):
    groups = [np.asarray(g, dtype=float) for g in (g1, g2, g3)]
    all_vals = np.concatenate(groups)
    n = len(all_vals)
    order = np.argsort(all_vals)
    ranks = np.empty(n, dtype=float)
    ranks[order] = np.arange(1, n + 1, dtype=float)
    sv = all_vals[order]
    i = 0
    while i < n:
        j = i + 1
        while j < n and sv[j] == sv[i]:
            j += 1
        if j - i > 1:
            ranks[order[i:j]] = 0.5 * (i + 1 + j)
        i = j
    start, s_term = 0, 0.0
    for g in groups:
        ni = len(g)
        ri = ranks[start:start + ni].sum()
        s_term += (ri * ri) / ni
        start += ni
    H = (12.0 / (n * (n + 1))) * s_term - 3.0 * (n + 1)
    p_val = float(np.exp(-0.5 * max(H, 0.0)))
    return float(H), p_val
