'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import type { Category, ApiResponse } from '@/types';
import {
  Plus,
  X,
  Pencil,
  Trash2,
  FolderTree,
  ChevronRight,
  ChevronDown,
} from 'lucide-react';

function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[\s_]+/g, '-')
    .replace(/[^\w\u4e00-\u9fff-]/g, '')
    .replace(/--+/g, '-')
    .replace(/^-+|-+$/g, '');
}

interface CategoryFormData {
  name: string;
  slug: string;
  parent_id?: number;
}

function CategoryModal({
  open,
  category,
  allCategories,
  onClose,
  onSave,
}: {
  open: boolean;
  category: Category | null;
  allCategories: Category[];
  onClose: () => void;
  onSave: (data: CategoryFormData, id?: number) => Promise<void>;
}) {
  const [form, setForm] = useState<CategoryFormData>({ name: '', slug: '' });
  const [saving, setSaving] = useState(false);
  const [autoSlug, setAutoSlug] = useState(true);

  useEffect(() => {
    if (category) {
      setForm({ name: category.name, slug: category.slug, parent_id: category.parent_id });
      setAutoSlug(false);
    } else {
      setForm({ name: '', slug: '' });
      setAutoSlug(true);
    }
  }, [category, open]);

  if (!open) return null;

  const handleNameChange = (name: string) => {
    setForm((prev) => ({
      ...prev,
      name,
      slug: autoSlug ? slugify(name) : prev.slug,
    }));
  };

  const flatCategories = flattenCategories(allCategories).filter(
    (c) => !category || c.id !== category.id
  );

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await onSave(form, category?.id);
      onClose();
    } catch (err) {
      console.error('Failed to save category:', err);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50">
      <div className="bg-white rounded-xl shadow-xl w-full max-w-md mx-4">
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <h2 className="text-lg font-semibold text-text">
            {category ? '编辑分类' : '新建分类'}
          </h2>
          <button onClick={onClose} className="p-1 rounded hover:bg-bg-secondary transition-colors">
            <X size={18} className="text-text-muted" />
          </button>
        </div>
        <form onSubmit={handleSubmit} className="p-6 space-y-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">分类名称</label>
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
          <div>
            <label className="block text-sm font-medium text-text mb-1">父分类</label>
            <select
              value={form.parent_id || ''}
              onChange={(e) =>
                setForm({ ...form, parent_id: e.target.value ? Number(e.target.value) : undefined })
              }
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
            >
              <option value="">无（顶级分类）</option>
              {flatCategories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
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

function flattenCategories(categories: Category[]): Category[] {
  const result: Category[] = [];
  function walk(cats: Category[]) {
    for (const cat of cats) {
      result.push(cat);
      if (cat.children?.length) walk(cat.children);
    }
  }
  walk(categories);
  return result;
}

function CategoryRow({
  category,
  depth,
  onEdit,
  onDelete,
  expandedIds,
  toggleExpand,
  selectedIds,
  toggleSelect,
}: {
  category: Category;
  depth: number;
  onEdit: (cat: Category) => void;
  onDelete: (cat: Category) => void;
  expandedIds: Set<number>;
  toggleExpand: (id: number) => void;
  selectedIds: Set<number>;
  toggleSelect: (id: number) => void;
}) {
  const hasChildren = category.children && category.children.length > 0;
  const isExpanded = expandedIds.has(category.id);
  const isSelected = selectedIds.has(category.id);

  return (
    <>
      <div
        className={`flex items-center px-5 py-3 border-b border-border-light hover:bg-bg-secondary transition-colors ${
          isSelected ? 'bg-primary/5' : ''
        }`}
      >
        {/* Checkbox */}
        <div className="w-10 flex-shrink-0">
          <input
            type="checkbox"
            checked={isSelected}
            onChange={() => toggleSelect(category.id)}
            className="w-4 h-4 rounded border-border-light text-primary accent-primary"
          />
        </div>

        <div className="flex items-center gap-1 flex-1 min-w-0" style={{ paddingLeft: `${depth * 20}px` }}>
          {hasChildren ? (
            <button
              onClick={() => toggleExpand(category.id)}
              className="p-0.5 rounded hover:bg-bg-tertiary transition-colors shrink-0"
            >
              {isExpanded ? (
                <ChevronDown size={16} className="text-text-muted" />
              ) : (
                <ChevronRight size={16} className="text-text-muted" />
              )}
            </button>
          ) : (
            <span className="w-5 shrink-0" />
          )}
          <span className="text-sm font-medium text-text truncate">{category.name}</span>
          <span className="text-xs text-text-muted font-mono ml-2 hidden sm:inline truncate">{category.slug}</span>
        </div>
        <div className="hidden sm:block w-32 text-xs text-text-muted truncate">
          {category.tenant_slug || (category.tenant_id ? `T${category.tenant_id}` : '平台')}
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <button
            onClick={() => onEdit(category)}
            className="p-1.5 text-primary hover:bg-primary/10 rounded-lg transition-colors"
            title="编辑"
          >
            <Pencil size={14} />
          </button>
          <button
            onClick={() => onDelete(category)}
            className="p-1.5 text-red-500 hover:bg-red-50 rounded-lg transition-colors"
            title="删除"
          >
            <Trash2 size={14} />
          </button>
        </div>
      </div>
      {hasChildren && isExpanded &&
        category.children!.map((child) => (
          <CategoryRow
            key={child.id}
            category={child}
            depth={depth + 1}
            onEdit={onEdit}
            onDelete={onDelete}
            expandedIds={expandedIds}
            toggleExpand={toggleExpand}
            selectedIds={selectedIds}
            toggleSelect={toggleSelect}
          />
        ))}
    </>
  );
}

export default function CategoriesPage() {
  const [categories, setCategories] = useState<Category[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingCategory, setEditingCategory] = useState<Category | null>(null);
  const [expandedIds, setExpandedIds] = useState<Set<number>>(new Set());

  // Bulk select
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [batchMessage, setBatchMessage] = useState('');
  const [batchWorking, setBatchWorking] = useState(false);

  const fetchCategories = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminGetCategories()) as ApiResponse<Category[]>;
      setCategories(res.data || []);
      // Auto-expand all by default
      const allIds = new Set<number>();
      function collectIds(cats: Category[]) {
        for (const cat of cats) {
          if (cat.children?.length) {
            allIds.add(cat.id);
            collectIds(cat.children);
          }
        }
      }
      collectIds(res.data || []);
      setExpandedIds(allIds);
    } catch (err) {
      console.error('Failed to load categories:', err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchCategories();
  }, [fetchCategories]);

  const toggleExpand = (id: number) => {
    setExpandedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelect = (id: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelectAll = () => {
    const allFlat = flattenCategories(categories);
    if (selectedIds.size === allFlat.length && allFlat.length > 0) {
      setSelectedIds(new Set());
    } else {
      setSelectedIds(new Set(allFlat.map((c) => c.id)));
    }
  };

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    if (
      !window.confirm(
        `确定要批量删除 ${selectedIds.size} 个分类吗？批量删除将同时删除选中分类，子分类将变为顶级分类。`
      )
    )
      return;
    setBatchWorking(true);
    setBatchMessage('');
    let success = 0;
    let failed = 0;
    for (const id of Array.from(selectedIds)) {
      try {
        await api.adminDeleteCategory(id);
        success++;
      } catch {
        failed++;
      }
    }
    setBatchMessage(`批量删除完成：成功 ${success}，失败 ${failed}`);
    setBatchWorking(false);
    setSelectedIds(new Set());
    fetchCategories();
  };

  const handleSave = async (data: CategoryFormData, id?: number) => {
    if (id) {
      await api.adminUpdateCategory(id, { name: data.name, slug: data.slug });
    } else {
      await api.adminCreateCategory(data);
    }
    fetchCategories();
  };

  const handleDelete = async (category: Category) => {
    if (category.children && category.children.length > 0) {
      if (!window.confirm(`分类「${category.name}」下有子分类，删除后子分类也会被删除。确定要删除吗？`)) return;
    } else {
      if (!window.confirm(`确定要删除分类「${category.name}」吗？`)) return;
    }
    try {
      await api.adminDeleteCategory(category.id);
      fetchCategories();
    } catch (err) {
      console.error('Failed to delete category:', err);
    }
  };

  const openEdit = (category: Category) => {
    setEditingCategory(category);
    setModalOpen(true);
  };

  const openCreate = () => {
    setEditingCategory(null);
    setModalOpen(true);
  };

  const allFlat = flattenCategories(categories);
  const allSelected = allFlat.length > 0 && selectedIds.size === allFlat.length;

  return (
    <div className="max-w-4xl">
      <div className="flex items-center justify-between flex-wrap gap-3 mb-6">
        <h1 className="text-2xl font-bold text-text">分类管理</h1>
        <button
          onClick={openCreate}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors"
        >
          <Plus size={16} />
          新建分类
        </button>
      </div>

      {/* Batch message */}
      {batchMessage && (
        <div className="mb-4 rounded-lg border border-border bg-white px-4 py-2 text-sm text-text-secondary">
          {batchMessage}
        </div>
      )}

      {/* Batch toolbar */}
      {!loading && categories.length > 0 && selectedIds.size > 0 && (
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

      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="px-5 py-3 border-b border-border bg-bg-secondary flex items-center">
          {/* Select-all checkbox in header */}
          <div className="w-10 flex-shrink-0">
            {!loading && allFlat.length > 0 && (
              <input
                type="checkbox"
                checked={allSelected}
                onChange={toggleSelectAll}
                className="w-4 h-4 rounded border-border-light text-primary accent-primary"
              />
            )}
          </div>
          <span className="flex-1 text-sm font-medium text-text-secondary">名称</span>
          <span className="hidden sm:block w-32 text-sm font-medium text-text-secondary">租户</span>
          <span className="text-sm font-medium text-text-secondary w-16 text-right">操作</span>
        </div>

        {loading ? (
          [...Array(5)].map((_, i) => (
            <div key={i} className="px-5 py-3 border-b border-border-light animate-pulse flex items-center">
              <div className="h-4 w-40 bg-bg-tertiary rounded" />
            </div>
          ))
        ) : categories.length === 0 ? (
          <div className="py-12 text-center">
            <FolderTree size={36} className="mx-auto text-text-muted mb-2" />
            <p className="text-text-muted text-sm">暂无分类</p>
          </div>
        ) : (
          categories.map((category) => (
            <CategoryRow
              key={category.id}
              category={category}
              depth={0}
              onEdit={openEdit}
              onDelete={handleDelete}
              expandedIds={expandedIds}
              toggleExpand={toggleExpand}
              selectedIds={selectedIds}
              toggleSelect={toggleSelect}
            />
          ))
        )}
      </div>

      <CategoryModal
        open={modalOpen}
        category={editingCategory}
        allCategories={categories}
        onClose={() => {
          setModalOpen(false);
          setEditingCategory(null);
        }}
        onSave={handleSave}
      />
    </div>
  );
}
