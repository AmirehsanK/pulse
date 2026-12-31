import { expect, type Page } from "@playwright/test";

// axe can leave translucent backgrounds for manual review. Composite the
// actual solid fills in paint order, including the tint behind a badge.
export async function checkContrast(page: Page) {
  const failures = await page.evaluate(() => {
    const ctx = document.createElement("canvas").getContext("2d")!;
    function luminance(layers: string[]) {
      ctx.clearRect(0, 0, 1, 1);
      for (const color of layers) {
        ctx.fillStyle = color;
        ctx.fillRect(0, 0, 1, 1);
      }
      const linear = Array.from(ctx.getImageData(0, 0, 1, 1).data, (byte) => {
        const c = byte / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * linear[0]! + 0.7152 * linear[1]! + 0.0722 * linear[2]!;
    }
    const issues: string[] = [];
    const root = Array.from(document.querySelectorAll("dialog:modal")).at(-1) ?? document.body;
    for (const el of root.querySelectorAll<HTMLElement>("*")) {
      if (!el.getClientRects().length || el.matches(".visually-hidden, svg *, svg, .skip:not(:focus)")) continue;
      const style = getComputedStyle(el);
      const layers = [];
      for (let parent = el.parentElement; parent; parent = parent.parentElement) {
        layers.unshift(getComputedStyle(parent).backgroundColor);
      }
      const fill = [...layers, style.backgroundColor];
      const label = el.getAttribute("aria-label") || el.textContent?.trim().slice(0, 40) || el.tagName;
      function check(part: string, color: string, background: string[], minimum: number) {
        const a = luminance(background);
        const b = luminance([...background, color]);
        const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
        if (ratio < minimum) issues.push(`${label} ${part}: ${ratio.toFixed(2)} < ${minimum}`);
      }
      if (el.matches("input, textarea") || Array.from(el.childNodes).some((n) =>
        n.nodeType === Node.TEXT_NODE && n.textContent?.trim())) {
        check("text", style.color, fill, 4.5);
      }
      if (el.matches("input:placeholder-shown")) {
        check("placeholder", getComputedStyle(el, "::placeholder").color, fill, 4.5);
      }
      if (el.matches("input, textarea, .secondary:enabled, .filters [aria-pressed=true]")) {
        check("border", style.borderTopWidth === "0px" ? "transparent" : style.borderTopColor, layers, 3);
      }
      if (el.matches(".pulse-button:not(.secondary):enabled")) check("fill", style.backgroundColor, layers, 3);
      if (el.matches(":focus-visible, .theme-picker label:has(:focus-visible)")) {
        check("focus", style.outlineStyle === "none" ? "transparent" : style.outlineColor, layers, 3);
      }
    }
    return issues;
  });
  expect.soft(failures).toEqual([]);
}
