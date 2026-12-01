import type { Detail } from "../../../bindings/github.com/Souvikns/BMO/internal/app/models";

/** Who takes part in the thread, and in what role. */
export function PeopleTab({ detail }: { detail: Detail }) {
  return (
    <ul className="flex max-w-3xl flex-col divide-y divide-border rounded-lg border border-border bg-card">
      {(detail.people ?? []).map((p) => {
        const tags = [
          p.isBot && "bot",
          p.maintainer && "maintainer",
          p.firstContribution && "first contribution",
        ].filter(Boolean);
        return (
          <li key={p.login} className="flex flex-col gap-0.5 px-4 py-3 text-sm">
            <p>
              <span className="font-semibold">@{p.login}</span>
              {tags.length > 0 && (
                <span className="text-muted-foreground"> · {tags.join(" · ")}</span>
              )}
            </p>
            <p className="text-muted-foreground">
              {[
                ...(p.roles ?? []),
                p.comments > 0 && `${p.comments} ${p.comments === 1 ? "comment" : "comments"}`,
              ]
                .filter(Boolean)
                .join(" · ") || "mentioned"}
            </p>
          </li>
        );
      })}
    </ul>
  );
}
