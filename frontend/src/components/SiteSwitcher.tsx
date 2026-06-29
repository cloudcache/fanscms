'use client';

import { useEffect, useState } from 'react';
import { ChevronDown, Check, Building2 } from 'lucide-react';
import { api } from '@/lib/api';
import type { ApiResponse, TenantRef } from '@/types';

const ROLE_LABEL: Record<string, string> = {
  owner: '站长', admin: '管理员', editor: '编辑', author: '作者',
};

// SiteSwitcher lets collaborators switch between their own site and sites they
// were invited to. The selected tenant id is sent as X-Tenant-ID on /creator
// routes (report 11 §B). Owners with no collaborations see nothing.
export default function SiteSwitcher() {
  const [tenants, setTenants] = useState<TenantRef[]>([]);
  const [active, setActive] = useState<number | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    api.myTenants()
      .then((res: ApiResponse<TenantRef[]>) => setTenants(res.data || []))
      .catch(() => setTenants([]));
    setActive(api.getActiveTenant());
  }, []);

  if (tenants.length <= 1) return null; // nothing to switch

  // Default selection: stored active, else the owned (first) tenant.
  const current = tenants.find((t) => t.tenant_id === active) ?? tenants[0];

  const select = (t: TenantRef) => {
    setOpen(false);
    // Owner's own site (first, role owner) → clear header; others → set it.
    if (t.role === 'owner') api.setActiveTenant(null);
    else api.setActiveTenant(t.tenant_id);
    // Hard reload so all data refetches under the new tenant.
    window.location.reload();
  };

  return (
    <div className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center gap-2 rounded-lg border border-border px-3 py-1.5 text-xs text-text hover:bg-bg-secondary"
      >
        <Building2 size={13} className="text-text-muted" />
        <span className="max-w-[10rem] truncate">{current?.name || '我的站点'}</span>
        <span className="text-text-muted">· {ROLE_LABEL[current?.role] || current?.role}</span>
        <ChevronDown size={13} className="text-text-muted" />
      </button>
      {open && (
        <div className="absolute left-0 top-full z-30 mt-1 w-60 rounded-xl border border-border bg-white py-1 shadow-lg">
          {tenants.map((t) => (
            <button
              key={t.tenant_id}
              onClick={() => select(t)}
              className="flex w-full items-center justify-between px-3 py-2 text-left text-xs hover:bg-bg-secondary"
            >
              <div className="min-w-0">
                <div className="truncate text-text">{t.name}</div>
                <div className="text-text-muted">{ROLE_LABEL[t.role] || t.role}</div>
              </div>
              {t.tenant_id === current?.tenant_id && <Check size={14} className="text-primary" />}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
