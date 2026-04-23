'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';

// ─────────────────────────────────────────────────────────────────────────────
// Types
// ─────────────────────────────────────────────────────────────────────────────
interface DBForm {
  host: string;
  port: number;
  user: string;
  password: string;
  db_name: string;
}

interface StorageForm {
  driver: 'local' | 's3';
  base_path: string;
  bucket: string;
  region: string;
  endpoint: string;
  access_key: string;
  secret_key: string;
}

interface SiteForm {
  platform_domain: string;
  base_url: string;
  content_path: string;
  port: number;
}

interface AdminForm {
  username: string;
  email: string;
  password: string;
  password_confirm: string;
}

type Step = 'db' | 'storage' | 'site' | 'admin' | 'done';

const STEPS: { key: Step; label: string }[] = [
  { key: 'db',      label: '数据库' },
  { key: 'storage', label: '存储'   },
  { key: 'site',    label: '站点'   },
  { key: 'admin',   label: '管理员' },
  { key: 'done',    label: '完成'   },
];

const API_BASE = process.env.NEXT_PUBLIC_API_URL || '';

// ─────────────────────────────────────────────────────────────────────────────
// Component
// ─────────────────────────────────────────────────────────────────────────────
export default function InstallPage() {
  const router = useRouter();
  const [currentStep, setCurrentStep] = useState<Step>('db');
  const [loading, setLoading]         = useState(false);
  const [checking, setChecking]       = useState(true);
  const [error, setError]             = useState('');
  const [dbTested, setDbTested]       = useState(false);

  const [db, setDb] = useState<DBForm>({
    host: 'localhost', port: 3306, user: 'root', password: '', db_name: 'cms',
  });
  const [storage, setStorage] = useState<StorageForm>({
    driver: 'local', base_path: './storage',
    bucket: '', region: '', endpoint: '', access_key: '', secret_key: '',
  });
  const [site, setSite] = useState<SiteForm>({
    platform_domain: '', base_url: '', content_path: './content-files', port: 8080,
  });
  const [admin, setAdmin] = useState<AdminForm>({
    username: 'admin', email: '', password: '', password_confirm: '',
  });

  // Check if already installed
  useEffect(() => {
    fetch(`${API_BASE}/api/install/status`)
      .then(r => r.json())
      .then(data => {
        if (data?.data?.installed) {
          router.replace('/');
        }
      })
      .catch(() => {})
      .finally(() => setChecking(false));
  }, [router]);

  if (checking) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50">
        <div className="w-8 h-8 border-2 border-green-600 border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  // ── Step: Database ─────────────────────────────────────────────────────────
  async function handleTestDB() {
    setError('');
    setLoading(true);
    try {
      const res = await fetch(`${API_BASE}/api/install/test-db`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(db),
      });
      const data = await res.json();
      if (!res.ok || !data?.data?.ok) {
        throw new Error(data?.message || '连接失败');
      }
      setDbTested(true);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }

  // ── Final install ──────────────────────────────────────────────────────────
  async function handleInstall() {
    if (admin.password !== admin.password_confirm) {
      setError('两次输入的密码不一致');
      return;
    }
    if (admin.password.length < 8) {
      setError('密码至少 8 位');
      return;
    }
    setError('');
    setLoading(true);
    try {
      const res = await fetch(`${API_BASE}/api/install/run`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ db, storage, site, admin: {
          username: admin.username,
          email: admin.email,
          password: admin.password,
        }}),
      });
      const data = await res.json();
      if (!res.ok) {
        throw new Error(data?.message || '安装失败');
      }
      setCurrentStep('done');
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }

  // ─── Shared input classes ──────────────────────────────────────────────────
  const inputCls = 'w-full px-4 py-2.5 rounded-lg border border-gray-200 bg-white text-gray-900 placeholder:text-gray-400 text-sm outline-none focus:ring-2 focus:ring-green-500/30 focus:border-green-500 transition-all';
  const labelCls = 'block text-sm font-medium text-gray-700 mb-1';
  const sectionTitle = 'text-base font-semibold text-gray-500 uppercase tracking-wide mb-4 mt-2';

  // ─── Step progress indicator ───────────────────────────────────────────────
  const stepIdx = STEPS.findIndex(s => s.key === currentStep);

  return (
    <div className="min-h-screen bg-gradient-to-br from-green-50 to-emerald-100 flex flex-col items-center justify-center p-4">
      {/* Card */}
      <div className="w-full max-w-lg bg-white rounded-2xl shadow-xl p-8">
        {/* Header */}
        <div className="text-center mb-8">
          <div className="inline-flex items-center justify-center w-14 h-14 rounded-2xl bg-green-100 mb-4">
            <svg className="w-8 h-8 text-green-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2}
                d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
            </svg>
          </div>
          <h1 className="text-2xl font-bold text-gray-900">CMS 安装向导</h1>
          <p className="text-gray-500 text-sm mt-1">首次运行 — 请完成以下配置</p>
        </div>

        {/* Progress steps */}
        {currentStep !== 'done' && (
          <div className="flex items-center justify-between mb-8 px-2">
            {STEPS.filter(s => s.key !== 'done').map((s, i) => {
              const active = s.key === currentStep;
              const done   = i < stepIdx;
              return (
                <div key={s.key} className="flex flex-col items-center flex-1">
                  <div className={`w-8 h-8 rounded-full flex items-center justify-center text-sm font-semibold transition-colors
                    ${done   ? 'bg-green-500 text-white' :
                      active ? 'bg-green-600 text-white ring-2 ring-green-200' :
                               'bg-gray-100 text-gray-400'}`}>
                    {done ? (
                      <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2.5} d="M5 13l4 4L19 7" />
                      </svg>
                    ) : i + 1}
                  </div>
                  <span className={`text-xs mt-1.5 font-medium
                    ${active ? 'text-green-700' : done ? 'text-green-500' : 'text-gray-400'}`}>
                    {s.label}
                  </span>
                  {i < STEPS.length - 2 && (
                    <div className={`absolute hidden`} />
                  )}
                </div>
              );
            })}
          </div>
        )}

        {/* Error banner */}
        {error && (
          <div className="mb-5 p-3.5 rounded-lg bg-red-50 border border-red-100 text-red-700 text-sm flex items-start gap-2">
            <svg className="w-4 h-4 mt-0.5 shrink-0" fill="currentColor" viewBox="0 0 20 20">
              <path fillRule="evenodd" d="M10 18a8 8 0 100-16 8 8 0 000 16zM8.707 7.293a1 1 0 00-1.414 1.414L8.586 10l-1.293 1.293a1 1 0 101.414 1.414L10 11.414l1.293 1.293a1 1 0 001.414-1.414L11.414 10l1.293-1.293a1 1 0 00-1.414-1.414L10 8.586 8.707 7.293z" clipRule="evenodd" />
            </svg>
            {error}
          </div>
        )}

        {/* ── Step: Database ───────────────────────────────────────────────── */}
        {currentStep === 'db' && (
          <div className="space-y-4">
            <p className={sectionTitle}>数据库连接</p>
            <div className="grid grid-cols-3 gap-3">
              <div className="col-span-2">
                <label className={labelCls}>主机地址</label>
                <input className={inputCls} value={db.host}
                  onChange={e => { setDb({...db, host: e.target.value}); setDbTested(false); }}
                  placeholder="localhost" />
              </div>
              <div>
                <label className={labelCls}>端口</label>
                <input className={inputCls} type="number" value={db.port}
                  onChange={e => { setDb({...db, port: Number(e.target.value)}); setDbTested(false); }}
                  placeholder="3306" />
              </div>
            </div>
            <div>
              <label className={labelCls}>数据库名</label>
              <input className={inputCls} value={db.db_name}
                onChange={e => { setDb({...db, db_name: e.target.value}); setDbTested(false); }}
                placeholder="cms" />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className={labelCls}>用户名</label>
                <input className={inputCls} value={db.user}
                  onChange={e => { setDb({...db, user: e.target.value}); setDbTested(false); }}
                  placeholder="root" />
              </div>
              <div>
                <label className={labelCls}>密码</label>
                <input className={inputCls} type="password" value={db.password}
                  onChange={e => { setDb({...db, password: e.target.value}); setDbTested(false); }}
                  placeholder="（可为空）" />
              </div>
            </div>

            <div className="flex items-center gap-3 pt-2">
              <button onClick={handleTestDB} disabled={loading}
                className="flex-1 py-2.5 rounded-lg border border-green-600 text-green-700 text-sm font-medium hover:bg-green-50 disabled:opacity-50 transition-colors">
                {loading ? '测试中…' : '测试连接'}
              </button>
              <button
                onClick={() => { setError(''); setCurrentStep('storage'); }}
                disabled={!dbTested}
                className="flex-1 py-2.5 rounded-lg bg-green-600 text-white text-sm font-semibold hover:bg-green-700 disabled:opacity-40 transition-colors">
                下一步 →
              </button>
            </div>
            {dbTested && (
              <p className="text-green-600 text-xs text-center flex items-center justify-center gap-1">
                <svg className="w-3.5 h-3.5" fill="currentColor" viewBox="0 0 20 20">
                  <path fillRule="evenodd" d="M10 18a8 8 0 100-16 8 8 0 000 16zm3.707-9.293a1 1 0 00-1.414-1.414L9 10.586 7.707 9.293a1 1 0 00-1.414 1.414l2 2a1 1 0 001.414 0l4-4z" clipRule="evenodd" />
                </svg>
                连接成功
              </p>
            )}
          </div>
        )}

        {/* ── Step: Storage ─────────────────────────────────────────────────── */}
        {currentStep === 'storage' && (
          <div className="space-y-4">
            <p className={sectionTitle}>文件存储</p>

            {/* Driver toggle */}
            <div className="flex rounded-lg border border-gray-200 overflow-hidden">
              {(['local', 's3'] as const).map(d => (
                <button key={d} onClick={() => setStorage({...storage, driver: d})}
                  className={`flex-1 py-2.5 text-sm font-medium transition-colors
                    ${storage.driver === d ? 'bg-green-600 text-white' : 'bg-white text-gray-600 hover:bg-gray-50'}`}>
                  {d === 'local' ? '📁 本地存储' : '☁️ Amazon S3'}
                </button>
              ))}
            </div>

            {storage.driver === 'local' ? (
              <div>
                <label className={labelCls}>本地存储路径</label>
                <input className={inputCls} value={storage.base_path}
                  onChange={e => setStorage({...storage, base_path: e.target.value})}
                  placeholder="./storage" />
                <p className="text-xs text-gray-400 mt-1">相对于服务启动目录</p>
              </div>
            ) : (
              <>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className={labelCls}>Bucket</label>
                    <input className={inputCls} value={storage.bucket}
                      onChange={e => setStorage({...storage, bucket: e.target.value})}
                      placeholder="my-cms-bucket" />
                  </div>
                  <div>
                    <label className={labelCls}>Region</label>
                    <input className={inputCls} value={storage.region}
                      onChange={e => setStorage({...storage, region: e.target.value})}
                      placeholder="ap-southeast-1" />
                  </div>
                </div>
                <div>
                  <label className={labelCls}>Endpoint（可选，留空用 AWS 默认）</label>
                  <input className={inputCls} value={storage.endpoint}
                    onChange={e => setStorage({...storage, endpoint: e.target.value})}
                    placeholder="https://s3.amazonaws.com" />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className={labelCls}>Access Key</label>
                    <input className={inputCls} value={storage.access_key}
                      onChange={e => setStorage({...storage, access_key: e.target.value})} />
                  </div>
                  <div>
                    <label className={labelCls}>Secret Key</label>
                    <input className={inputCls} type="password" value={storage.secret_key}
                      onChange={e => setStorage({...storage, secret_key: e.target.value})} />
                  </div>
                </div>
              </>
            )}

            <div className="flex gap-3 pt-2">
              <button onClick={() => { setError(''); setCurrentStep('db'); }}
                className="flex-1 py-2.5 rounded-lg border border-gray-200 text-gray-600 text-sm hover:bg-gray-50 transition-colors">
                ← 上一步
              </button>
              <button onClick={() => { setError(''); setCurrentStep('site'); }}
                disabled={storage.driver === 's3' && (!storage.bucket || !storage.region)}
                className="flex-1 py-2.5 rounded-lg bg-green-600 text-white text-sm font-semibold hover:bg-green-700 disabled:opacity-40 transition-colors">
                下一步 →
              </button>
            </div>
          </div>
        )}

        {/* ── Step: Site ────────────────────────────────────────────────────── */}
        {currentStep === 'site' && (
          <div className="space-y-4">
            <p className={sectionTitle}>站点配置</p>

            <div>
              <label className={labelCls}>平台根域名</label>
              <input className={inputCls} value={site.platform_domain}
                onChange={e => setSite({...site, platform_domain: e.target.value})}
                placeholder="example.com" />
              <p className="text-xs text-gray-400 mt-1">
                创作者子域名将在此域名下分配，如 alice.example.com
              </p>
            </div>

            <div>
              <label className={labelCls}>站点根 URL</label>
              <input className={inputCls} value={site.base_url}
                onChange={e => setSite({...site, base_url: e.target.value})}
                placeholder="https://example.com" />
              <p className="text-xs text-gray-400 mt-1">
                用于生成静态页面链接，请包含协议 (https://)
              </p>
            </div>

            <div>
              <label className={labelCls}>内容文件路径</label>
              <input className={inputCls} value={site.content_path}
                onChange={e => setSite({...site, content_path: e.target.value})}
                placeholder="./content-files" />
            </div>

            <div>
              <label className={labelCls}>服务端口</label>
              <input className={inputCls} type="number" value={site.port}
                onChange={e => setSite({...site, port: Number(e.target.value)})}
                placeholder="8080" />
            </div>

            <div className="flex gap-3 pt-2">
              <button onClick={() => { setError(''); setCurrentStep('storage'); }}
                className="flex-1 py-2.5 rounded-lg border border-gray-200 text-gray-600 text-sm hover:bg-gray-50 transition-colors">
                ← 上一步
              </button>
              <button
                onClick={() => { setError(''); setCurrentStep('admin'); }}
                disabled={!site.platform_domain || !site.base_url}
                className="flex-1 py-2.5 rounded-lg bg-green-600 text-white text-sm font-semibold hover:bg-green-700 disabled:opacity-40 transition-colors">
                下一步 →
              </button>
            </div>
          </div>
        )}

        {/* ── Step: Admin ───────────────────────────────────────────────────── */}
        {currentStep === 'admin' && (
          <div className="space-y-4">
            <p className={sectionTitle}>管理员账号</p>

            <div>
              <label className={labelCls}>用户名</label>
              <input className={inputCls} value={admin.username}
                onChange={e => setAdmin({...admin, username: e.target.value})}
                placeholder="admin" />
            </div>
            <div>
              <label className={labelCls}>邮箱</label>
              <input className={inputCls} type="email" value={admin.email}
                onChange={e => setAdmin({...admin, email: e.target.value})}
                placeholder="admin@example.com" />
            </div>
            <div>
              <label className={labelCls}>密码</label>
              <input className={inputCls} type="password" value={admin.password}
                onChange={e => setAdmin({...admin, password: e.target.value})}
                placeholder="至少 8 位" />
            </div>
            <div>
              <label className={labelCls}>确认密码</label>
              <input className={inputCls} type="password" value={admin.password_confirm}
                onChange={e => setAdmin({...admin, password_confirm: e.target.value})}
                placeholder="再次输入密码" />
            </div>

            {/* Install summary */}
            <div className="bg-gray-50 border border-gray-100 rounded-xl p-4 text-xs text-gray-600 space-y-1.5 mt-2">
              <p className="font-semibold text-gray-700 mb-2">安装概览</p>
              <div className="flex justify-between">
                <span className="text-gray-400">数据库</span>
                <span>{db.user}@{db.host}:{db.port}/{db.db_name}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-gray-400">存储</span>
                <span>{storage.driver === 'local' ? `本地 ${storage.base_path}` : `S3 ${storage.bucket}`}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-gray-400">平台域名</span>
                <span>{site.platform_domain || '—'}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-gray-400">端口</span>
                <span>{site.port}</span>
              </div>
            </div>

            <div className="flex gap-3 pt-2">
              <button onClick={() => { setError(''); setCurrentStep('site'); }}
                className="flex-1 py-2.5 rounded-lg border border-gray-200 text-gray-600 text-sm hover:bg-gray-50 transition-colors">
                ← 上一步
              </button>
              <button onClick={handleInstall} disabled={loading ||
                !admin.username || !admin.email || !admin.password || !admin.password_confirm}
                className="flex-1 py-2.5 rounded-lg bg-green-600 text-white text-sm font-semibold hover:bg-green-700 disabled:opacity-40 transition-colors flex items-center justify-center gap-2">
                {loading ? (
                  <>
                    <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
                    安装中…
                  </>
                ) : '🚀 开始安装'}
              </button>
            </div>
          </div>
        )}

        {/* ── Step: Done ────────────────────────────────────────────────────── */}
        {currentStep === 'done' && (
          <div className="text-center py-4">
            <div className="inline-flex items-center justify-center w-16 h-16 rounded-full bg-green-100 mb-5">
              <svg className="w-9 h-9 text-green-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2.5} d="M5 13l4 4L19 7" />
              </svg>
            </div>
            <h2 className="text-xl font-bold text-gray-900 mb-2">安装成功！</h2>
            <p className="text-gray-500 text-sm mb-6">
              配置已写入 <code className="bg-gray-100 px-1.5 py-0.5 rounded text-xs font-mono">config/config.yaml</code>。
              <br />
              请重启 CMS 服务以加载新配置。
            </p>

            <div className="bg-gray-900 text-green-400 text-xs font-mono rounded-xl p-4 text-left mb-6 space-y-1.5">
              <p><span className="text-gray-500"># 重启服务</span></p>
              <p>./cms-server</p>
              <p className="mt-2"><span className="text-gray-500"># 或使用 systemd</span></p>
              <p>systemctl restart cms</p>
            </div>

            <div className="p-4 bg-amber-50 border border-amber-200 rounded-xl text-amber-700 text-xs text-left">
              <p className="font-semibold mb-1">⚠️ 注意</p>
              <p>服务重启后，请使用管理员账号 <strong>{admin.email}</strong> 登录。安装向导在重启后将不再可访问。</p>
            </div>
          </div>
        )}
      </div>

      <p className="mt-6 text-gray-400 text-xs">
        CMS Install Wizard · {new Date().getFullYear()}
      </p>
    </div>
  );
}
