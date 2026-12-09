// Lightweight, dependency-free HTML sanitizers for article rendering.
//
// The CMS deliberately allows raw HTML in article bodies (Hugo `unsafe` mode), so
// every place that injects rendered HTML into the DOM is an XSS sink. These helpers
// strip the dangerous elements/attributes without pulling in a full sanitizer
// dependency. Prefer DOMPurify if/when it is added to the project.

const BLOCKED_TAGS = new Set([
  'script', 'style', 'iframe', 'object', 'embed', 'link', 'meta', 'base', 'form', 'frame', 'frameset',
]);

function isDangerousUrl(value: string): boolean {
  const v = value.trim().toLowerCase().replace(/[\u0000-\u001f\s]/g, '');
  return v.startsWith('javascript:') || v.startsWith('vbscript:') || v.startsWith('data:text/html');
}

function scrubElement(el: Element) {
  for (const attr of Array.from(el.attributes)) {
    const name = attr.name.toLowerCase();
    const value = attr.value;
    if (name.startsWith('on')) {
      el.removeAttribute(attr.name);
      continue;
    }
    if (name === 'srcdoc') {
      el.removeAttribute(attr.name);
      continue;
    }
    if ((name === 'href' || name === 'src' || name === 'xlink:href' || name === 'formaction') && isDangerousUrl(value)) {
      el.removeAttribute(attr.name);
    }
  }
}

/**
 * Sanitize an HTML string in the browser (DOMParser). Returns '' when no DOM is
 * available (e.g. SSR) so nothing unsafe is ever emitted server-side.
 */
export function sanitizeHtmlString(html: string): string {
  if (!html) return '';
  if (typeof window === 'undefined' || typeof DOMParser === 'undefined') return '';
  try {
    const doc = new DOMParser().parseFromString(html, 'text/html');
    for (const tag of Array.from(doc.body.querySelectorAll('*'))) {
      if (BLOCKED_TAGS.has(tag.tagName.toLowerCase())) {
        tag.remove();
        continue;
      }
      scrubElement(tag);
    }
    return doc.body.innerHTML;
  } catch {
    return '';
  }
}

type HastNode = {
  type?: string;
  tagName?: string;
  properties?: Record<string, unknown>;
  children?: HastNode[];
};

/**
 * rehype plugin (works on the hast tree after `rehype-raw`) that removes dangerous
 * elements/attributes. No external dependencies.
 */
export function rehypeSanitizeLite() {
  const walk = (node: HastNode) => {
    if (!node || typeof node !== 'object') return;
    if (node.type === 'element' && node.tagName) {
      const tag = node.tagName.toLowerCase();
      if (BLOCKED_TAGS.has(tag)) {
        // Mark for removal by clearing children/tag; parent loop filters it.
        (node as { remove?: boolean }).remove = true;
      } else if (node.properties) {
        for (const key of Object.keys(node.properties)) {
          const lower = key.toLowerCase();
          const value = node.properties[key];
          const str = typeof value === 'string' ? value : Array.isArray(value) ? value.join(' ') : '';
          if (lower.startsWith('on') || lower === 'srcdoc') {
            delete node.properties[key];
            continue;
          }
          if (
            (lower === 'href' || lower === 'src' || lower === 'xlinkhref' || lower === 'formaction') &&
            isDangerousUrl(str)
          ) {
            delete node.properties[key];
          }
        }
      }
    }
    if (node.children) {
      node.children = node.children.filter((c) => !(c as { remove?: boolean }).remove);
      node.children.forEach(walk);
    }
  };
  return (tree: HastNode) => walk(tree);
}
