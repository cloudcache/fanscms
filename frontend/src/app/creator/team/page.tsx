'use client';

import { useCallback, useEffect, useState } from 'react';
import { UserPlus, Trash2, Mail, ShieldCheck } from 'lucide-react';
import { api } from '@/lib/api';
import type { ApiResponse, TenantMember, TenantMemberInvite, MemberRole } from '@/types';

const ROLE_OPTIONS: { value: MemberRole; label: string; hint: string }[] = [
  { value: 'admin', label: '管理员', hint: '管理内容、成员与设置（不含账单/所有权）' },
  { value: 'editor', label: '编辑', hint: '可编辑发布站内全部内容' },
  { value: 'author', label: '作者', hint: '仅管理自己创建的内容' },
];

const ROLE_LABEL: Record<string, string> = {
  owner: '站长', admin: '管理员', editor: '编辑', author: '作者',
};

export default function TeamPage() {
  const [members, setMembers] = useState<TenantMember[]>([]);
  const [invites, setInvites] = useState<TenantMemberInvite[]>([]);
  const [loading, setLoading] = useState(true);
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<MemberRole>('author');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [m, i] = await Promise.all([
        api.creatorListMembers() as Promise<ApiResponse<TenantMember[]>>,
        api.creatorListInvites() as Promise<ApiResponse<TenantMemberInvite[]>>,
      ]);
      setMembers(m.data || []);
      setInvites(i.data || []);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const invite = async () => {
    if (!email.trim()) return;
    setBusy(true);
    setMsg('');
    try {
      const res = (await api.creatorInviteMember(email.trim(), role)) as ApiResponse<TenantMemberInvite>;
      if (res.code !== 0) { setMsg(res.message || '邀请失败'); return; }
      setEmail('');
      setMsg('邀请已发送（被邀请者可注册/登录后接受）');
      await load();
    } catch {
      setMsg('邀请失败');
    } finally {
      setBusy(false);
    }
  };

  const changeRole = async (m: TenantMember, newRole: MemberRole) => {
    await api.creatorUpdateMemberRole(m.id, newRole);
    await load();
  };

  const removeMember = async (m: TenantMember) => {
    if (!window.confirm(`移除成员 ${m.username || m.email || m.user_id}？`)) return;
    await api.creatorRemoveMember(m.id);
    await load();
  };

  const revokeInvite = async (i: TenantMemberInvite) => {
    await api.creatorRevokeInvite(i.id);
    await load();
  };

  return (
    <div className="max-w-3xl mx-auto p-4 sm:p-6 space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-text">团队协作</h1>
        <p className="text-sm text-text-muted mt-1">邀请其他用户作为管理员 / 编辑 / 作者加入你的站点。</p>
      </div>

      {/* invite form */}
      <div className="bg-white rounded-xl border border-border p-4 space-y-3">
        <div className="flex items-center gap-2 text-sm font-medium text-text">
          <UserPlus size={15} /> 邀请新成员
        </div>
        <div className="flex flex-col sm:flex-row gap-2">
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="对方邮箱（支持未注册）"
            className="flex-1 rounded-lg border border-border px-3 py-2 text-sm"
          />
          <select
            value={role}
            onChange={(e) => setRole(e.target.value as MemberRole)}
            className="rounded-lg border border-border px-3 py-2 text-sm"
          >
            {ROLE_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
          </select>
          <button
            onClick={invite}
            disabled={busy}
            className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary/90 disabled:opacity-50"
          >
            发送邀请
          </button>
        </div>
        <p className="text-xs text-text-muted">{ROLE_OPTIONS.find((o) => o.value === role)?.hint}</p>
        {msg && <p className="text-xs text-primary">{msg}</p>}
      </div>

      {/* members */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="px-4 py-3 border-b border-border text-sm font-medium text-text flex items-center gap-2">
          <ShieldCheck size={15} /> 成员
        </div>
        {loading ? (
          <p className="p-6 text-center text-sm text-text-muted">加载中…</p>
        ) : members.length === 0 ? (
          <p className="p-6 text-center text-sm text-text-muted">还没有协作成员</p>
        ) : (
          <ul className="divide-y divide-border-light">
            {members.map((m) => (
              <li key={m.id} className="flex items-center justify-between px-4 py-3 gap-3">
                <div className="min-w-0">
                  <div className="text-sm text-text truncate">{m.username || m.email || `用户 #${m.user_id}`}</div>
                  {m.email && <div className="text-xs text-text-muted truncate">{m.email}</div>}
                </div>
                <div className="flex items-center gap-2">
                  <select
                    value={m.role}
                    onChange={(e) => changeRole(m, e.target.value as MemberRole)}
                    className="rounded-lg border border-border px-2 py-1 text-xs"
                  >
                    {ROLE_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                  </select>
                  <button
                    onClick={() => removeMember(m)}
                    className="p-1.5 rounded text-red-500 hover:bg-red-50"
                    title="移除"
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>

      {/* pending invites */}
      {invites.length > 0 && (
        <div className="bg-white rounded-xl border border-border overflow-hidden">
          <div className="px-4 py-3 border-b border-border text-sm font-medium text-text flex items-center gap-2">
            <Mail size={15} /> 待接受的邀请
          </div>
          <ul className="divide-y divide-border-light">
            {invites.map((i) => (
              <li key={i.id} className="flex items-center justify-between px-4 py-3 gap-3">
                <div className="min-w-0">
                  <div className="text-sm text-text truncate">{i.email}</div>
                  <div className="text-xs text-text-muted">{ROLE_LABEL[i.role] || i.role} · 待接受</div>
                </div>
                <button
                  onClick={() => revokeInvite(i)}
                  className="text-xs text-red-500 hover:underline"
                >
                  撤销
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
