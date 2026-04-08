'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import type { SiteConfig, ApiResponse } from '@/types';
import {
  Save,
  Loader2,
  Settings,
  AlertTriangle,
  Check,
  X,
} from 'lucide-react';

/* ── Config category definitions ── */
const CONFIG_GROUPS: { prefix: string; label: string; description: string }[] = [
  { prefix: 'platform.', label: '平台全局设置', description: '控制主站（平台侧）的内容发布、评论、注册等行为' },
  { prefix: 'creator.', label: '创作者站点默认', description: '当创作者站点选择"继承"时，使用此处的默认值' },
];

const BOOL_LABELS: Record<string, { on: string; off: string }> = {
  'platform.content_moderation': { on: '发布需审核', off: '直接发布（无需审核）' },
  'platform.comment_moderation': { on: '评论需审核', off: '直接评论（无需审核）' },
  'platform.registration_enabled': { on: '允许注册', off: '关闭注册' },
  'creator.content_moderation_default': { on: '默认需审核', off: '默认直接发布' },
  'creator.comment_moderation_default': { on: '默认需审核', off: '默认直接评论' },
};

const FRIENDLY_NAMES: Record<string, string> = {
  'platform.content_moderation': '内容发布审核',
  'platform.comment_moderation': '评论审核',
  'platform.registration_enabled': '开放注册',
  'creator.content_moderation_default': '内容发布审核（默认）',
  'creator.comment_moderation_default': '评论审核（默认）',
};

const TYPE_BADGES: Record<string, string> = {
  string: 'bg-blue-100 text-blue-700',
  int: 'bg-purple-100 text-purple-700',
  bool: 'bg-emerald-100 text-emerald-700',
  json: 'bg-orange-100 text-orange-700',
};

