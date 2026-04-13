'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { useParams } from 'next/navigation';
import { api, ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import type { ApiResponse, CapabilityCatalog, CreatorPlan } from '@/types';
import { ArrowLeft, Loader2, Save, ShieldAlert } from 'lucide-react';

type Effect = 'inherit' | 'allow' | 'deny';

export default function CreatorPlanCapabilitiesPage() {
  const params = useParams<{ id: string }>();
  const planID = Number(params.id || 0);
  const { user } = useAuth();
  const isSuperAdmin = !!user?.roles?.includes('super_admin');

  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);

  const [plan, setPlan] = useState<CreatorPlan | null>(null);
  const [caps, setCaps] = useState<CapabilityCatalog[]>([]);
  const [effects, setEffects] = useState<Record<string, Effect>>({});
  const [layerFilter, setLayerFilter] = useState('');
  const [keyword, setKeyword] = useState('');

  async function loadData() {
    if (!planID) return;
    setLoading(true);
    setFeedback(null);
    try {
      const [planRes, capRes, mapRes] = await Promise.all([
        api.adminGetCreatorPlans(),
        api.adminGetCapabilities({ page: 1, per_page: 200 }),
        api.adminGetCreatorPlanCapabilities(planID),
      ]);

      const plans = (planRes as ApiResponse<CreatorPlan[]>).data || [];
      const found = plans.find((p) => p.id === planID) || null;
      setPlan(found);

      const allCaps = (capRes as ApiResponse<CapabilityCatalog[]>).data || [];
      setCaps(allCaps);

      const allows = new Set(mapRes.data.allows || []);
      const denies = new Set(mapRes.data.denies || []);
      const init: Record<string, Effect> = {};
      allCaps.forEach((c) => {
        if (denies.has(c.code)) init[c.code] = 'deny';
        else if (allows.has(c.code)) init[c.code] = 'allow';
        else init[c.code] = 'inherit';
      });
      setEffects(init);
    } catch (err) {
      console.error('load plan capabilities failed', err);
      setFeedback('计划能力数据加载失败');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [planID]);

  const filteredCaps = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    return caps.filter((c) => {
      if (layerFilter && c.layer !== layerFilter) return false;
      if (!q) return true;
      return c.code.toLowerCase().includes(q) || c.name.toLowerCase().includes(q) || c.resource.toLowerCase().includes(q);
    });
  }, [caps, keyword, layerFilter]);

  function setEffect(code: string, effect: Effect) {
    setEffects((prev) => ({ ...prev, [code]: effect }));
  }

  async function save() {
    if (!isSuperAdmin || !planID) return;
    setSaving(true);
    setFeedback(null);
    try {
      const allows = Object.entries(effects)
        .filter(([, e]) => e === 'allow')
        .map(([code]) => code);
      const denies = Object.entries(effects)
        .filter(([, e]) => e === 'deny')
        .map(([code]) => code);
      await api.adminUpdateCreatorPlanCapabilities(planID, allows, denies);
      setFeedback('计划能力已保存');
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '计划能力保存失败';
      setFeedback(msg);
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <Link href="/admin/creator-plans" className="inline-flex items-center gap-1.5 px-3 py-2 text-sm rounded-lg border border-border hover:bg-bg-secondary">
            <ArrowLeft size={14} />
            返回计划列表
          </Link>
          <div>
            <h1 className="text-2xl font-bold text-text">计划能力配置</h1>
            <p className="text-sm text-text-muted mt-1">
              {plan ? `${plan.name} (${plan.slug})` : `计划 ID: ${planID}`}
            </p>
          </div>
        </div>
        <button
          onClick={save}
          disabled={!isSuperAdmin || saving || loading}
          className="inline-flex items-center gap-1.5 px-4 py-2 text-sm rounded-lg bg-primary text-white disabled:opacity-50"
        >
          {saving ? <Loader2 size={14} className="animate-spin" /> : <Save size={14} />}
          保存能力配置
        </button>
      </div>

      {!isSuperAdmin && (
        <div className="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700 flex items-center gap-2">
          <ShieldAlert size={16} />
          你当前不是 `super_admin`，可查看能力配置但无法保存。
        </div>
      )}

      <div className="bg-white border border-border rounded-xl p-4">
        <div className="flex flex-wrap items-center gap-3 mb-4">
          <input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="搜索 code / 名称 / resource"
            className="h-9 px-3 rounded-lg border border-border text-sm"
          />
          <select value={layerFilter} onChange={(e) => setLayerFilter(e.target.value)} className="h-9 px-3 rounded-lg border border-border text-sm">
            <option value="">全部层级</option>
            <option value="menu">menu</option>
            <option value="data">data</option>
            <option value="action">action</option>
          </select>
        </div>

        <div className="max-h-[70vh] overflow-y-auto border border-border rounded-lg">
          <table className="w-full text-sm">
            <thead className="sticky top-0 bg-bg-secondary">
              <tr className="text-left border-b border-border">
                <th className="py-2 px-3">能力</th>
                <th className="py-2 px-3">allow</th>
                <th className="py-2 px-3">deny</th>
                <th className="py-2 px-3">inherit</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr>
                  <td colSpan={4} className="py-8 text-center text-text-muted">
                    <Loader2 size={16} className="animate-spin inline mr-2" />
                    加载中...
                  </td>
                </tr>
              ) : filteredCaps.length === 0 ? (
                <tr>
                  <td colSpan={4} className="py-8 text-center text-text-muted">暂无能力项</td>
                </tr>
              ) : (
                filteredCaps.map((c) => {
                  const v = effects[c.code] || 'inherit';
                  return (
                    <tr key={c.code} className="border-b border-border-light">
                      <td className="py-2 px-3">
                        <div className="font-mono text-xs">{c.code}</div>
                        <div className="text-xs text-text-muted">{c.name}</div>
                      </td>
                      <td className="py-2 px-3">
                        <input type="radio" checked={v === 'allow'} onChange={() => setEffect(c.code, 'allow')} disabled={!isSuperAdmin} />
                      </td>
                      <td className="py-2 px-3">
                        <input type="radio" checked={v === 'deny'} onChange={() => setEffect(c.code, 'deny')} disabled={!isSuperAdmin} />
                      </td>
                      <td className="py-2 px-3">
                        <input type="radio" checked={v === 'inherit'} onChange={() => setEffect(c.code, 'inherit')} disabled={!isSuperAdmin} />
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>

      {feedback && (
        <p className={`text-sm ${feedback.includes('失败') ? 'text-red-600' : 'text-green-600'}`}>{feedback}</p>
      )}
    </div>
  );
}

