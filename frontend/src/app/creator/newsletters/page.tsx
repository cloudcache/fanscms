'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from '@/lib/api';
import type { ApiResponse, MemberLabel, MemberRow, NewsletterCampaign } from '@/types';
import { Mail, Plus, Send, Tags, Trash2, Users } from 'lucide-react';

const AUDIENCES = [
  { value: 'all', label: '全部会员' },
  { value: 'paid', label: '付费会员' },
  { value: 'free', label: '免费会员' },
  { value: 'label', label: '按标签' },
];

const STATUS_LABEL: Record<string, string> = {
  draft: '草稿',
  queued: '排队中',
  sending: '发送中',
  sent: '已发送',
  failed: '失败',
};

export default function CreatorNewslettersPage() {
  const [tab, setTab] = useState<'members' | 'newsletters'>('members');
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

  const loadCampaigns = useCallback(async () => {
    const res = (await api.creatorListNewsletters()) as ApiResponse<NewsletterCampaign[]>;
    setCampaigns(res.data ?? []);
  }, []);

  useEffect(() => {
    Promise.all([loadLabels(), loadMembers(), loadCampaigns()]).catch((e) =>
      setError(e instanceof Error ? e.message : '加载失败'),
    );
  }, [loadLabels, loadMembers, loadCampaigns]);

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

  const sendNewsletter = async () => {
    if (!subject.trim() || !bodyHtml.trim()) { setError('请填写主题和正文'); return; }
    if (audienceType === 'label' && !audienceLabel) { setError('请选择标签'); return; }
    setSending(true);
    setError('');
    setNotice('');
    try {
      const res = (await api.creatorCreateNewsletter({
        subject: subject.trim(),
        body_html: bodyHtml,
        audience_type: audienceType,
        label_id: audienceType === 'label' ? Number(audienceLabel) : undefined,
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
            <div className="flex flex-wrap items-center gap-2 mb-3">
              <h2 className="font-semibold mr-auto">会员（{total}）</h2>
              <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="搜索用户名/邮箱" className="px-3 py-2 border border-border rounded-lg text-sm bg-bg" />
              <select value={filterLabel} onChange={(e) => setFilterLabel(e.target.value ? Number(e.target.value) : '')} className="px-3 py-2 border border-border rounded-lg text-sm bg-bg">
                <option value="">全部标签</option>
                {labels.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
              </select>
              <button onClick={() => loadMembers()} className="px-3 py-2 border border-border rounded-lg text-sm">筛选</button>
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
      ) : (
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
      )}
    </div>
  );
}
