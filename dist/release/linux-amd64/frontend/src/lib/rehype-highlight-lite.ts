/**
 * Lightweight rehype syntax highlighting plugin.
 * Uses highlight.js/lib/core with only common languages registered,
 * instead of the full highlight.js bundle (~190 languages, causes OOM).
 *
 * Registered languages (~10): javascript, typescript, python, go, rust,
 * bash, json, yaml, css, html, sql, markdown, diff
 */
import { visit } from 'unist-util-visit';
import type { Root, Element } from 'hast';
import hljs from 'highlight.js/lib/core';

// Register only the languages we need
import javascript from 'highlight.js/lib/languages/javascript';
import typescript from 'highlight.js/lib/languages/typescript';
import python from 'highlight.js/lib/languages/python';
import go from 'highlight.js/lib/languages/go';
import rust from 'highlight.js/lib/languages/rust';
import bash from 'highlight.js/lib/languages/bash';
import json from 'highlight.js/lib/languages/json';
import yaml from 'highlight.js/lib/languages/yaml';
import css from 'highlight.js/lib/languages/css';
import xml from 'highlight.js/lib/languages/xml';
import sql from 'highlight.js/lib/languages/sql';
import markdown from 'highlight.js/lib/languages/markdown';
import diff from 'highlight.js/lib/languages/diff';

hljs.registerLanguage('javascript', javascript);
hljs.registerLanguage('js', javascript);
hljs.registerLanguage('typescript', typescript);
hljs.registerLanguage('ts', typescript);
hljs.registerLanguage('python', python);
hljs.registerLanguage('go', go);
hljs.registerLanguage('rust', rust);
hljs.registerLanguage('bash', bash);
hljs.registerLanguage('shell', bash);
hljs.registerLanguage('sh', bash);
hljs.registerLanguage('json', json);
hljs.registerLanguage('yaml', yaml);
hljs.registerLanguage('yml', yaml);
hljs.registerLanguage('css', css);
hljs.registerLanguage('html', xml);
hljs.registerLanguage('xml', xml);
hljs.registerLanguage('sql', sql);
hljs.registerLanguage('markdown', markdown);
hljs.registerLanguage('md', markdown);
hljs.registerLanguage('diff', diff);

function getLanguage(node: Element): string | null {
  const className = node.properties?.className;
  if (!Array.isArray(className)) return null;
  for (const cls of className) {
    if (typeof cls === 'string' && cls.startsWith('language-')) {
      return cls.slice(9);
    }
  }
  return null;
}

export default function rehypeHighlightLite() {
  return (tree: Root) => {
    visit(tree, 'element', (node: Element, _index, parent) => {
      if (
        node.tagName !== 'code' ||
        !parent ||
        (parent as Element).tagName !== 'pre'
      ) {
        return;
      }

      const lang = getLanguage(node);
      const code = toString(node);

      if (!code.trim()) return;

      try {
        const result = lang && hljs.getLanguage(lang)
          ? hljs.highlight(code, { language: lang })
          : hljs.highlightAuto(code);

        node.properties = node.properties || {};
        node.properties.className = [
          ...(Array.isArray(node.properties.className) ? node.properties.className : []),
          'hljs',
        ];

        node.children = [{ type: 'raw', value: result.value }];
      } catch {
        // If highlighting fails, leave the code block unchanged
      }
    });
  };
}

/** Extract text content from a hast node */
function toString(node: any): string {
  if (node.type === 'text') return node.value || '';
  if (node.children) return node.children.map(toString).join('');
  return '';
}
