'use client';

import { useEffect, useMemo, useState } from 'react';
import { X, Star, ThumbsUp, Pin } from 'lucide-react';
import { api } from '@/lib/api';
import type {
  ApiResponse,
  Category,
  Tag,
  CurationEntry,
  CurationItem,
  CurationKind,
  CurationScopeType,
} from '@/types';

type Props = {
  contentId: string;
  contentTitle: string;
  onClose: () => void;
};

const KINDS: { kind: CurationKind; label: string; icon: typeof Star; hint: string }[] = [
  { kind: 'featured', label: '精华', icon: Star, hint: '进入精选集合（/featured/…）' },
  { kind: 'recommended', label: '推荐', icon: ThumbsUp, hint: '进入推荐集合（/recommended/…）' },
  { kind: 'pinned', label: '置顶', icon: Pin, hint: '在所选范围的列表里排到最前' },
];

// scope token format: "global" | "cat:<id>:<slug>" | "tag:<id>:<slug>"
function scopeToken(scope_type: CurationScopeType, id?: number, slug?: string): string {
  if (scope_type === 'global') return 'global';
  return `${scope_type === 'category' ? 'cat' : 'tag'}:${id}:${slug}`;
}

function tokenToItem(kind: CurationKind, token: string): CurationItem {
  if (token === 'global') return { kind, scope_type: 'global' };
  const [pfx, id, slug] = token.split(':');
  return {
    kind,
    scope_type: pfx === 'cat' ? 'category' : 'tag',
    scope_id: Number(id),
    scope_key: slug,
  };
}

function entryToToken(e: CurationEntry): string {
  if (e.scope_type === 'global') return 'global';
  return `${e.scope_type === 'category' ? 'cat' : 'tag'}:${e.scope_id}:${e.scope_key || ''}`;
}

export default function CurationModal({ contentId, contentTitle, onClose }: Props) {
  const [categories, setCategories] = useState<Category[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  // selected scope tokens per kind
  const [selected, setSelected] = useState<Record<CurationKind, Set<string>>>({
    featured: new Set(),
    recommended: new Set(),
    pinned: new Set(),
  });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const [catRes, tagRes, curRes] = await Promise.all([
          api.creatorGetCategories() as Promise<ApiResponse<Category[]>>,
          api.creatorGetTags() as Promise<ApiResponse<Tag[]>>,
          api.creatorGetCurations(contentId) as Promise<ApiResponse<CurationEntry[]>>,
        ]);
        if (cancelled) return;
        // categories may be a tree; flatten one level for selection.
        const flat: Category[] = [];
        const walk = (list: Category[]) => list.forEach((c) => { flat.push(c); if (c.children) walk(c.children); });
        walk(catRes.data || []);
        setCategories(flat);
        setTags(tagRes.data || []);
        const next: Record<CurationKind, Set<string>> = {
          featured: new Set(), recommended: new Set(), pinned: new Set(),
        };
        (curRes.data || []).forEach((e) => {
          if (next[e.kind]) next[e.kind].add(entryToToken(e));
        });
        setSelected(next);
      } catch {
        if (!cancelled) setError('加载运营数据失败');
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => { cancelled = true; };
  }, [contentId]);

  const toggle = (kind: CurationKind, token: string) => {
    setSelected((prev) => {
      const s = new Set(prev[kind]);
      if (s.has(token)) s.delete(token); else s.add(token);
      return { ...prev, [kind]: s };
    });
  };

  const items = useMemo<CurationItem[]>(() => {
    const out: CurationItem[] = [];
    (Object.keys(selected) as CurationKind[]).forEach((kind) => {
      selected[kind].forEach((token) => out.push(tokenToItem(kind, token)));
    });
    return out;
  }, [selected]);

  const save = async () => {
    setSaving(true);
    setError('');
    try {
      const res = (await api.creatorSetCurations(contentId, items)) as ApiResponse<null>;
      if (res.code !== 0) { setError(res.message || '保存失败'); return; }
      onClose();
    } catch {
      setError('保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" onMouseDown={onClose}>
      <div
        className="w-full max-w-lg max-h-[85vh] overflow-y-auto rounded-2xl bg-white shadow-xl"
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-border px-5 py-3">
          <div>
            <h2 className="text-sm font-semibold text-text">内容运营</h2>
            <p className="text-xs text-text-muted truncate max-w-[24rem]">{contentTitle}</p>
          </div>
          <button onClick={onClose} className="text-text-muted hover:text-text"><X size={18} /></button>
        </div>

        {loading ? (
          <div className="p-10 text-center text-text-muted text-sm">加载中…</div>
        ) : (
          <div className="px-5 py-4 space-y-5">
            {KINDS.map(({ kind, label, icon: Icon, hint }) => (
              <div key={kind}>
                <div className="flex items-center gap-2 mb-2">
                  <Icon size={15} className="text-primary" />
                  <span className="text-sm font-medium text-text">{label}</span>
                  <span className="text-xs text-text-muted">{hint}</span>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <ScopeChip
                    label="全局"
                    active={selected[kind].has('global')}
                    onClick={() => toggle(kind, 'global')}
                  />
                  {categories.map((c) => {
                    const t = scopeToken('category', c.id, c.slug);
                    return (
                      <ScopeChip key={t} label={`分类·${c.name}`} active={selected[kind].has(t)} onClick={() => toggle(kind, t)} />
                    );
                  })}
                  {tags.map((tg) => {
                    const t = scopeToken('tag', tg.id, tg.slug);
                    return (
                      <ScopeChip key={t} label={`标签·${tg.name}`} active={selected[kind].has(t)} onClick={() => toggle(kind, t)} />
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        )}

        {error && <p className="px-5 text-xs text-red-500">{error}</p>}

        <div className="flex items-center justify-end gap-2 border-t border-border px-5 py-3">
          <button onClick={onClose} className="px-3 py-1.5 text-xs rounded-lg text-text-secondary hover:bg-bg-secondary">取消</button>
          <button
            onClick={save}
            disabled={saving || loading}
            className="px-4 py-1.5 text-xs rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50"
          >
            {saving ? '保存中…' : '保存'}
          </button>
        </div>
      </div>
    </div>
  );
}

function ScopeChip({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`px-2.5 py-1 rounded-full text-xs border transition-colors ${
        active
          ? 'border-primary bg-primary text-white'
          : 'border-border text-text-secondary hover:bg-bg-secondary'
      }`}
    >
      {label}
    </button>
  );
}
