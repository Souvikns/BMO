import { Browser } from "@wailsio/runtime";
import { cn } from "cn";
import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";

// Issue and PR bodies are written by anyone, so:
// - raw HTML is never rendered (react-markdown's default; no rehype-raw);
// - links open in the browser, never inside the app's webview;
// - images aren't loaded, since a remote image can track who viewed it.
const components: Components = {
  a: ({ href, children }) => (
    <a
      href={href}
      onClick={(e) => {
        e.preventDefault();
        if (href && /^https?:\/\//.test(href)) void Browser.OpenURL(href);
      }}
      className="text-primary underline underline-offset-2"
    >
      {children}
    </a>
  ),
  img: ({ src, alt }) => (
    <span className="text-muted-foreground">
      [image{alt ? `: ${alt}` : ""}
      {typeof src === "string" && /^https?:\/\//.test(src) && (
        <>
          {" · "}
          <a
            href={src}
            onClick={(e) => {
              e.preventDefault();
              void Browser.OpenURL(src);
            }}
            className="text-primary underline underline-offset-2"
          >
            open
          </a>
        </>
      )}
      ]
    </span>
  ),
};

/** Renders GitHub-flavoured Markdown from an issue, PR or comment, safely. */
export function Markdown({ text, className }: { text: string; className?: string }) {
  return (
    <div className={cn("markdown text-sm", className)}>
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
        {text}
      </ReactMarkdown>
    </div>
  );
}
