/** The colour classes for an effort level or queue group: text, and a tinted chip. */
export function effortLook(level: string): { text: string; tint: string } {
  switch (level) {
    case "2m":
      return { text: "text-effort-2m", tint: "bg-effort-2m/12" };
    case "15m":
      return { text: "text-effort-15m", tint: "bg-effort-15m/12" };
    case "1h":
      return { text: "text-effort-1h", tint: "bg-effort-1h/12" };
    case "big":
      return { text: "text-effort-big", tint: "bg-effort-big/12" };
    default:
      return { text: "text-muted-foreground", tint: "bg-muted" };
  }
}
