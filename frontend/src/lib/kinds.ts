/** A thread type as Go sends it (Card.type): bug, feature, question, docs, pr or "". */
export type ThreadType = "bug" | "feature" | "question" | "docs" | "pr" | "";

/** The type's name, and the Tailwind text and tint classes for its icon. */
export interface TypeLook {
  label: string;
  text: string;
  tint: string;
}

const LOOKS: Record<ThreadType, TypeLook> = {
  bug: { label: "Bug", text: "text-type-bug", tint: "bg-type-bug/12" },
  feature: { label: "Feature", text: "text-type-feature", tint: "bg-type-feature/12" },
  question: { label: "Question", text: "text-type-question", tint: "bg-type-question/12" },
  docs: { label: "Docs", text: "text-type-docs", tint: "bg-type-docs/12" },
  pr: { label: "Pull request", text: "text-type-pr", tint: "bg-type-pr/12" },
  "": { label: "Issue", text: "text-muted-foreground", tint: "bg-muted" },
};

/** How a thread type looks; unknown types look like a plain issue. */
export function typeLook(t: string): TypeLook {
  return LOOKS[(t in LOOKS ? t : "") as ThreadType];
}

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
