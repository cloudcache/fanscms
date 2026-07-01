import type { Media } from '@/types';
import type { ClipboardEvent, DragEvent } from 'react';

export function filesFromClipboard(event: ClipboardEvent): File[] {
  const items = event.clipboardData?.items;
  if (!items) return [];
  return Array.from(items)
    .filter((item) => item.kind === 'file')
    .map((item) => item.getAsFile())
    .filter((file): file is File => Boolean(file));
}

export function filesFromDrop(event: DragEvent): File[] {
  return Array.from(event.dataTransfer.files || []);
}

export function isImageFile(file: File) {
  return file.type.startsWith('image/');
}

export function isVideoFile(file: File) {
  return file.type.startsWith('video/');
}

export function isSupportedMediaFile(file: File) {
  return isImageFile(file) || isVideoFile(file);
}

export function mediaURL(media: Media) {
  return media.public_url || `/api/v1/media/${media.id}/file`;
}

export function imageMarkdown(media: Media, fallbackName = media.filename) {
  const alt = (media.alt_text || fallbackName || media.filename).replace(/]/g, '\\]');
  return `![${alt}](${mediaURL(media)})`;
}

export function videoMarkdown(media: Media, fallbackName = media.filename) {
  const title = (media.alt_text || fallbackName || media.filename).replace(/"/g, '\\"');
  return `{{< video src="${mediaURL(media)}" title="${title}" >}}`;
}

export function markdownForMedia(media: Media, fallbackName = media.filename) {
  return media.mime_type?.startsWith('video/')
    ? videoMarkdown(media, fallbackName)
    : imageMarkdown(media, fallbackName);
}

export function appendMarkdownBlock(body: string, markdown: string) {
  const trimmedEnd = body.replace(/\s+$/g, '');
  return `${trimmedEnd}${trimmedEnd ? '\n\n' : ''}${markdown}\n`;
}

export function countTextPostRunes(body: string) {
  const withoutMedia = body
    .replace(/!\[[^\]]*]\([^)]+\)/g, '')
    .replace(/\{\{<\s*video\b[^>]*>\}\}/g, '')
    .trim();
  return Array.from(withoutMedia).length;
}
