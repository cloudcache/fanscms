'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '@/lib/api';
import type { ApiResponse, MemberLabel, MemberRow, NewsletterCampaign, MemberWebhook, MemberSegment, MemberWebhookDelivery, MemberAnalytics } from '@/types';
import { BarChart3, Download, Mail, Plus, Play, Send, Tags, Trash2, Upload, Users, Webhook } from 'lucide-react';

const AUDIENCES = [
  { value: 'all', label: '全部会员' },
  { value: 'paid', label: '付费会员' },
  { value: 'free', label: '免费会员' },
  { value: 'label', label: '按标签' },
  { value: 'segment', label: '按分群' },
];

const EVENT_OPTIONS = [
  'member.subscribed',
  'member.trial_started',
  'member.canceled',
  'member.resumed',
  'member.label_changed',
  'member.newsletter_opted_out',
  'member.refunded',
  'member.imported',
];

const STATUS_LABEL: Record<string, string> = {
  draft: '草稿',
  queued: '排队中',
  sending: '发送中',
  sent: '已发送',
  failed: '失败',
};

export default function CreatorNewslettersPage() {
  const [tab, setTab] = useState<'members' | 'newsletters' | 'webhooks' | 'analytics'>('members');
  const [labels, setLabels] = useState<MemberLabel[]>([]);
  const [members, setMembers] = useState<MemberRow[]>([]);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState('');
  const [filterLabel, setFilterLabel] = useState<number | ''>('');
  const [newLabel, setNewLabel] = useState('');
  const [editingUser, setEditingUser] = useState<number | null>(null);
  const [editLabelIds, setEditLabelIds] = useState<number[]>([]);
  const [campaigns, setCampaigns] = useState<NewsletterCampaign[]>([]);
  const [subject, setSubject] = useState('');
  const [bodyHtml, setBodyHtml] = useState('');
  const [audienceType, setAudienceType] = useState('all');
  const [audienceLabel, setAudienceLabel] = useState<number | ''>('');
  const [sending, setSending] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [importBusy, setImportBusy] = useState(false);
  const [exportBusy, setExportBusy] = useState(false);
  const [webhooks, setWebhooks] = useState<MemberWebhook[]>([]);
  const [hookUrl, setHookUrl] = useState('');
  const [hookSecret, setHookSecret] = useState('');
  const [hookEvents, setHookEvents] = useState<string[]>(['member.subscribed']);
  const [segments, setSegments] = useState<MemberSegment[]>([]);
  const [segName, setSegName] = useState('');
  const [segRules, setSegRules] = useState('');
  const [campaignSegment, setCampaignSegment] = useState<number | ''>('');
  const [deliveries, setDeliveries] = useState<MemberWebhookDelivery[]>([]);
  const [segCounts, setSegCounts] = useState<Record<number, number>>({});
  const [editingSegment, setEditingSegment] = useState<number | null>(null);
  const [segPreview, setSegPreview] = useState<number | null>(null);
  const [analytics, setAnalytics] = useState<MemberAnalytics | null>(null);
  const [analyticsDays, setAnalyticsDays] = useState(30);

  const loadLabels = useCallback(async () => {
    const res = (await api.creatorListMemberLabels()) as ApiResponse<MemberLabel[]>;
    setLabels(res.data ?? []);
  }, []);

  const loadMembers = useCallback(async () => {
    const res = (await api.creatorListMemberDirectory({
      search: search || undefined,
      label_id: filterLabel || undefined,
      per_page: 50,
    })) as ApiResponse<{ items: MemberRow[]; total: number }>;
    setMembers(res.data?.items ?? []);
    setTotal(res.data?.total ?? 0);
  }, [search, filterLabel]);

  const loadSegments = useCallback(async () => {
    const res = (await api.creatorListMemberSegments()) as ApiResponse<MemberSegment[]>;
    const items = res.data ?? [];
    setSegments(items);
    const counts: Record<number, number> = {};
    await Promise.all(items.map(async (sg) => {
      try {
        const c = (await api.creatorCountMemberSegment(sg.id)) as ApiResponse<{ count: number }>;
        counts[sg.id] = c.data?.count ?? 0;
      } catch {
        counts[sg.id] = 0;
      }
    }));
    setSegCounts(counts);
  }, []);

  const loadAnalytics = useCallback(async (days: number) => {
    const res = (await api.creatorMemberAnalytics(days)) as ApiResponse<MemberAnalytics>;
    setAnalytics(res.data ?? null);
  }, []);

  const loadDeliveries = useCallback(async () => {
    const res = (await api.creatorListMemberWebhookDeliveries({ per_page: 50 })) as ApiResponse<{ items: MemberWebhookDelivery[] }>;
    setDeliveries(res.data?.items ?? []);
  }, []);

  const loadWebhooks = useCallback(async () => {
    const res = (await api.creatorListMemberWebhooks()) as ApiResponse<MemberWebhook[]>;
    setWebhooks(res.data ?? []);
  }, []);

  const loadCampaigns = useCallback(async () => {
    const res = (await api.creatorListNewsletters()) as ApiResponse<NewsletterCampaign[]>;
    setCampaigns(res.data ?? []);
  }, []);

  useEffect(() => {
    Promise.all([loadLabels(), loadMembers(), loadCampaigns(), loadWebhooks(), loadSegments(), loadDeliveries()]).catch((e) =>
      setError(e instanceof Error ? e.message : '加载失败'),
    );
  }, [loadLabels, loadMembers, loadCampaigns, loadWebhooks, loadSegments, loadDeliveries]);

  useEffect(() => {
    if (tab === 'analytics') loadAnalytics(analyticsDays).catch(() => setError('加载分析失败'));
  }, [tab, analyticsDays, loadAnalytics]);

  const createLabel = async () => {
    if (!newLabel.trim()) return;
    try {
      await api.creatorCreateMemberLabel({ name: newLabel.trim() });
      setNewLabel('');
      await loadLabels();
    } catch (e) {
      setError(e instanceof Error ? e.message : '创建标签失败');
    }
  };

  const deleteLabel = async (id: number) => {
    if (!confirm('删除该标签？关联会员不受影响。')) return;
    try {
      await api.creatorDeleteMemberLabel(id);
      await loadLabels();
      await loadMembers();
    } catch (e) {
      setError(e instanceof Error ? e.message : '删除失败');
    }
  };

  const openLabelEditor = (m: MemberRow) => {
    setEditingUser(m.user_id);
    setEditLabelIds(m.labels.map((l) => l.id));
  };

  const saveMemberLabels = async () => {
    if (editingUser === null) return;
    try {
      await api.creatorSetMemberLabels(editingUser, editLabelIds);
      setEditingUser(null);
      await loadMembers();
    } catch (e) {
      setError(e instanceof Error ? e.message : '保存失败');
    }
  };

  const importMembers = async (file: File) => {
    setImportBusy(true);
    setError('');
    setNotice('');
    try {
      const res = (await api.creatorImportMembers(file)) as ApiResponse<{ created: number; updated: number; subscribed: number; labels_assigned: number; skipped: number }>;
      const d = res.data;
      setNotice(`导入完成：新增 ${d.created}，更新 ${d.updated}，订阅 ${d.subscribed}，标签 ${d.labels_assigned}，跳过 ${d.skipped}`);
      await Promise.all([loadMembers(), loadLabels()]);
    } catch (e) {
      setError(e instanceof Error ? e.message : '导入失败');
    } finally {
      setImportBusy(false);
    }
  };

  const exportMembers = async () => {
    setExportBusy(true);
    try {
      const blob = await api.creatorExportMembers();
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'members.csv';
      document.body.appendChild(a);
      a.click();
      a.remove();
      window.URL.revokeObjectURL(url);
    } catch (e) {
      setError(e instanceof Error ? e.message : '导出失败');
    } finally {
      setExportBusy(false);
    }
  };

  const createWebhook = async () => {
    if (!hookUrl.trim() || !hookSecret.trim()) { setError('请填写 URL 和签名密钥'); return; }
    try {
      await api.creatorCreateMemberWebhook({ url: hookUrl.trim(), secret: hookSecret.trim(), events: hookEvents });
      setHookUrl('');
      setHookSecret('');
      setHookEvents(['member.subscribed']);
      await loadWebhooks();
    } catch (e) {
      setError(e instanceof Error ? e.message : '创建 webhook 失败');
    }
  };

  const deleteWebhook = async (id: number) => {
    if (!confirm('删除该 webhook？')) return;
    try {
      await api.creatorDeleteMemberWebhook(id);
      await loadWebhooks();
    } catch (e) {
      setError(e instanceof Error ? e.message : '删除失败');
    }
  };

  const testWebhook = async (id: number) => {
    try {
      await api.creatorTestMemberWebhook(id);
      setNotice('已发送测试事件（ping）');
    } catch (e) {
      setError(e instanceof Error ? e.message : '测试失败');
    }
  };

  const toggleWebhook = async (w: MemberWebhook) => {
    try {
      await api.creatorUpdateMemberWebhook(w.id, { active: !w.active });
      await loadWebhooks();
    } catch (e) {
      setError(e instanceof Error ? e.message : '更新失败');
    }
  };

  const parseSegRules = (): Record<string, unknown> | null => {
    if (!segRules.trim()) return {};
    try {
      return JSON.parse(segRules);
    } catch {
      setError('分群规则不是合法 JSON');
      return null;
    }
  };

  const saveSegment = async () => {
    if (!segName.trim()) { setError('请填写分群名称'); return; }
    const rules = parseSegRules();
    if (!rules) return;
    try {
      if (editingSegment) {
        await api.creatorUpdateMemberSegment(editingSegment, { name: segName.trim(), rules });
      } else {
        await api.creatorCreateMemberSegment({ name: segName.trim(), rules });
      }
      setSegName('');
      setSegRules('');
      setEditingSegment(null);
      setSegPreview(null);
      await loadSegments();
    } catch (e) {
      setError(e instanceof Error ? e.message : '保存分群失败');
    }
  };

  const previewSegment = async () => {
    const rules = parseSegRules();
    if (!rules) return;
    try {
      const res = (await api.creatorPreviewMemberSegment(rules)) as ApiResponse<{ count: number }>;
      setSegPreview(res.data?.count ?? 0);
    } catch (e) {
      setError(e instanceof Error ? e.message : '预览失败');
    }
  };

  const startEditSegment = (sg: MemberSegment) => {
    setEditingSegment(sg.id);
    setSegName(sg.name);
    setSegRules(JSON.stringify(sg.rules));
    setSegPreview(null);
  };

  const deleteSegment = async (id: number) => {
    if (!confirm('删除该分群？')) return;
    try {
      await api.creatorDeleteMemberSegment(id);
      await loadSegments();
    } catch (e) {
      setError(e instanceof Error ? e.message : '删除失败');
    }
  };

  const retryDelivery = async (id: number) => {
    try {
      await api.creatorRetryMemberWebhookDelivery(id);
      setNotice('已重新排队投递');
      await loadDeliveries();
    } catch (e) {
      setError(e instanceof Error ? e.message : '重试失败');
    }
  };

  const sendNewsletter = async () => {
    if (!subject.trim() || !bodyHtml.trim()) { setError('请填写主题和正文'); return; }
    if (audienceType === 'label' && !audienceLabel) { setError('请选择标签'); return; }
    if (audienceType === 'segment' && !campaignSegment) { setError('请选择分群'); return; }
    setSending(true);
    setError('');
    setNotice('');
    try {
      const res = (await api.creatorCreateNewsletter({
        subject: subject.trim(),
        body_html: bodyHtml,
        audience_type: audienceType,
        label_id: audienceType === 'label' ? Number(audienceLabel) : undefined,
        segment_id: audienceType === 'segment' ? Number(campaignSegment) : undefined,
      })) as ApiResponse<NewsletterCampaign>;
      const id = res.data?.id;
      if (id) await api.creatorSendNewsletter(id);
      setSubject('');
      setBodyHtml('');
      setNotice('已加入发送队列（通常在 1 分钟内发送）。');
      await loadCampaigns();
    } catch (e) {
      setError(e instanceof Error ? e.message : '发送失败');
    } finally {
      setSending(false);
    }
  };

  const queuedCount = useMemo(
    () => campaigns.filter((c) => c.status === 'draft' || c.status === 'queued').length,
    [campaigns],
  );

  return (
    <div className="max-w-5xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-2 flex items-center gap-2">
        <Mail className="w-6 h-6 text-primary" /> 会员邮件与分群
      </h1>
      <p className="text-sm text-text-secondary mb-6">用标签给会员分群，向指定人群发送邮件（通过 Resend/SMTP）。</p>

      {error && <div className="mb-4 p-3 rounded-lg bg-red-50 text-red-600 text-sm">{error}</div>}
      {notice && <div className="mb-4 p-3 rounded-lg bg-green-50 text-green-700 text-sm">{notice}</div>}

      <div className="flex gap-2 mb-6">
        <button onClick={() => setTab('members')} className={`px-4 py-2 rounded-lg text-sm ${tab === 'members' ? 'bg-primary text-white' : 'border border-border'}`}>
          <Users className="inline w-4 h-4 mr-1" /> 会员与标签
        </button>
        <button onClick={() => setTab('newsletters')} className={`px-4 py-2 rounded-lg text-sm ${tab === 'newsletters' ? 'bg-primary text-white' : 'border border-border'}`}>
          <Mail className="inline w-4 h-4 mr-1" /> 群发邮件 {queuedCount > 0 ? `(${queuedCount})` : ''}
        </button>
        <button onClick={() => setTab('webhooks')} className={`px-4 py-2 rounded-lg text-sm ${tab === 'webhooks' ? 'bg-primary text-white' : 'border border-border'}`}>
          <Webhook className="inline w-4 h-4 mr-1" /> Webhooks
        </button>
        <button onClick={() => setTab('analytics')} className={`px-4 py-2 rounded-lg text-sm ${tab === 'analytics' ? 'bg-primary text-white' : 'border border-border'}`}>
          <BarChart3 className="inline w-4 h-4 mr-1" /> 分析
        </button>
      </div>

      {tab === 'members' ? (
        <div className="space-y-6">
          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3 flex items-center gap-2"><Tags className="w-4 h-4" /> 标签</h2>
            <div className="flex flex-wrap gap-2 mb-3">
              {labels.length === 0 && <span className="text-sm text-text-secondary">还没有标签</span>}
              {labels.map((l) => (
                <span key={l.id} className="inline-flex items-center gap-1 px-3 py-1 rounded-full bg-bg-secondary text-sm">
                  {l.name}
                  <button onClick={() => deleteLabel(l.id)} className="text-red-500 hover:text-red-700"><Trash2 className="w-3 h-3" /></button>
                </span>
              ))}
            </div>
            <div className="flex gap-2">
              <input value={newLabel} onChange={(e) => setNewLabel(e.target.value)} placeholder="新标签名称" className="flex-1 px-3 py-2 border border-border rounded-lg text-sm bg-bg" />
              <button onClick={createLabel} className="px-4 py-2 bg-primary text-white rounded-lg text-sm flex items-center gap-1"><Plus className="w-4 h-4" /> 添加</button>
            </div>
          </section>

          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3 flex items-center gap-2"><Tags className="w-4 h-4" /> 高级分群（规则）</h2>
            <div className="space-y-2 mb-3">
              {segments.length === 0 && <p className="text-sm text-text-secondary">还没有保存的分群</p>}
              {segments.map((sg) => (
                <div key={sg.id} className="flex items-center gap-2 text-sm">
                  <span className="font-medium">{sg.name}</span>
                  <span className="text-xs text-text-secondary">{segCounts[sg.id] ?? '…'} 人</span>
                  <span className="text-xs text-text-secondary font-mono break-all">{JSON.stringify(sg.rules)}</span>
                  <button onClick={() => startEditSegment(sg)} className="ml-auto text-primary text-xs">编辑</button>
                  <button onClick={() => deleteSegment(sg.id)} className="text-red-500"><Trash2 className="w-3 h-3" /></button>
                </div>
              ))}
            </div>
            <input value={segName} onChange={(e) => setSegName(e.target.value)} placeholder="分群名称" className="w-full px-3 py-2 border border-border rounded-lg text-sm bg-bg mb-2" />
            <textarea value={segRules} onChange={(e) => setSegRules(e.target.value)} placeholder='规则 JSON，例如 {"match":"all","statuses":["active"],"plan_ids":[],"label_ids":[],"has_purchase":true}' className="w-full px-3 py-2 border border-border rounded-lg text-sm bg-bg h-24 font-mono mb-2" />
            <div className="flex flex-wrap items-center gap-2">
              <button onClick={saveSegment} className="px-4 py-2 bg-primary text-white rounded-lg text-sm flex items-center gap-1"><Plus className="w-4 h-4" /> {editingSegment ? '更新分群' : '保存分群'}</button>
              <button onClick={previewSegment} className="px-4 py-2 border border-border rounded-lg text-sm">预览人数</button>
              {segPreview !== null && <span className="text-sm text-text-secondary">预计 {segPreview} 人</span>}
              {editingSegment && (
                <button onClick={() => { setEditingSegment(null); setSegName(''); setSegRules(''); setSegPreview(null); }} className="px-3 py-2 text-sm text-text-secondary">取消编辑</button>
              )}
            </div>
          </section>

          <section className="border border-border rounded-xl p-4">
            <div className="flex flex-wrap items-center gap-2 mb-3">
              <h2 className="font-semibold mr-auto">会员（{total}）</h2>
              <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="搜索用户名/邮箱" className="px-3 py-2 border border-border rounded-lg text-sm bg-bg" />
              <select value={filterLabel} onChange={(e) => setFilterLabel(e.target.value ? Number(e.target.value) : '')} className="px-3 py-2 border border-border rounded-lg text-sm bg-bg">
                <option value="">全部标签</option>
                {labels.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
              </select>
              <button onClick={() => loadMembers()} className="px-3 py-2 border border-border rounded-lg text-sm">筛选</button>
              <label className="px-3 py-2 border border-border rounded-lg text-sm cursor-pointer flex items-center gap-1">
                <Upload className="w-4 h-4" /> {importBusy ? '导入中…' : '导入 CSV'}
                <input
                  type="file"
                  accept=".csv,text/csv"
                  className="hidden"
                  disabled={importBusy}
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (f) importMembers(f);
                    e.target.value = '';
                  }}
                />
              </label>
              <button onClick={exportMembers} disabled={exportBusy} className="px-3 py-2 border border-border rounded-lg text-sm flex items-center gap-1">
                <Download className="w-4 h-4" /> {exportBusy ? '导出中…' : '导出 CSV'}
              </button>
            </div>
            <div className="divide-y divide-border">
              {members.map((m) => (
                <div key={m.user_id} className="py-3 text-sm">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{m.display_name || m.username}</span>
                    <span className="text-text-secondary">{m.email}</span>
                    <span className="text-xs px-2 py-0.5 rounded-full bg-bg-secondary">{m.plan_name || '—'} · {m.subscription_status || '—'}</span>
                    <button onClick={() => openLabelEditor(m)} className="ml-auto text-primary text-xs">管理标签</button>
                  </div>
                  <div className="flex flex-wrap gap-1 mt-1">
                    {m.labels.map((l) => <span key={l.id} className="text-xs px-2 py-0.5 rounded-full bg-indigo-50 text-indigo-700">{l.name}</span>)}
                  </div>
                  {editingUser === m.user_id && (
                    <div className="mt-2 p-3 rounded-lg bg-bg-secondary">
                      <div className="flex flex-wrap gap-3">
                        {labels.map((l) => (
                          <label key={l.id} className="flex items-center gap-1 text-sm">
                            <input
                              type="checkbox"
                              checked={editLabelIds.includes(l.id)}
                              onChange={(e) => setEditLabelIds((prev) => e.target.checked ? [...prev, l.id] : prev.filter((x) => x !== l.id))}
                            />
                            {l.name}
                          </label>
                        ))}
                      </div>
                      <div className="flex gap-2 mt-2">
                        <button onClick={saveMemberLabels} className="px-3 py-1.5 bg-primary text-white rounded-lg text-xs">保存</button>
                        <button onClick={() => setEditingUser(null)} className="px-3 py-1.5 border border-border rounded-lg text-xs">取消</button>
                      </div>
                    </div>
                  )}
                </div>
              ))}
              {members.length === 0 && <div className="py-6 text-center text-text-secondary text-sm">暂无会员</div>}
            </div>
          </section>
        </div>
      ) : tab === 'newsletters' ? (
        <div className="space-y-6">
          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3">新建群发</h2>
            <div className="space-y-3">
              <input value={subject} onChange={(e) => setSubject(e.target.value)} placeholder="邮件主题" className="w-full px-3 py-2 border border-border rounded-lg text-sm bg-bg" />
              <textarea value={bodyHtml} onChange={(e) => setBodyHtml(e.target.value)} placeholder="邮件正文（HTML，例如 <p>你好</p>）" className="w-full px-3 py-2 border border-border rounded-lg text-sm bg-bg h-48 font-mono" />
              <div className="flex flex-wrap gap-2 items-center">
                <select value={audienceType} onChange={(e) => setAudienceType(e.target.value)} className="px-3 py-2 border border-border rounded-lg text-sm bg-bg">
                  {AUDIENCES.map((a) => <option key={a.value} value={a.value}>{a.label}</option>)}
                </select>
                {audienceType === 'label' && (
                  <select value={audienceLabel} onChange={(e) => setAudienceLabel(e.target.value ? Number(e.target.value) : '')} className="px-3 py-2 border border-border rounded-lg text-sm bg-bg">
                    <option value="">选择标签</option>
                    {labels.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
                  </select>
                )}
                {audienceType === 'segment' && (
                  <select value={campaignSegment} onChange={(e) => setCampaignSegment(e.target.value ? Number(e.target.value) : '')} className="px-3 py-2 border border-border rounded-lg text-sm bg-bg">
                    <option value="">选择分群</option>
                    {segments.map((sg) => <option key={sg.id} value={sg.id}>{sg.name}</option>)}
                  </select>
                )}
                <button onClick={sendNewsletter} disabled={sending} className="ml-auto px-4 py-2 bg-primary text-white rounded-lg text-sm disabled:opacity-60 flex items-center gap-1">
                  <Send className="w-4 h-4" /> {sending ? '提交中…' : '创建并发送'}
                </button>
              </div>
              <p className="text-xs text-text-secondary">收件人为该站点当前有效会员；已退订会员会自动排除。</p>
            </div>
          </section>

          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3">历史群发</h2>
            <div className="divide-y divide-border text-sm">
              {campaigns.map((c) => (
                <div key={c.id} className="py-3 flex flex-wrap items-center gap-2">
                  <span className="font-medium">{c.subject}</span>
                  <span className="text-xs px-2 py-0.5 rounded-full bg-bg-secondary">{STATUS_LABEL[c.status] || c.status}</span>
                  <span className="text-text-secondary text-xs">收件 {c.recipient_count} · 成功 {c.sent_count} · 失败 {c.failed_count}</span>
                  <span className="text-text-secondary text-xs ml-auto">{new Date(c.created_at).toLocaleString('zh-CN')}</span>
                </div>
              ))}
              {campaigns.length === 0 && <div className="py-6 text-center text-text-secondary">暂无群发记录</div>}
            </div>
          </section>
        </div>
      ) : tab === 'webhooks' ? (
        <div className="space-y-6">
          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3">新建 Webhook</h2>
            <div className="space-y-3">
              <input value={hookUrl} onChange={(e) => setHookUrl(e.target.value)} placeholder="https://example.com/hooks/members" className="w-full px-3 py-2 border border-border rounded-lg text-sm bg-bg" />
              <input value={hookSecret} onChange={(e) => setHookSecret(e.target.value)} placeholder="签名密钥（用于 X-CMS-Signature）" className="w-full px-3 py-2 border border-border rounded-lg text-sm bg-bg" />
              <div className="flex flex-wrap gap-3">
                {EVENT_OPTIONS.map((ev) => (
                  <label key={ev} className="flex items-center gap-1 text-xs">
                    <input
                      type="checkbox"
                      checked={hookEvents.includes(ev)}
                      onChange={(e) => setHookEvents((prev) => e.target.checked ? [...prev, ev] : prev.filter((x) => x !== ev))}
                    />
                    {ev}
                  </label>
                ))}
              </div>
              <button onClick={createWebhook} className="px-4 py-2 bg-primary text-white rounded-lg text-sm flex items-center gap-1">
                <Plus className="w-4 h-4" /> 添加 Webhook
              </button>
              <p className="text-xs text-text-secondary">不勾选任何事件表示接收全部事件。请求头包含 X-CMS-Event 与 HMAC-SHA256 签名 X-CMS-Signature。</p>
            </div>
          </section>

          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3">已配置 Webhook</h2>
            <div className="divide-y divide-border text-sm">
              {webhooks.map((w) => (
                <div key={w.id} className="py-3 flex flex-wrap items-center gap-2">
                  <span className={`text-xs px-2 py-0.5 rounded-full ${w.active ? 'bg-green-50 text-green-700' : 'bg-bg-secondary text-text-secondary'}`}>{w.active ? '启用' : '停用'}</span>
                  <span className="font-mono text-xs break-all">{w.url}</span>
                  <span className="text-xs text-text-secondary">{w.events.length ? w.events.join(', ') : '全部事件'}</span>
                  <button onClick={() => testWebhook(w.id)} className="ml-auto text-primary text-xs flex items-center gap-1"><Play className="w-3 h-3" /> 测试</button>
                  <button onClick={() => toggleWebhook(w)} className="text-xs border border-border rounded px-2 py-0.5">{w.active ? '停用' : '启用'}</button>
                  <button onClick={() => deleteWebhook(w.id)} className="text-red-500 text-xs">删除</button>
                </div>
              ))}
              {webhooks.length === 0 && <div className="py-6 text-center text-text-secondary">还没有 webhook</div>}
            </div>
          </section>

          <section className="border border-border rounded-xl p-4">
            <h2 className="font-semibold mb-3">最近投递记录</h2>
            <div className="divide-y divide-border text-sm">
              {deliveries.map((d) => (
                <div key={d.id} className="py-2 flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs">{d.event}</span>
                  <span className={`text-xs px-2 py-0.5 rounded-full ${d.status === 'success' ? 'bg-green-50 text-green-700' : d.status === 'failed' ? 'bg-red-50 text-red-700' : 'bg-yellow-50 text-yellow-700'}`}>
                    {d.status} · {d.attempts} 次
                  </span>
                  {d.last_error && <span className="text-xs text-red-500 truncate max-w-[280px]" title={d.last_error}>{d.last_error}</span>}
                  <span className="text-xs text-text-secondary ml-auto">{new Date(d.created_at).toLocaleString('zh-CN')}</span>
                  {d.status !== 'success' && (
                    <button onClick={() => retryDelivery(d.id)} className="text-xs text-primary">重试</button>
                  )}
                </div>
              ))}
              {deliveries.length === 0 && <div className="py-6 text-center text-text-secondary">暂无投递记录</div>}
            </div>
          </section>
        </div>
      ) : (
        <div className="space-y-6">
          <div className="flex items-center gap-2">
            <h2 className="font-semibold mr-auto">会员分析</h2>
            <select value={analyticsDays} onChange={(e) => setAnalyticsDays(Number(e.target.value))} className="px-3 py-2 border border-border rounded-lg text-sm bg-bg">
              <option value={7}>最近 7 天</option>
              <option value={30}>最近 30 天</option>
              <option value={90}>最近 90 天</option>
            </select>
          </div>
          {!analytics ? (
            <div className="py-10 text-center text-text-secondary">加载中…</div>
          ) : (
            <>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-sm">
                <div className="border border-border rounded-xl p-4"><div className="text-text-secondary">会员总数</div><div className="text-2xl font-bold">{analytics.total_members}</div></div>
                <div className="border border-border rounded-xl p-4"><div className="text-text-secondary">有效会员</div><div className="text-2xl font-bold">{analytics.active_members}</div></div>
                <div className="border border-border rounded-xl p-4"><div className="text-text-secondary">新增（{analyticsDays} 天）</div><div className="text-2xl font-bold">{analytics.new_members}</div></div>
                <div className="border border-border rounded-xl p-4"><div className="text-text-secondary">邮件打开率</div><div className="text-2xl font-bold">{(analytics.newsletter.open_rate * 100).toFixed(1)}%</div><div className="text-xs text-text-secondary">{analytics.newsletter.opened}/{analytics.newsletter.sent}</div></div>
              </div>

              <div className="grid sm:grid-cols-2 gap-4">
                <section className="border border-border rounded-xl p-4">
                  <h3 className="font-semibold mb-2">来源归因</h3>
                  {analytics.attribution.length === 0 ? <p className="text-sm text-text-secondary">暂无数据</p> : analytics.attribution.map((a) => (
                    <div key={a.source} className="flex justify-between text-sm py-1"><span>{a.source}</span><span>{a.count}</span></div>
                  ))}
                </section>
                <section className="border border-border rounded-xl p-4">
                  <h3 className="font-semibold mb-2">套餐分布（有效）</h3>
                  {analytics.plans.length === 0 ? <p className="text-sm text-text-secondary">暂无数据</p> : analytics.plans.map((p) => (
                    <div key={p.plan_name} className="flex justify-between text-sm py-1"><span>{p.plan_name}</span><span>{p.count}</span></div>
                  ))}
                </section>
                <section className="border border-border rounded-xl p-4">
                  <h3 className="font-semibold mb-2">订阅状态</h3>
                  {analytics.statuses.map((st) => (
                    <div key={st.status} className="flex justify-between text-sm py-1"><span>{st.status}</span><span>{st.count}</span></div>
                  ))}
                </section>
                <section className="border border-border rounded-xl p-4">
                  <h3 className="font-semibold mb-2">增长（新增会员）</h3>
                  <div className="max-h-48 overflow-auto text-sm">
                    {analytics.growth.length === 0 ? <p className="text-text-secondary">暂无数据</p> : analytics.growth.map((g) => (
                      <div key={g.date} className="flex justify-between py-0.5"><span>{g.date}</span><span>{g.new}</span></div>
                    ))}
                  </div>
                </section>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}
