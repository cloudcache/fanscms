'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import type { Tag, ApiResponse } from '@/types';
import { Plus, X, Pencil, Trash2, Tags as TagsIcon } from 'lucide-react';

function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[\s_]+/g, '-')
    .replace(/[^\w\u4e00-\u9fff-]/g, '')
    .replace(/--+/g, '-')
    .replace(/^-+|-+$/g, '');
}

interface TagFormData {
  name: string;
  slug: string;
}

function TagModal({
  open,
  tag,
  onClose,
  onSave,
}: {
  open: boolean;
  tag: Tag | null;
  onClose: () => void;
  onSave: (data: TagFormData, id?: number) => Promise<void>;
}) {
  const [form, setForm] = useState<TagFormData>({ name: '', slug: '' });
  const [saving, setSaving] = useState(false);
  const [autoSlug, setAutoSlug] = useState(true);

  useEffect(() => {
    if (tag) {
      setForm({ name: tag.name, slug: tag.slug });
      setAutoSlug(false);
    } else {
      setForm({ name: '', slug: '' });
      setAutoSlug(true);
    }
  }, [tag, open]);

  if (!open) return null;

  const handleNameChange = (name: string) => {
    setForm((prev) => ({
      ...prev,
      name,
      slug: autoSlug ? slugify(name) : prev.slug,
    }));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await onSave(form, tag?.id);
      onClose();
    } catch (err) {
      console.error('Failed to save tag:', err);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50">
      <div className="bg-white rounded-xl shadow-xl w-full max-w-sm mx-4">
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <h2 className="text-lg font-semibold text-text">
            {tag ? '编辑标签' : '新建标签'}
          </h2>
          <button onClick={onClose} className="p-1 rounded hover:bg-bg-secondary transition-colors">
            <X size={18} className="text-text-muted" />
          </button>
        </div>
        <form onSubmit={handleSubmit} className="p-6 space-y-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">标签名称</label>
            <input
              type="text"
              required
              value={form.name}
              onChange={(e) => handleNameChange(e.target.value)}
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">Slug</label>
            <input
              type="text"
              required
              value={form.slug}
              onChange={(e) => {
                setAutoSlug(false);
                setForm({ ...form, slug: e.target.value });
              }}
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text font-mono focus:outline-none focus:border-primary"
            />
          </div>
          <div className="flex justify-end gap-3 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg border border-border hover:bg-bg-secondary transition-colors"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={saving}
              className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:bg-primary/90 transition-colors disabled:opacity-50"
            >
              {saving ? '保存中...' : '保存'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

export default function TagsPage() {
  const [tags, setTags] = useState<Tag[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingTag, setEditingTag] = useState<Tag | null>(null);

  // Inline add
  const [addingInline, setAddingInline] = useState(false);
  const [inlineName, setInlineName] = useState('');
  const [inlineSaving, setInlineSaving] = useState(false);

  // Bulk select
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [batchMessage, setBatchMessage] = useState('');
  const [batchWorking, setBatchWorking] = useState(false);

  const fetchTags = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminGetTags()) as ApiResponse<Tag[]>;
      setTags(res.data || []);
    } catch (err) {
      console.error('Failed to load tags:', err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchTags();
  }, [fetchTags]);

  const toggleSelect = (id: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelectAll = () => {
    if (selectedIds.size === tags.length && tags.length > 0) {
      setSelectedIds(new Set());
    } else {
      setSelectedIds(new Set(tags.map((t) => t.id)));
    }
  };

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    if (!window.confirm(`确定要批量删除 ${selectedIds.size} 个标签吗？`)) return;
    setBatchWorking(true);
    setBatchMessage('');
    let success = 0;
    let failed = 0;
    for (const id of Array.from(selectedIds)) {
      try {
        await api.adminDeleteTag(id);
        success++;
      } catch {
        failed++;
      }
    }
    setBatchMessage(`批量删除完成：成功 ${success}，失败 ${failed}`);
    setBatchWorking(false);
    setSelectedIds(new Set());
    fetchTags();
  };

  const handleSave = async (data: TagFormData, id?: number) => {
    if (id) {
      await api.adminUpdateTag(id, data);
    } else {
      await api.adminCreateTag(data);
    }
    fetchTags();
  };

  const handleInlineAdd = async () => {
    if (!inlineName.trim()) return;
    setInlineSaving(true);
    try {
      await api.adminCreateTag({ name: inlineName.trim(), slug: slugify(inlineName.trim()) });
      setInlineName('');
      setAddingInline(false);
      fetchTags();
    } catch (err) {
      console.error('Failed to create tag:', err);
    } finally {
      setInlineSaving(false);
    }
  };

  const handleDelete = async (tag: Tag) => {
    if (!window.confirm(`确定要删除标签「${tag.name}」吗？`)) return;
    try {
      await api.adminDeleteTag(tag.id);
      fetchTags();
    } catch (err) {
      console.error('Failed to delete tag:', err);
    }
  };

  return (
    <div className="max-w-4xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">标签管理</h1>
        <button
          onClick={() => {
            setEditingTag(null);
            setModalOpen(true);
          }}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors"
        >
          <Plus size={16} />
          新建标签
        </button>
      </div>

      {/* Inline add */}
      <div className="mb-4">
        {addingInline ? (
          <div className="bg-white rounded-xl border border-border p-4 flex items-center gap-3">
            <input
              type="text"
              autoFocus
              placeholder="输入标签名称..."
              value={inlineName}
              onChange={(e) => setInlineName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') handleInlineAdd();
                if (e.key === 'Escape') setAddingInline(false);
              }}
              className="flex-1 h-9 px-3 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary"
            />
            <button
              onClick={handleInlineAdd}
              disabled={inlineSaving || !inlineName.trim()}
              className="h-9 px-4 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors disabled:opacity-50"
            >
              {inlineSaving ? '添加中...' : '添加'}
            </button>
            <button
              onClick={() => { setAddingInline(false); setInlineName(''); }}
              className="h-9 px-3 text-sm text-text-secondary rounded-lg border border-border hover:bg-bg-secondary transition-colors"
            >
              取消
            </button>
          </div>
        ) : (
          <button
            onClick={() => setAddingInline(true)}
            className="inline-flex items-center gap-2 px-4 py-2 text-sm text-text-secondary border border-dashed border-border rounded-lg hover:bg-bg-secondary hover:text-text transition-colors"
          >
            <Plus size={16} />
            快速添加标签
          </button>
        )}
      </div>

      {/* Batch message */}
      {batchMessage && (
        <div className="mb-4 rounded-lg border border-border bg-white px-4 py-2 text-sm text-text-secondary">
          {batchMessage}
        </div>
      )}

      {/* Batch toolbar */}
      {!loading && tags.length > 0 && selectedIds.size > 0 && (
        <div className="mb-3 flex items-center justify-between rounded-lg border border-border bg-white px-4 py-2">
          <span className="text-sm text-text-secondary">已选 {selectedIds.size} 项</span>
          <button
            onClick={handleBatchDelete}
            disabled={batchWorking}
            className="px-3 py-1.5 rounded text-xs font-medium bg-red-600 text-white hover:bg-red-700 transition-colors disabled:opacity-50"
          >
            {batchWorking ? '删除中...' : '批量删除'}
          </button>
        </div>
      )}

      {/* Tags table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        {loading ? (
          <div className="p-5 flex flex-wrap gap-2">
            {[...Array(12)].map((_, i) => (
              <div key={i} className="h-8 w-20 bg-bg-tertiary rounded-full animate-pulse" />
            ))}
          </div>
        ) : tags.length === 0 ? (
          <div className="py-12 text-center">
            <TagsIcon size={36} className="mx-auto text-text-muted mb-2" />
            <p className="text-text-muted text-sm">暂无标签</p>
          </div>
        ) : (
          <>
            {/* ── Mobile card list (< sm) ── */}
            <div className="sm:hidden divide-y divide-border-light">
              {tags.map((tag) => (
                <div
                  key={`m-${tag.id}`}
                  className={`p-4 ${selectedIds.has(tag.id) ? 'bg-primary/5' : ''}`}
                >
                  <div className="flex items-center gap-3">
                    <input
                      type="checkbox"
                      checked={selectedIds.has(tag.id)}
                      onChange={() => toggleSelect(tag.id)}
                      className="w-4 h-4 rounded border-border-light accent-primary shrink-0"
                    />
                    <div className="flex-1 min-w-0">
                      <p
                        className="text-sm font-medium text-text cursor-pointer hover:text-primary"
                        onClick={() => { setEditingTag(tag); setModalOpen(true); }}
                      >
                        {tag.name}
                      </p>
                      <p className="text-xs text-text-muted font-mono mt-0.5">{tag.slug}</p>
                    </div>
                    <div className="flex items-center gap-1 shrink-0">
                      <button
                        onClick={() => { setEditingTag(tag); setModalOpen(true); }}
                        className="p-1.5 text-primary hover:bg-primary/10 rounded-lg transition-colors"
                      >
                        <Pencil size={14} />
                      </button>
                      <button
                        onClick={() => handleDelete(tag)}
                        className="p-1.5 text-red-500 hover:bg-red-50 rounded-lg transition-colors"
                      >
                        <Trash2 size={14} />
                      </button>
                    </div>
                  </div>
                </div>
              ))}
            </div>

            {/* ── Desktop table (≥ sm) ── */}
            <table className="hidden sm:table w-full text-sm">
              <thead>
                <tr className="border-b border-border bg-bg-secondary">
                  <th className="text-left px-4 py-3 w-10">
                    <input
                      type="checkbox"
                      checked={selectedIds.size === tags.length && tags.length > 0}
                      onChange={toggleSelectAll}
                      className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                    />
                  </th>
                  <th className="text-left px-3 py-3 font-medium text-text-secondary">名称</th>
                  <th className="text-left px-3 py-3 font-medium text-text-secondary">Slug</th>
                  <th className="text-left px-3 py-3 font-medium text-text-secondary w-32">租户</th>
                  <th className="text-left px-3 py-3 font-medium text-text-secondary w-32">操作</th>
                </tr>
              </thead>
              <tbody>
                {tags.map((tag) => (
                  <tr
                    key={tag.id}
                    className={`border-b border-border-light hover:bg-bg-secondary transition-colors ${
                      selectedIds.has(tag.id) ? 'bg-primary/5' : ''
                    }`}
                  >
                    <td className="px-4 py-3">
                      <input
                        type="checkbox"
                        checked={selectedIds.has(tag.id)}
                        onChange={() => toggleSelect(tag.id)}
                        className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                      />
                    </td>
                    <td className="px-3 py-3">
                      <span
                        className="text-sm font-medium text-text cursor-pointer hover:text-primary transition-colors"
                        onClick={() => {
                          setEditingTag(tag);
                          setModalOpen(true);
                        }}
                      >
                        {tag.name}
                      </span>
                    </td>
                    <td className="px-3 py-3 font-mono text-xs text-text-muted">{tag.slug}</td>
                    <td className="px-3 py-3 text-xs text-text-muted">
                      {tag.tenant_slug || (tag.tenant_id ? `T${tag.tenant_id}` : '平台')}
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex items-center gap-2">
                        <button
                          onClick={() => {
                            setEditingTag(tag);
                            setModalOpen(true);
                          }}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-primary hover:bg-bg-secondary rounded transition-colors"
                        >
                          <Pencil size={13} />
                          编辑
                        </button>
                        <button
                          onClick={() => handleDelete(tag)}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-red-500 hover:bg-red-50 rounded transition-colors"
                        >
                          <Trash2 size={13} />
                          删除
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
      </div>

      <TagModal
        open={modalOpen}
        tag={editingTag}
        onClose={() => {
          setModalOpen(false);
          setEditingTag(null);
        }}
        onSave={handleSave}
      />
    </div>
  );
}
