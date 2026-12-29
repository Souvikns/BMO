/** Inline styles for a label chip in its GitHub colour (six hex digits, no "#"), or null when unknown. */
export function labelStyle(hex: string | undefined): {
  backgroundColor: string;
  color: string;
  borderColor: string;
} | null {
  if (!hex || !/^[0-9a-f]{6}$/i.test(hex)) return null;
  return {
    backgroundColor: `#${hex}`,
    // Dark text on light labels, light text on dark ones, as GitHub does.
    color: isLight(hex) ? "var(--foreground)" : "var(--card)",
    borderColor: "transparent",
  };
}

/** Whether a hex colour is light enough that dark text reads better on it (relative luminance). */
export function isLight(hex: string): boolean {
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = Number.parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * (r ?? 0) + 0.7152 * (g ?? 0) + 0.0722 * (b ?? 0) > 0.4;
}

/** A label's colour in one repo, or in any repo when repo is "". */
export function colorOf(
  colors:
    | { [repo: string]: { [name: string]: string | undefined } | null | undefined }
    | null
    | undefined,
  repo: string,
  name: string,
): string | undefined {
  if (!colors) return undefined;
  if (repo) return colors[repo]?.[name];
  for (const byName of Object.values(colors)) {
    const c = byName?.[name];
    if (c) return c;
  }
  return undefined;
}
