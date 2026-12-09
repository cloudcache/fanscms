'use client';

import { useCallback, useEffect, useState } from 'react';
import { GitBranch, Copy, KeyRound, Check, AlertTriangle, RefreshCw } from 'lucide-react';
import { api } from '@/lib/api';
import type { ApiResponse, GitConfig } from '@/types';

export default function GitSyncPage() {
  const [cfg, setCfg] = useState<GitConfig | null>(null);
  const [repoUrl, setRepoUrl] = useState('');
  const [branch, setBranch] = useState('main');
  const [syncEnabled, setSyncEnabled] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');
  const [newSecret, setNewSecret] = useState('');
  const [copied, setCopied] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.getGitConfig()) as ApiResponse<GitConfig>;
      if (res.data) {
        setCfg(res.data);
        setRepoUrl(res.data.repo_url || '');
        setBranch(res.data.branch || 'main');
        setSyncEnabled(res.data.sync_enabled);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const copy = (text: string, key: string) => {
    navigator.clipboard?.writeText(text);
    setCopied(key);
    setTimeout(() => setCopied(''), 1500);
  };

  const save = async () => {
    setSaving(true); setMsg(''); setErr('');
    try {
      const res = (await api.updateGitConfig({ repo_url: repoUrl.trim(), branch: branch.trim() || 'main', sync_enabled: syncEnabled })) as ApiResponse<null>;
      if (res.code !== 0) { setErr(res.message || '保存失败'); return; }
      setMsg('已保存');
      await load();
    } catch {
      setErr('保存失败');
    } finally {
      setSaving(false);
    }
  };

  const genSecret = async () => {
    setErr(''); setMsg('');
    try {
      const res = (await api.rotateGitSecret()) as ApiResponse<{ webhook_secret: string; webhook_url: string }>;
      if (res.code !== 0 || !res.data) { setErr(res.message || '生成失败'); return; }
      setNewSecret(res.data.webhook_secret);
      await load();
    } catch {
      setErr('生成失败');
    }
  };

  if (loading) return <p className="p-8 text-center text-sm text-text-muted">加载中…</p>;

  return (
    <div className="max-w-2xl mx-auto p-4 sm:p-6 space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-text flex items-center gap-2"><GitBranch size={18} /> Git 同步</h1>
        <p className="text-sm text-text-muted mt-1">绑定一个 Git 仓库，<code>git push</code> 到目标分支即自动触发站点构建。</p>
      </div>

      {/* repo config */}
      <div className="bg-white rounded-xl border border-border p-4 space-y-3">
        <label className="block">
          <span className="text-sm text-text">仓库地址</span>
          <input
            value={repoUrl}
            onChange={(e) => setRepoUrl(e.target.value)}
            placeholder="https://github.com/username/repo.git"
            className="mt-1 w-full rounded-lg border border-border px-3 py-2 text-sm"
          />
        </label>
        <label className="block max-w-xs">
          <span className="text-sm text-text">分支</span>
          <input
            value={branch}
            onChange={(e) => setBranch(e.target.value)}
            placeholder="main"
            className="mt-1 w-full rounded-lg border border-border px-3 py-2 text-sm"
          />
        </label>

        <label className="flex items-center gap-2 pt-1">
          <input type="checkbox" checked={syncEnabled} onChange={(e) => setSyncEnabled(e.target.checked)} className="accent-primary" />
          <span className="text-sm text-text">启用 Git 同步</span>
        </label>
        {syncEnabled && !cfg?.has_secret && (
          <p className="flex items-center gap-1 text-xs text-amber-600">
            <AlertTriangle size={13} /> 启用前需先在下方生成 Webhook 密钥。
          </p>
        )}

        <div className="flex items-center gap-3 pt-1">
          <button onClick={save} disabled={saving} className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary/90 disabled:opacity-50">
            {saving ? '保存中…' : '保存'}
          </button>
          {msg && <span className="text-xs text-green-600 inline-flex items-center gap-1"><Check size={13} />{msg}</span>}
          {err && <span className="text-xs text-red-500">{err}</span>}
          {cfg?.last_synced_at && (
            <span className="text-xs text-text-muted ml-auto">上次同步：{new Date(cfg.last_synced_at).toLocaleString('zh-CN')}{cfg.last_commit ? ` · ${cfg.last_commit.slice(0, 7)}` : ''}</span>
          )}
        </div>
      </div>

      {/* webhook */}
      <div className="bg-white rounded-xl border border-border p-4 space-y-3">
        <div className="text-sm font-medium text-text flex items-center gap-2"><KeyRound size={15} /> Webhook</div>
        <p className="text-xs text-text-muted">在 GitHub/GitLab 仓库的 Webhook 设置里填入下面的 URL 与密钥（Content-Type: application/json）。</p>

        <div>
          <span className="text-xs text-text-muted">Payload URL</span>
          <div className="mt-1 flex items-center gap-2">
            <code className="flex-1 truncate rounded-lg bg-bg-secondary px-3 py-2 text-xs">{cfg?.webhook_url}</code>
            <button onClick={() => copy(cfg?.webhook_url || '', 'url')} className="rounded-lg border border-border p-2 hover:bg-bg-secondary" title="复制">
              {copied === 'url' ? <Check size={14} className="text-green-600" /> : <Copy size={14} />}
            </button>
          </div>
        </div>

        <div>
          <span className="text-xs text-text-muted">Secret</span>
          <div className="mt-1 flex items-center gap-2">
            {newSecret ? (
              <code className="flex-1 truncate rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800">{newSecret}</code>
            ) : (
              <code className="flex-1 rounded-lg bg-bg-secondary px-3 py-2 text-xs text-text-muted">
                {cfg?.has_secret ? '•••••••• 已设置（仅生成时显示一次）' : '尚未生成'}
              </code>
            )}
            {newSecret && (
              <button onClick={() => copy(newSecret, 'secret')} className="rounded-lg border border-border p-2 hover:bg-bg-secondary" title="复制">
                {copied === 'secret' ? <Check size={14} className="text-green-600" /> : <Copy size={14} />}
              </button>
            )}
            <button onClick={genSecret} className="inline-flex items-center gap-1 rounded-lg border border-border px-3 py-2 text-xs hover:bg-bg-secondary">
              <RefreshCw size={13} />{cfg?.has_secret ? '重新生成' : '生成密钥'}
            </button>
          </div>
          {newSecret && <p className="mt-1 text-xs text-amber-600">请立即复制保存——刷新后将不再显示。</p>}
        </div>
      </div>
    </div>
  );
}
