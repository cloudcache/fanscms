'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Category, Tag, ApiResponse } from '@/types';
import { ArrowLeft, Save } from 'lucide-react';

function CategoryCheckboxTree({
  categories,
  selected,
  onChange,
  depth = 0,
}: {
  categories: Category[];
  selected: number[];
  onChange: (ids: number[]) => void;
  depth?: number;
}) {
  const toggle = (id: number) => {
    if (selected.includes(id)) {
      onChange(selected.filter((s) => s !== id));
    } else {
      onChange([...selected, id]);
    }
  };

  return (
    <div className={depth > 0 ? 'ml-5' : ''}>
      {categories.map((cat) => (
        <div key={cat.id}>
          <label className="flex items-center gap-2 py-1 cursor-pointer text-sm text-text hover:text-primary transition-colors">
            <input
              type="checkbox"
              checked={selected.includes(cat.id)}
              onChange={() => toggle(cat.id)}
              className="rounded border-border text-primary focus:ring-primary"
            />
            {cat.name}
          </label>
          {cat.children && cat.children.length > 0 && (
            <CategoryCheckboxTree
              categories={cat.children}
              selected={selected}
              onChange={onChange}
              depth={depth + 1}
            />
          )}
        </div>
      ))}
    </div>
  );
}

export default function NewContentPage() {
  const router = useRouter();
  const [title, setTitle] = useState('');
  const [type, setType] = useState('article');
  const [excerpt, setExcerpt] = useState('');
  const [coverImageUrl, setCoverImageUrl] = useState('');
  const [visibility, setVisibility] = useState('public');
  const [language, setLanguage] = useState('zh-CN');
  const [layout, setLayout] = useState('');
  const [themeLayouts, setThemeLayouts] = useState<string[]>([]);
  const [categoryIds, setCategoryIds] = useState<number[]>([]);
  const [tagIds, setTagIds] = useState<number[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    api.getCategories()
      .then((res) => {
        const data = res as ApiResponse<Category[]>;
        setCategories(data.data || []);
      })
      .catch(() => {});
    api.getTags()
      .then((res) => {
        const data = res as ApiResponse<Tag[]>;
        setTags(data.data || []);
      })
      .catch(() => {});
    api.creatorGetThemeLayouts()
      .then((res) => setThemeLayouts((res as ApiResponse<string[]>).data || []))
      .catch(() => {});
  }, []);

  const toggleTag = (id: number) => {
    setTagIds((prev) =>
      prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id]
    );
  };

  const handleSave = async () => {
    if (!title.trim()) {
      setError('请输入标题');
      return;
    }
    setSaving(true);
    setError('');
    try {
      const res = (await api.adminCreateContent({
        title: title.trim(),
        type,
        excerpt: excerpt.trim() || undefined,
        cover_image_url: coverImageUrl.trim() || undefined,
        visibility,
        language,
        layout: layout || undefined,
        category_ids: categoryIds.length > 0 ? categoryIds : undefined,
        tag_ids: tagIds.length > 0 ? tagIds : undefined,
      })) as ApiResponse<{ id: string }>;
      const newId = res.data?.id;
      if (newId) {
        router.push(`/admin/contents/${newId}/edit`);
      } else {
        router.push('/admin/contents');
      }
    } catch (err: any) {
      setError(err.message || '保存失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="max-w-3xl">
      {/* Header */}
      <div className="flex items-center gap-4 mb-6">
        <Link
          href="/admin/contents"
          className="inline-flex items-center gap-1 text-sm text-text-secondary hover:text-text transition-colors"
        >
          <ArrowLeft size={16} />
          返回列表
        </Link>
        <h1 className="text-2xl font-bold text-text">新建内容</h1>
      </div>

      {error && (
        <div className="mb-4 px-4 py-3 rounded-lg bg-red-50 text-red-600 text-sm border border-red-200">
          {error}
        </div>
      )}

      <div className="bg-white rounded-xl border border-border p-6 space-y-5">
        {/* Title */}
        <div>
          <label className="block text-sm font-medium text-text mb-1.5">标题</label>
          <input
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="输入内容标题..."
            className="w-full h-12 px-4 rounded-lg border border-border bg-white text-lg text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
          />
        </div>

        {/* Type & Visibility & Language */}
        <div className="grid grid-cols-3 gap-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1.5">类型</label>
            <select
              value={type}
              onChange={(e) => setType(e.target.value)}
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
            >
              <option value="article">文章</option>
              <option value="page">页面</option>
            </select>
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1.5">可见性</label>
            <select
              value={visibility}
              onChange={(e) => setVisibility(e.target.value)}
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
            >
              <option value="public">公开</option>
              <option value="login_required">需登录</option>
              <option value="subscription_required">需订阅</option>
              <option value="hidden">隐藏</option>
            </select>
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1.5">语言</label>
            <select
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
            >
              <option value="zh-CN">中文</option>
              <option value="en">English</option>
            </select>
          </div>
        </div>

        {/* Layout */}
        <div>
          <label className="block text-sm font-medium text-text mb-1.5">
            布局模板
            <span className="ml-1 text-text-muted font-normal text-xs">(layout)</span>
          </label>
          <input
            type="text"
            list="admin-new-theme-layouts"
            value={layout}
            onChange={(e) => setLayout(e.target.value)}
            placeholder="留空使用默认布局"
            className="w-full h-9 px-4 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
          />
          {themeLayouts.length > 0 && (
            <datalist id="admin-new-theme-layouts">
              {themeLayouts.map((l) => (
                <option key={l} value={l} />
              ))}
            </datalist>
          )}
          {layout && (
            <p className="mt-1 text-xs text-text-muted">
              对应主题中的 <code className="px-1 py-0.5 rounded bg-bg-secondary">{layout}.html</code>
            </p>
          )}
        </div>

        {/* Excerpt */}
        <div>
          <label className="block text-sm font-medium text-text mb-1.5">摘要</label>
          <textarea
            value={excerpt}
            onChange={(e) => setExcerpt(e.target.value)}
            placeholder="输入内容摘要（可选）"
            rows={3}
            className="w-full px-4 py-3 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary resize-none transition-colors"
          />
        </div>

        {/* Cover Image URL */}
        <div>
          <label className="block text-sm font-medium text-text mb-1.5">封面图片 URL</label>
          <input
            type="text"
            value={coverImageUrl}
            onChange={(e) => setCoverImageUrl(e.target.value)}
            placeholder="https://example.com/image.jpg"
            className="w-full h-9 px-4 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
          />
        </div>

        {/* Categories */}
        <div>
          <label className="block text-sm font-medium text-text mb-1.5">分类</label>
          <div className="border border-border rounded-lg p-3 max-h-48 overflow-y-auto">
            {categories.length === 0 ? (
              <p className="text-sm text-text-muted">暂无分类</p>
            ) : (
              <CategoryCheckboxTree
                categories={categories}
                selected={categoryIds}
                onChange={setCategoryIds}
              />
            )}
          </div>
        </div>

        {/* Tags */}
        <div>
          <label className="block text-sm font-medium text-text mb-1.5">标签</label>
          <div className="flex flex-wrap gap-2">
            {tags.length === 0 ? (
              <p className="text-sm text-text-muted">暂无标签</p>
            ) : (
              tags.map((tag) => (
                <button
                  key={tag.id}
                  onClick={() => toggleTag(tag.id)}
                  className={`px-3 py-1 rounded-full text-xs font-medium border transition-colors ${
                    tagIds.includes(tag.id)
                      ? 'bg-primary text-white border-primary'
                      : 'bg-white text-text-secondary border-border hover:border-primary hover:text-primary'
                  }`}
                >
                  {tag.name}
                </button>
              ))
            )}
          </div>
        </div>

        {/* Save */}
        <div className="pt-2">
          <button
            onClick={handleSave}
            disabled={saving}
            className="inline-flex items-center gap-2 px-5 py-2.5 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover disabled:opacity-50 transition-colors"
          >
            <Save size={16} />
            {saving ? '保存中...' : '保存草稿'}
          </button>
        </div>
      </div>
    </div>
  );
}
