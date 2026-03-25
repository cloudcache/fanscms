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
  ToggleLeft,
  ToggleRight,
} from 'lucide-react';

const TYPE_BADGES: Record<string, string> = {
  string: 'bg-blue-100 text-blue-700',
  int: 'bg-purple-100 text-purple-700',
  bool: 'bg-green-100 text-green-700',
  json: 'bg-orange-100 text-orange-700',
};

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

  useEffect(() => {
    setValue(config.config_value);
  }, [config.config_value]);

  const handleSave = async () => {
    setSaving(true);
    try {
      await onSave(config.config_key, value);
      setEditing(false);
    } catch (err) {
      console.error('Failed to save config:', err);
    } finally {
      setSaving(false);
    }
  };

  const handleToggle = async () => {
    const newValue = config.config_value === 'true' ? 'false' : 'true';
    setSaving(true);
    try {
      await onSave(config.config_key, newValue);
    } catch (err) {
      console.error('Failed to toggle config:', err);
    } finally {
      setSaving(false);
    }
  };

  const renderEditor = () => {
    if (config.value_type === 'bool') {
      return (
        <button
          onClick={handleToggle}
          disabled={saving}
          className="flex items-center gap-2 disabled:opacity-50"
        >
          {config.config_value === 'true' ? (
            <ToggleRight size={28} className="text-primary" />
          ) : (
            <ToggleLeft size={28} className="text-text-muted" />
          )}
          <span className="text-sm text-text-secondary">
            {config.config_value === 'true' ? '开启' : '关闭'}
          </span>
          {saving && <Loader2 size={14} className="animate-spin text-text-muted" />}
        </button>
      );
    }

    if (!editing) {
      return (
        <div
          onClick={() => setEditing(true)}
          className="cursor-pointer px-3 py-1.5 rounded-lg border border-transparent hover:border-border hover:bg-bg-secondary transition-colors min-h-[36px] flex items-center"
        >
          <span className="text-sm text-text break-all">
            {config.value_type === 'json' ? (
              <code className="text-xs font-mono">{config.config_value}</code>
            ) : (
              config.config_value || <span className="text-text-muted italic">（空）</span>
            )}
          </span>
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
            className="flex-1 px-3 py-2 rounded-lg border border-border bg-white text-sm text-text font-mono focus:outline-none focus:border-primary resize-none"
          />
        ) : config.value_type === 'int' ? (
          <input
            type="number"
            autoFocus
            value={value}
            onChange={(e) => setValue(e.target.value)}
            className="flex-1 h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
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
            className="flex-1 h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
          />
        )}
        <button
          onClick={handleSave}
          disabled={saving || value === config.config_value}
          className="inline-flex items-center gap-1.5 h-9 px-3 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors disabled:opacity-50"
        >
          {saving ? (
            <Loader2 size={14} className="animate-spin" />
          ) : (
            <Save size={14} />
          )}
          保存
        </button>
        <button
          onClick={() => { setEditing(false); setValue(config.config_value); }}
          className="h-9 px-3 text-sm text-text-secondary rounded-lg border border-border hover:bg-bg-secondary transition-colors"
        >
          取消
        </button>
      </div>
    );
  };

  return (
    <div className="px-5 py-4 border-b border-border-light hover:bg-bg-secondary/50 transition-colors">
      <div className="flex items-start gap-4">
        <div className="w-48 shrink-0">
          <code className="text-sm font-mono text-text font-medium">{config.config_key}</code>
          <span
            className={`inline-block ml-2 px-1.5 py-0.5 rounded text-[10px] font-medium ${
              TYPE_BADGES[config.value_type] || 'bg-gray-100 text-gray-600'
            }`}
          >
            {config.value_type}
          </span>
        </div>
        <div className="flex-1 min-w-0">
          {renderEditor()}
          {config.description && (
            <p className="text-xs text-text-muted mt-1.5">{config.description}</p>
          )}
        </div>
      </div>
    </div>
  );
}

export default function ConfigsPage() {
  const { user } = useAuth();
  const [configs, setConfigs] = useState<SiteConfig[]>([]);
  const [loading, setLoading] = useState(true);

  const isSuperAdmin = user?.roles?.includes('super_admin');

  const fetchConfigs = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminGetConfigs()) as ApiResponse<SiteConfig[]>;
      setConfigs(res.data || []);
    } catch (err) {
      console.error('Failed to load configs:', err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchConfigs();
  }, [fetchConfigs]);

  const handleSave = async (key: string, value: string) => {
    await api.adminUpdateConfig(key, value);
    fetchConfigs();
  };

  if (!isSuperAdmin) {
    return (
      <div className="max-w-4xl">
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

  return (
    <div className="max-w-4xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">站点配置</h1>
      </div>

      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="px-5 py-3 border-b border-border bg-bg-secondary flex items-center gap-4">
          <span className="w-48 text-sm font-medium text-text-secondary">配置项</span>
          <span className="flex-1 text-sm font-medium text-text-secondary">值</span>
        </div>

        {loading ? (
          [...Array(6)].map((_, i) => (
            <div key={i} className="px-5 py-4 border-b border-border-light animate-pulse flex items-center gap-4">
              <div className="w-48 shrink-0">
                <div className="h-4 w-32 bg-bg-tertiary rounded" />
              </div>
              <div className="flex-1">
                <div className="h-4 w-48 bg-bg-tertiary rounded" />
              </div>
            </div>
          ))
        ) : configs.length === 0 ? (
          <div className="py-12 text-center">
            <Settings size={36} className="mx-auto text-text-muted mb-2" />
            <p className="text-text-muted text-sm">暂无配置项</p>
          </div>
        ) : (
          configs.map((config) => (
            <ConfigRow key={config.config_key} config={config} onSave={handleSave} />
          ))
        )}
      </div>
    </div>
  );
}
