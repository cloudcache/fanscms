'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Category, Tag, ApiResponse } from '@/types';
import {
  Loader2,
  Plus,
  Pencil,
  Trash2,
  X,
  Check,
  FolderTree,
  Tags,
  ChevronRight,
  Eye,
  EyeOff,
} from 'lucide-react';

// ── helpers ──────────────────────────────────────────────────────────

function flattenCategories(cats: Category[], depth = 0): { cat: Category; depth: number }[] {
  const result: { cat: Category; depth: number }[] = [];
  for (const c of cats) {
    result.push({ cat: c, depth });
    if (c.children?.length) {
      result.push(...flattenCategories(c.children, depth + 1));
    }
  }
  return result;
}

// ── main page ───────────────────────────────────────────────────────

export default function TaxonomyPage() {
  const [tab, setTab] = useState<'categories' | 'tags'>('categories');

  return (
    <div className="max-w-3xl">
      <h1 className="text-2xl font-bold text-text mb-2">分类与标签</h1>
      <p className="text-sm text-text-muted mb-6">管理内容的分类目录和标签，用于组织和筛选文章。</p>

      {/* Tab switcher */}
      <div className="flex items-center gap-1 mb-6 border-b border-border">
        <button
          onClick={() => setTab('categories')}
          className={`flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 -mb-px transition-colors ${
            tab === 'categories'
              ? 'border-primary text-primary'
              : 'border-transparent text-text-secondary hover:text-text'
          }`}
        >
          <FolderTree size={16} />
          分类
        </button>
        <button
          onClick={() => setTab('tags')}
          className={`flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 -mb-px transition-colors ${
            tab === 'tags'
              ? 'border-primary text-primary'
              : 'border-transparent text-text-secondary hover:text-text'
          }`}
        >
          <Tags size={16} />
          标签
        </button>
      </div>

      {tab === 'categories' ? <CategoriesPanel /> : <TagsPanel />}
    </div>
  );
}

// ══════════════════════════ Categories Panel ══════════════════════════

