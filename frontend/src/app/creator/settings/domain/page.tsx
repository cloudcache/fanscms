'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, TenantDomain, CreatorPermissions, ApiResponse } from '@/types';
import { Loader2, Plus, Trash2, RefreshCw, CheckCircle2, Clock, AlertCircle, Globe } from 'lucide-react';

const STATUS_CONFIG: Record<string, { icon: typeof CheckCircle2; color: string; label: string }> = {
  active: { icon: CheckCircle2, color: 'text-green-600', label: 'SSL 已激活' },
  pending: { icon: Clock, color: 'text-amber-600', label: '待验证' },
  verifying: { icon: RefreshCw, color: 'text-blue-600', label: '验证中' },
  provisioning: { icon: RefreshCw, color: 'text-blue-600', label: 'SSL 签发中' },
  failed: { icon: AlertCircle, color: 'text-red-600', label: '验证失败' },
};

export default function DomainSettingsPage() {
  const [site, setSite] = useState<Tenant | null>(null);
  const [domains, setDomains] = useState<TenantDomain[]>([]);
  const [loading, setLoading] = useState(true);
  const [newDomain, setNewDomain] = useState('');
  const [adding, setAdding] = useState(false);
  const [message, setMessage] = useState('');
  const [domainQuota, setDomainQuota] = useState(0); // 0=disabled, -1=unlimited, N=limit
  const [planName, setPlanName] = useState('');

  useEffect(() => {
    loadData();
  }, []);

  async function loadData() {
    try {
      const [siteRes, domainRes, permRes] = await Promise.all([
        api.creatorGetSite() as Promise<ApiResponse<Tenant>>,
        api.creatorGetDomains() as Promise<ApiResponse<TenantDomain[]>>,
        api.creatorGetPermissions(true, false).catch(() => null) as Promise<ApiResponse<CreatorPermissions> | null>,
      ]);
      setSite(siteRes.data);
      setDomains(domainRes.data || []);
      if (permRes?.data) {
        const domainRule = permRes.data.quota?.custom_domains;
        setDomainQuota(domainRule?.limit ?? 0);
        setPlanName(permRes.data.plan?.name ?? '');
      }
    } catch {
      setMessage('加载失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleAdd() {
    if (!newDomain.trim()) return;
    setAdding(true);
    setMessage('');
    try {
      const res = (await api.creatorAddDomain(newDomain.trim())) as ApiResponse<TenantDomain>;
      setDomains([...domains, res.data]);
      setNewDomain('');
      setMessage('域名添加成功，请按提示添加 DNS 记录');
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '添加失败');
    } finally {
      setAdding(false);
    }
  }

  async function handleDelete(id: number) {
    if (!confirm('确定要删除这个域名吗？')) return;
    try {
      await api.creatorDeleteDomain(id);
      setDomains(domains.filter((d) => d.id !== id));
    } catch {
      setMessage('删除失败');
    }
  }

  async function handleVerify(id: number) {
    try {
      const res = (await api.creatorVerifyDomain(id)) as ApiResponse<TenantDomain>;
      setDomains(domains.map((d) => (d.id === id ? res.data : d)));
      setMessage('验证请求已发送');
    } catch {
      setMessage('验证请求失败');
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
      </div>
    );
  }

  // Allow custom domains if plan quota > 0 or unlimited (-1)
  const canAddDomains = domainQuota !== 0;

  return (
    <div className="max-w-2xl">
      <h1 className="text-2xl font-bold text-text mb-6">域名管理</h1>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm ${
            message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
          }`}
        >
          {message}
        </div>
      )}

      {/* Default subdomain info */}
      <div className="bg-white rounded-xl border border-border p-6 mb-4">
        <h2 className="text-sm font-medium text-text mb-3">默认子域名</h2>
        <div className="flex items-center gap-2 text-sm">
          <Globe className="w-4 h-4 text-primary" />
          <a
            href={site?.default_site_url || '#'}
            target="_blank"
            rel="noreferrer"
            className="bg-bg-secondary px-2 py-1 rounded text-primary font-mono hover:underline break-all"
          >
            {site?.default_site_url || `${site?.platform_subdomain || site?.slug}.<platform_domain>`}
          </a>
          <span className="text-text-muted">（可在「基本设置」中修改子域名前缀）</span>
        </div>
      </div>

      {/* Custom domains */}
      <div className="bg-white rounded-xl border border-border p-6">
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-sm font-medium text-text">自定义域名</h2>
          {!canAddDomains && (
            <span className="text-xs text-amber-600 bg-amber-50 px-2 py-1 rounded">
              当前「{planName || '免费'}」计划不支持，请升级套餐
            </span>
          )}
        </div>

        {domains.length > 0 && (
          <div className="space-y-3 mb-4">
            {domains.map((domain) => {
              const cfg = STATUS_CONFIG[domain.ssl_status] || STATUS_CONFIG.pending;
              const StatusIcon = cfg.icon;
              return (
                <div key={domain.id} className="flex items-center justify-between p-3 bg-bg-secondary rounded-lg">
                  <div className="flex items-center gap-3">
                    <StatusIcon className={`w-4 h-4 ${cfg.color}`} />
                    <div>
                      <div className="text-sm font-medium text-text">{domain.domain}</div>
                      <div className={`text-xs ${cfg.color}`}>{cfg.label}</div>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    {domain.ssl_status !== 'active' && (
                      <>
                        <div className="text-xs text-text-muted mr-2">
                          {domain.verify_record_name || `_cms-verify.${domain.domain}`}&nbsp;TXT:
                          <code className="bg-white px-1 rounded ml-1">{domain.verify_record_value || domain.verify_token}</code>
                        </div>
                        <button
                          onClick={() => handleVerify(domain.id)}
                          className="p-1.5 text-blue-600 hover:bg-blue-50 rounded transition-colors"
                          title="验证"
                        >
                          <RefreshCw className="w-4 h-4" />
                        </button>
                      </>
                    )}
                    <button
                      onClick={() => handleDelete(domain.id)}
                      className="p-1.5 text-red-400 hover:text-red-600 hover:bg-red-50 rounded transition-colors"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {canAddDomains && (
          <div className="flex items-center gap-2">
            <input
              type="text"
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              placeholder="blog.example.com"
              className="flex-1 px-3 py-2 border border-border rounded-lg text-sm"
              onKeyDown={(e) => e.key === 'Enter' && handleAdd()}
            />
            <button
              onClick={handleAdd}
              disabled={adding || !newDomain.trim()}
              className="inline-flex items-center gap-1 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
            >
              {adding ? <Loader2 className="w-4 h-4 animate-spin" /> : <Plus className="w-4 h-4" />}
              添加
            </button>
          </div>
        )}

        {canAddDomains && domains.length === 0 && (
          <p className="text-sm text-text-muted mt-2">
            添加自定义域名后，需要在 DNS 中添加 CNAME 记录指向平台域名，并添加 TXT 记录进行验证。
          </p>
        )}
      </div>
    </div>
  );
}
