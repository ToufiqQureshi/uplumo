type OutlineItem = { level: number; text: string };

/**
 * H1-H3 headings in document order, skipping fenced code. The Nth item is the
 * Nth h1-h3 in the visual editor, which is how the outline scrolls to it.
 */
export function outlineOf(content: string): OutlineItem[] {
  let fenced = false;
  return content.split("\n").flatMap((line) => {
    if (/^\s*(?:```|~~~)/u.test(line)) {
      fenced = !fenced;
      return [];
    }
    if (fenced) return [];
    const match = line.trim().match(/^(#{1,3})\s+(.+)$/u);
    return match ? [{ level: match[1].length, text: match[2] }] : [];
  });
}