/* ── Single config row ── */
function ConfigRow({
  config,
  onSave,
}: {
  config: SiteConfig;
  onSave: (key: string, value: string) => Promise<void>;
}) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(config.config_value);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<'success' | 'error' | null>(null);

  useEffect(() => {
    setValue(config.config_value);
  }, [config.config_value]);

  useEffect(() => {
    if (feedback) {
      const timer = setTimeout(() => setFeedback(null), 2000);
      return () => clearTimeout(timer);
    }
  }, [feedback]);

  const handleSave = async () => {
    setSaving(true);
    try {
      await onSave(config.config_key, value);
      setEditing(false);
      setFeedback('success');
    } catch {
      setFeedback('error');
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async () => {
    const newValue = config.config_value === 'true' ? 'false' : 'true';
    setSaving(true);
    try {
      await onSave(config.config_key, newValue);
      setFeedback('success');
    } catch {
      setFeedback('error');
    } finally {
      setSaving(false);
    }
  };

  const friendlyName = FRIENDLY_NAMES[config.config_key] || config.config_key;
  const boolLabel = BOOL_LABELS[config.config_key];

  const renderEditor = () => {
    if (config.value_type === 'bool') {
      const isOn = config.config_value === 'true';
      return (
        <div className="flex items-center gap-3">
          <button
            onClick={handleToggle}
            disabled={saving}
            className={`relative inline-flex h-6 w-11 items-center rounded-full transition-colors duration-200 focus:outline-none focus:ring-2 focus:ring-primary/30 disabled:opacity-50 ${
              isOn ? 'bg-primary' : 'bg-gray-300'
            }`}
          >
            <span
              className={`inline-block h-4 w-4 transform rounded-full bg-white shadow transition-transform duration-200 ${
                isOn ? 'translate-x-6' : 'translate-x-1'
              }`}
            />
          </button>
          <span className="text-sm text-text-secondary">
            {boolLabel ? (isOn ? boolLabel.on : boolLabel.off) : (isOn ? '开启' : '关闭')}
          </span>
          {saving && <Loader2 size={14} className="animate-spin text-text-muted" />}
          {feedback === 'success' && <Check size={14} className="text-green-600" />}
          {feedback === 'error' && (
            <span className="text-xs text-red-600 flex items-center gap-1">
              <X size={14} /> 保存失败
            </span>
          )}
        </div>
      );
    }

    if (!editing) {
      return (
        <div className="flex items-center gap-2">
          <div
            onClick={() => setEditing(true)}
            className="cursor-pointer px-3 py-2 rounded-lg border border-border-light hover:border-border hover:bg-bg-secondary transition-colors min-h-[40px] flex items-center min-w-[200px]"
          >
            <span className="text-sm text-text break-all">
              {config.value_type === 'json' ? (
                <code className="text-xs font-mono">{config.config_value}</code>
              ) : (
                config.config_value || <span className="text-text-muted italic">（空，点击编辑）</span>
              )}
            </span>
          </div>
          {feedback === 'success' && <Check size={14} className="text-green-600" />}
          {feedback === 'error' && (
            <span className="text-xs text-red-600 flex items-center gap-1">
              <X size={14} /> 保存失败
            </span>
          )}
        </div>
      );
    }

    return (
      <div className="flex items-start gap-2">
        {config.value_type === 'json' ? (
          <textarea
            autoFocus
            value={value}
            onChange={(e) => setValue(e.target.value)}
            rows={4}
            className="flex-1 px-3 py-2 rounded-lg border border-border bg-white text-sm text-text font-mono focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary resize-none"
          />
        ) : config.value_type === 'int' ? (
          <input
            type="number"
            autoFocus
            value={value}
            onChange={(e) => setValue(e.target.value)}
            className="flex-1 h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
          />
        ) : (
          <input
            type="text"
            autoFocus
            value={value}
            onChange={(e) => setValue(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') handleSave();
              if (e.key === 'Escape') { setEditing(false); setValue(config.config_value); }
            }}
            className="flex-1 h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
          />
        )}
        <button
          onClick={handleSave}
          disabled={saving || value === config.config_value}
          className="inline-flex items-center gap-1.5 h-10 px-4 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors disabled:opacity-50"
        >
          {saving ? <Loader2 size={14} className="animate-spin" /> : <Save size={14} />}
          保存
        </button>
        <button
          onClick={() => { setEditing(false); setValue(config.config_value); }}
          className="h-10 px-4 text-sm text-text-secondary rounded-lg border border-border hover:bg-bg-secondary transition-colors"
        >
          取消
        </button>
      </div>
    );
  };

  return (
    <div className="px-6 py-5 border-b border-border-light last:border-b-0 hover:bg-bg-secondary/30 transition-colors">
      <div className="flex items-center gap-2 mb-2">
        <span className="text-sm font-medium text-text">{friendlyName}</span>
        <span
          className={`inline-block px-1.5 py-0.5 rounded text-[10px] font-medium ${
            TYPE_BADGES[config.value_type] || 'bg-gray-100 text-gray-600'
          }`}
        >
          {config.value_type}
        </span>
        <code className="text-xs text-text-muted font-mono ml-auto">{config.config_key}</code>
      </div>
      <div className="mb-1">{renderEditor()}</div>
      {config.description && (
        <p className="text-xs text-text-muted mt-2">{config.description}</p>
      )}
    </div>
  );
}

/* ── Main page ── */
export default function ConfigsPage() {
  const { user } = useAuth();
  const [configs, setConfigs] = useState<SiteConfig[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const isSuperAdmin = user?.roles?.includes('super_admin');

  const fetchConfigs = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = (await api.adminGetConfigs()) as ApiResponse<SiteConfig[]>;
      setConfigs(res.data || []);
    } catch (err) {
      console.error('Failed to load configs:', err);
      setError('加载配置失败，请刷新重试');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchConfigs();
  }, [fetchConfigs]);

  const handleSave = async (key: string, value: string) => {
    await api.adminUpdateConfig(key, value);
    await fetchConfigs();
  };

  if (!isSuperAdmin) {
    return (
      <div className="max-w-5xl mx-auto">
        <h1 className="text-2xl font-bold text-text mb-6">站点配置</h1>
        <div className="bg-yellow-50 border border-yellow-200 rounded-xl p-6 flex items-start gap-3">
          <AlertTriangle size={20} className="text-yellow-600 mt-0.5 shrink-0" />
          <div>
            <p className="text-sm font-medium text-yellow-800">权限不足</p>
            <p className="text-sm text-yellow-700 mt-1">
              站点配置仅限超级管理员访问。如需修改配置，请联系超级管理员。
            </p>
          </div>
        </div>
      </div>
    );
  }

  // Group configs by prefix
  const groupedConfigs = CONFIG_GROUPS.map((group) => ({
    ...group,
    items: configs.filter((c) => c.config_key.startsWith(group.prefix)),
  }));
  const ungrouped = configs.filter(
    (c) => !CONFIG_GROUPS.some((g) => c.config_key.startsWith(g.prefix))
  );

  return (
    <div className="max-w-5xl mx-auto">
      <div className="flex items-center justify-between mb-8">
        <div>
          <h1 className="text-2xl font-bold text-text">站点配置</h1>
          <p className="text-sm text-text-muted mt-1">管理平台全局行为与创作者站点默认配置</p>
        </div>
      </div>

      {error && (
        <div className="mb-6 bg-red-50 border border-red-200 rounded-xl p-4 flex items-start gap-3">
          <AlertTriangle size={18} className="text-red-600 mt-0.5 shrink-0" />
          <p className="text-sm text-red-700">{error}</p>
        </div>
      )}

      {loading ? (
        <div className="space-y-6">
          {[1, 2].map((i) => (
            <div key={i} className="bg-white rounded-xl border border-border overflow-hidden animate-pulse">
              <div className="px-6 py-4 border-b border-border bg-bg-secondary">
                <div className="h-5 w-40 bg-bg-tertiary rounded" />
                <div className="h-3 w-64 bg-bg-tertiary rounded mt-2" />
              </div>
              {[1, 2, 3].map((j) => (
                <div key={j} className="px-6 py-5 border-b border-border-light">
                  <div className="h-4 w-48 bg-bg-tertiary rounded mb-3" />
                  <div className="h-6 w-11 bg-bg-tertiary rounded-full" />
                </div>
              ))}
            </div>
          ))}
        </div>
      ) : (
        <div className="space-y-6">
          {groupedConfigs.map((group) =>
            group.items.length > 0 ? (
              <div key={group.prefix} className="bg-white rounded-xl border border-border overflow-hidden shadow-sm">
                <div className="px-6 py-4 border-b border-border bg-bg-secondary">
                  <h2 className="text-base font-semibold text-text">{group.label}</h2>
                  <p className="text-xs text-text-muted mt-1">{group.description}</p>
                </div>
                {group.items.map((config) => (
                  <ConfigRow key={config.config_key} config={config} onSave={handleSave} />
                ))}
              </div>
            ) : null
          )}

          {ungrouped.length > 0 && (
            <div className="bg-white rounded-xl border border-border overflow-hidden shadow-sm">
              <div className="px-6 py-4 border-b border-border bg-bg-secondary">
                <h2 className="text-base font-semibold text-text">其他配置</h2>
              </div>
              {ungrouped.map((config) => (
                <ConfigRow key={config.config_key} config={config} onSave={handleSave} />
              ))}
            </div>
          )}

          {configs.length === 0 && (
            <div className="bg-white rounded-xl border border-border py-16 text-center">
              <Settings size={36} className="mx-auto text-text-muted mb-3" />
              <p className="text-text-muted text-sm">暂无配置项</p>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
