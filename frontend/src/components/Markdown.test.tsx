import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { Markdown } from "./Markdown";

const html = (text: string) => renderToStaticMarkup(<Markdown text={text} />);

describe("Markdown", () => {
  it("renders GitHub-flavoured Markdown", () => {
    const out = html(
      "## Steps\n\n- [x] run `asyncapi validate`\n\n| a | b |\n|---|---|\n| 1 | 2 |",
    );
    expect(out).toContain("<h2>Steps</h2>");
    expect(out).toContain("<code>asyncapi validate</code>");
    expect(out).toContain('type="checkbox"');
    expect(out).toContain("<table>");
  });

  it("never renders raw HTML from the body", () => {
    const out = html(
      '<script>alert(1)</script><img src="https://evil.example/x.png" onerror="x()">',
    );
    expect(out).not.toContain("<script");
    expect(out).not.toContain("<img");
  });

  it("doesn't load images", () => {
    const out = html("![screenshot](https://example.com/s.png)");
    expect(out).not.toContain("<img");
    expect(out).toContain("[image: screenshot");
  });

  it("drops javascript: links", () => {
    expect(html("[click](javascript:alert(1))")).not.toContain("javascript:");
  });
});