function CategoriesPanel() {
  const [categories, setCategories] = useState<Category[]>([]);
  const [loading, setLoading] = useState(true);
  const [message, setMessage] = useState('');

  // Form
  const [editing, setEditing] = useState<Category | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [parentId, setParentId] = useState<number | undefined>(undefined);
  const [description, setDescription] = useState('');
  const [sortOrder, setSortOrder] = useState(0);
  const [showInMenu, setShowInMenu] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => { load(); }, []);

  async function load() {
    try {
      const res = (await api.creatorGetCategories()) as ApiResponse<Category[]>;
      setCategories(res.data || []);
    } catch {
      setMessage('加载分类失败');
    } finally {
      setLoading(false);
    }
  }

  function openCreate(pid?: number) {
    setEditing(null);
    setName('');
    setSlug('');
    setParentId(pid);
    setDescription('');
    setSortOrder(0);
    setShowInMenu(true);
    setShowForm(true);
    setMessage('');
  }

  function openEdit(cat: Category) {
    setEditing(cat);
    setName(cat.name);
    setSlug(cat.slug);
    setParentId(cat.parent_id ?? undefined);
    setDescription(cat.description ?? '');
    setSortOrder(cat.sort_order);
    setShowInMenu(cat.show_in_menu ?? true);
    setShowForm(true);
    setMessage('');
  }

  async function handleSave() {
    if (!name.trim()) { setMessage('名称不能为空'); return; }
    setSaving(true);
    try {
      const data = {
        name: name.trim(),
        slug: slug.trim() || undefined,
        parent_id: parentId || undefined,
        description: description.trim() || undefined,
        sort_order: sortOrder,
        show_in_menu: showInMenu,
      };
      if (editing) {
        await api.creatorUpdateCategory(editing.id, data);
      } else {
        await api.creatorCreateCategory(data);
      }
      setShowForm(false);
      await load();
      setMessage(editing ? '分类已更新' : '分类已创建');
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  }

  async function handleToggleMenu(cat: Category) {
    const newValue = !(cat.show_in_menu ?? true);
    try {
      await api.creatorUpdateCategory(cat.id, {
        name: cat.name,
        slug: cat.slug,
        parent_id: cat.parent_id ?? undefined,
        description: cat.description ?? '',
        sort_order: cat.sort_order,
        show_in_menu: newValue,
      });
      await load();
      setMessage(newValue ? '已显示在菜单中' : '已从菜单隐藏');
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '操作失败');
    }
  }

  async function handleDelete(id: number) {
    if (!confirm('确定要删除这个分类吗？')) return;
    try {
      await api.creatorDeleteCategory(id);
      await load();
      setMessage('分类已删除');
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '删除失败');
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-40">
        <Loader2 className="w-5 h-5 animate-spin text-text-muted" />
      </div>
    );
  }

  const flat = flattenCategories(categories);

  return (
    <div>
      {message && (
        <div className={`mb-4 px-4 py-2 rounded-lg text-sm ${
          message.includes('失败') || message.includes('不能') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
        }`}>
          {message}
        </div>
      )}

      <div className="flex items-center justify-between mb-4">
        <span className="text-sm text-text-muted">{flat.length} 个分类</span>
        <button
          onClick={() => openCreate()}
          className="inline-flex items-center gap-1 px-3 py-1.5 bg-primary text-white rounded-lg text-xs font-medium hover:bg-primary/90"
        >
          <Plus size={14} />
          新建分类
        </button>
      </div>

      {/* Category list */}
      <div className="bg-white rounded-xl border border-border divide-y divide-border">
        {flat.length === 0 ? (
          <div className="py-12 text-center text-text-muted text-sm">暂无分类，点击上方按钮创建</div>
        ) : (
          flat.map(({ cat, depth }) => (
            <div key={cat.id} className="flex items-center justify-between px-4 py-3 hover:bg-bg-secondary/30 transition-colors">
              <div className="flex items-center gap-2" style={{ paddingLeft: `${depth * 24}px` }}>
                {depth > 0 && <ChevronRight size={12} className="text-text-muted" />}
                <span className="text-sm font-medium text-text">{cat.name}</span>
                <span className="text-xs text-text-muted">/{cat.slug}</span>
              </div>
              <div className="flex items-center gap-1">
                <button
                  onClick={() => handleToggleMenu(cat)}
                  className={`p-1.5 rounded transition-colors ${
                    (cat.show_in_menu ?? true)
                      ? 'text-primary hover:text-primary/70'
                      : 'text-text-muted/40 hover:text-text-muted'
                  }`}
                  title={(cat.show_in_menu ?? true) ? '点击从菜单隐藏' : '点击显示在菜单中'}
                >
                  {(cat.show_in_menu ?? true) ? <Eye size={14} /> : <EyeOff size={14} />}
                </button>
                <button
                  onClick={() => openCreate(cat.id)}
                  className="p-1.5 text-text-muted hover:text-primary rounded transition-colors"
                  title="添加子分类"
                >
                  <Plus size={14} />
                </button>
                <button
                  onClick={() => openEdit(cat)}
                  className="p-1.5 text-text-muted hover:text-primary rounded transition-colors"
                  title="编辑"
                >
                  <Pencil size={14} />
                </button>
                <button
                  onClick={() => handleDelete(cat.id)}
                  className="p-1.5 text-text-muted hover:text-red-600 rounded transition-colors"
                  title="删除"
                >
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          ))
        )}
      </div>

      {/* Form modal */}
      {showForm && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={() => setShowForm(false)}>
          <div className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4" onClick={(e) => e.stopPropagation()}>
            <div className="px-5 py-4 border-b border-border flex items-center justify-between">
              <h3 className="text-sm font-semibold text-text">{editing ? '编辑分类' : '新建分类'}</h3>
              <button onClick={() => setShowForm(false)} className="text-text-muted hover:text-text"><X size={16} /></button>
            </div>
            <div className="px-5 py-4 space-y-4">
              <div>
                <label className="block text-xs font-medium text-text mb-1">名称</label>
                <input type="text" value={name} onChange={(e) => setName(e.target.value)}
                  className="w-full h-9 px-3 rounded-lg border border-border text-sm focus:outline-none focus:border-primary" placeholder="分类名称" />
              </div>
              <div>
                <label className="block text-xs font-medium text-text mb-1">标识 (Slug)</label>
                <input type="text" value={slug} onChange={(e) => setSlug(e.target.value)}
                  className="w-full h-9 px-3 rounded-lg border border-border text-sm focus:outline-none focus:border-primary" placeholder="自动生成" />
              </div>
              <div>
                <label className="block text-xs font-medium text-text mb-1">描述</label>
                <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={2}
                  className="w-full px-3 py-2 rounded-lg border border-border text-sm focus:outline-none focus:border-primary resize-none" placeholder="可选" />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-text mb-1">父分类</label>
                  <select value={parentId ?? ''} onChange={(e) => setParentId(e.target.value ? Number(e.target.value) : undefined)}
                    className="w-full h-9 px-3 rounded-lg border border-border text-sm focus:outline-none focus:border-primary">
                    <option value="">无（顶级分类）</option>
                    {flattenCategories(categories).map(({ cat, depth }) => (
                      <option key={cat.id} value={cat.id} disabled={cat.id === editing?.id}>
                        {'─'.repeat(depth)} {cat.name}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-medium text-text mb-1">排序</label>
                  <input type="number" value={sortOrder} onChange={(e) => setSortOrder(parseInt(e.target.value) || 0)}
                    className="w-full h-9 px-3 rounded-lg border border-border text-sm focus:outline-none focus:border-primary" />
                </div>
              </div>
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={showInMenu}
                  onChange={(e) => setShowInMenu(e.target.checked)}
                  className="w-4 h-4 rounded border-border text-primary focus:ring-primary"
                />
                <span className="text-xs font-medium text-text">显示在导航菜单</span>
                <span className="text-xs text-text-muted">（关闭后分类仍然存在，仅不显示在站点菜单中）</span>
              </label>
            </div>
            <div className="px-5 py-3 border-t border-border flex justify-end gap-2">
              <button onClick={() => setShowForm(false)}
                className="px-3 py-1.5 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary">取消</button>
              <button onClick={handleSave} disabled={saving}
                className="inline-flex items-center gap-1 px-3 py-1.5 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50">
                {saving ? <Loader2 size={14} className="animate-spin" /> : <Check size={14} />}
                {editing ? '保存' : '创建'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

// ══════════════════════════ Tags Panel ══════════════════════════

function TagsPanel() {
  const [tags, setTags] = useState<Tag[]>([]);
  const [loading, setLoading] = useState(true);
  const [message, setMessage] = useState('');

  // Inline form
  const [newName, setNewName] = useState('');
  const [adding, setAdding] = useState(false);

  // Edit
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState('');

  useEffect(() => { load(); }, []);

  async function load() {
    try {
      const res = (await api.creatorGetTags()) as ApiResponse<Tag[]>;
      setTags(res.data || []);
    } catch {
      setMessage('加载标签失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleAdd() {
    if (!newName.trim()) return;
    setAdding(true);
    try {
      await api.creatorCreateTag({ name: newName.trim() });
      setNewName('');
      await load();
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '创建失败');
    } finally {
      setAdding(false);
    }
  }

  async function handleUpdate(id: number) {
    if (!editName.trim()) return;
    try {
      await api.creatorUpdateTag(id, { name: editName.trim() });
      setEditingId(null);
      await load();
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '更新失败');
    }
  }

  async function handleDelete(id: number) {
    if (!confirm('确定要删除这个标签吗？')) return;
    try {
      await api.creatorDeleteTag(id);
      await load();
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '删除失败');
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-40">
        <Loader2 className="w-5 h-5 animate-spin text-text-muted" />
      </div>
    );
  }

  return (
    <div>
      {message && (
        <div className={`mb-4 px-4 py-2 rounded-lg text-sm ${
          message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
        }`}>
          {message}
        </div>
      )}

      {/* Add new tag */}
      <div className="flex items-center gap-2 mb-5">
        <input
          type="text"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && handleAdd()}
          placeholder="输入新标签名称..."
          className="flex-1 h-9 px-3 rounded-lg border border-border text-sm focus:outline-none focus:border-primary"
        />
        <button
          onClick={handleAdd}
          disabled={adding || !newName.trim()}
          className="inline-flex items-center gap-1 px-4 py-2 bg-primary text-white rounded-lg text-xs font-medium hover:bg-primary/90 disabled:opacity-50"
        >
          {adding ? <Loader2 size={14} className="animate-spin" /> : <Plus size={14} />}
          添加
        </button>
      </div>

      {/* Tags grid */}
      <div className="flex flex-wrap gap-2">
        {tags.length === 0 ? (
          <p className="text-sm text-text-muted py-8 text-center w-full">暂无标签</p>
        ) : (
          tags.map((tag) => (
            <div key={tag.id} className="group flex items-center gap-1 px-3 py-1.5 bg-white border border-border rounded-full text-sm hover:border-primary/50 transition-colors">
              {editingId === tag.id ? (
                <>
                  <input
                    type="text"
                    value={editName}
                    onChange={(e) => setEditName(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') handleUpdate(tag.id);
                      if (e.key === 'Escape') setEditingId(null);
                    }}
                    autoFocus
                    className="w-24 text-sm border-0 bg-transparent focus:outline-none"
                  />
                  <button onClick={() => handleUpdate(tag.id)} className="text-green-600 hover:text-green-700"><Check size={14} /></button>
                  <button onClick={() => setEditingId(null)} className="text-text-muted hover:text-text"><X size={14} /></button>
                </>
              ) : (
                <>
                  <span className="text-text">{tag.name}</span>
                  <button
                    onClick={() => { setEditingId(tag.id); setEditName(tag.name); }}
                    className="opacity-0 group-hover:opacity-100 text-text-muted hover:text-primary transition-opacity ml-1"
                  >
                    <Pencil size={12} />
                  </button>
                  <button
                    onClick={() => handleDelete(tag.id)}
                    className="opacity-0 group-hover:opacity-100 text-text-muted hover:text-red-600 transition-opacity"
                  >
                    <Trash2 size={12} />
                  </button>
                </>
              )}
            </div>
          ))
        )}
      </div>
    </div>
  );
}
