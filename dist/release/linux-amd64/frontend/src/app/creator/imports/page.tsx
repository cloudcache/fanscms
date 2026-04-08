'use client';

import { useEffect, useMemo, useState } from 'react';
import { api, ApiError } from '@/lib/api';
import type { ApiResponse, ImportJob } from '@/types';
import {
  AlertCircle,
  CheckCircle2,
  Eye,
  FileUp,
  Loader2,
  Play,
  RefreshCw,
  RotateCcw,
  ScanSearch,
  SquareX,
} from 'lucide-react';

type SourceType = 'hugo' | 'ghost' | 'wordpress';

function parseJSON(raw?: string | null): Record<string, unknown> | null {
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

function formatTime(ts?: string) {
  if (!ts) return '-';
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return ts;
  return d.toLocaleString();
}

function statusClass(status: string) {
  switch (status) {
    case 'completed':
      return 'bg-green-100 text-green-700';
    case 'failed':
    case 'preflight_failed':
      return 'bg-red-100 text-red-700';
    case 'running':
    case 'preflight_running':
      return 'bg-blue-100 text-blue-700';
    case 'canceled':
    case 'rolled_back':
      return 'bg-amber-100 text-amber-700';
    default:
      return 'bg-gray-100 text-gray-700';
  }
}

export default function CreatorImportsPage() {
  const [jobs, setJobs] = useState<ImportJob[]>([]);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [busyJobID, setBusyJobID] = useState<number | null>(null);

  const [sourceType, setSourceType] = useState<SourceType>('hugo');
  const [file, setFile] = useState<File | null>(null);
  const [statusFilter, setStatusFilter] = useState('');

  const [navigationMode, setNavigationMode] = useState<'replace' | 'append' | 'skip'>('replace');
  const [slugStrategy, setSlugStrategy] = useState<'suffix' | 'skip' | 'overwrite'>('suffix');
  const [languageStrategy, setLanguageStrategy] = useState<'keep_source' | 'map' | 'default'>('keep_source');
  const [defaultLanguage, setDefaultLanguage] = useState('zh');
  const [languageMapText, setLanguageMapText] = useState('{"zh-cn":"zh","en":"en"}');
  const [dryRun, setDryRun] = useState(false);

  const [feedback, setFeedback] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const [preflightMap, setPreflightMap] = useState<Record<number, Record<string, unknown>>>({});
  const [reportData, setReportData] = useState<Record<string, unknown> | null>(null);
  const [reportOpen, setReportOpen] = useState(false);

  async function fetchJobs() {
    setLoading(true);
    setError(null);
    try {
      const res = (await api.creatorImportListJobs({
        page: 1,
        per_page: 50,
        status: statusFilter || undefined,
      })) as ApiResponse<ImportJob[]>;
      setJobs(res.data || []);
    } catch (err) {
      console.error('load import jobs failed', err);
      setError('加载导入任务失败');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    fetchJobs();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [statusFilter]);

  const sortedJobs = useMemo(() => {
    return [...jobs].sort((a, b) => b.id - a.id);
  }, [jobs]);

  async function createJobFromUpload() {
    if (!file) {
      setError('请先选择导入文件');
      return;
    }
    setSubmitting(true);
    setError(null);
    setFeedback(null);
    try {
      const up = await api.creatorImportUpload(file, sourceType);
      const artifactID = up.data?.id;
      if (!artifactID) throw new Error('上传成功但未返回 artifact_id');

      await api.creatorImportCreateJob({
        source_type: sourceType,
        source_mode: 'upload_file',
        artifact_id: artifactID,
        options: {
          navigation_mode: navigationMode,
          slug_strategy: slugStrategy,
          language_strategy: languageStrategy,
          default_language: defaultLanguage,
        },
      });

      setFeedback('导入任务已创建');
      setFile(null);
      fetchJobs();
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '创建导入任务失败';
      setError(msg);
    } finally {
      setSubmitting(false);
    }
  }

  async function handlePreflight(jobID: number) {
    setBusyJobID(jobID);
    setError(null);
    setFeedback(null);
    try {
      const res = await api.creatorImportPreflight(jobID, {
        scan_navigation: true,
        scan_media_links: true,
        scan_shortcodes: true,
      });
      setPreflightMap((prev) => ({ ...prev, [jobID]: res.data || {} }));
      setFeedback(`任务 #${jobID} 预检完成`);
      fetchJobs();
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '预检失败';
      setError(msg);
    } finally {
      setBusyJobID(null);
    }
  }

  function getConfirmToken(job: ImportJob) {
    const fromPreflight = preflightMap[job.id]?.confirm_token;
    if (typeof fromPreflight === 'string' && fromPreflight) return fromPreflight;
    const summary = parseJSON(job.summary_json);
    const fromSummary = summary?.confirm_token;
    if (typeof fromSummary === 'string' && fromSummary) return fromSummary;
    return '';
  }

  function parseLanguageMap() {
    if (languageStrategy !== 'map') return undefined;
    try {
      const val = JSON.parse(languageMapText) as Record<string, string>;
      return val;
    } catch {
      return null;
    }
  }

  async function handleExecute(job: ImportJob) {
    const token = getConfirmToken(job);
    if (!token) {
      setError(`任务 #${job.id} 缺少 confirm_token，请先执行预检`);
      return;
    }
    const languageMap = parseLanguageMap();
    if (languageMap === null) {
      setError('语言映射 JSON 格式无效');
      return;
    }

    setBusyJobID(job.id);
    setError(null);
    setFeedback(null);
    try {
      await api.creatorImportExecute(job.id, {
        confirm_token: token,
        navigation_mode: navigationMode,
        slug_strategy: slugStrategy,
        language_strategy: languageStrategy,
        default_language: defaultLanguage,
        language_map: languageMap,
        import_comments: false,
        import_authors: 'map_to_current',
        dry_run: dryRun,
      });
      setFeedback(`任务 #${job.id} 执行已提交`);
      fetchJobs();
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '执行导入失败';
      setError(msg);
    } finally {
      setBusyJobID(null);
    }
  }

  async function handleCancel(jobID: number) {
    setBusyJobID(jobID);
    setError(null);
    setFeedback(null);
    try {
      await api.creatorImportCancel(jobID);
      setFeedback(`任务 #${jobID} 已取消`);
      fetchJobs();
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '取消任务失败';
      setError(msg);
    } finally {
      setBusyJobID(null);
    }
  }

  async function handleRollback(jobID: number) {
    setBusyJobID(jobID);
    setError(null);
    setFeedback(null);
    try {
      await api.creatorImportRollback(jobID, 'strict', 'manual rollback from UI');
      setFeedback(`任务 #${jobID} 已回滚`);
      fetchJobs();
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '回滚失败';
      setError(msg);
    } finally {
      setBusyJobID(null);
    }
  }

  async function handleViewReport(jobID: number) {
    setBusyJobID(jobID);
    setError(null);
    setFeedback(null);
    try {
      const res = await api.creatorImportGetReport(jobID);
      setReportData(res.data || {});
      setReportOpen(true);
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '获取报告失败';
      setError(msg);
    } finally {
      setBusyJobID(null);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-text">内容导入</h1>
        <p className="text-sm text-text-muted mt-1">支持 Hugo / Ghost / WordPress，按任务执行预检、导入与回滚。</p>
      </div>

      <div className="bg-white border border-border rounded-xl p-4">
        <h2 className="text-base font-semibold text-text mb-3">创建导入任务</h2>
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3">
          <div>
            <label className="block text-xs text-text-muted mb-1">来源类型</label>
            <select
              value={sourceType}
              onChange={(e) => setSourceType(e.target.value as SourceType)}
              className="w-full h-9 px-3 rounded-lg border border-border text-sm"
            >
              <option value="hugo">hugo</option>
              <option value="ghost">ghost</option>
              <option value="wordpress">wordpress</option>
            </select>
          </div>
          <div>
            <label className="block text-xs text-text-muted mb-1">导航策略</label>
            <select
              value={navigationMode}
              onChange={(e) => setNavigationMode(e.target.value as 'replace' | 'append' | 'skip')}
              className="w-full h-9 px-3 rounded-lg border border-border text-sm"
            >
              <option value="replace">replace</option>
              <option value="append">append</option>
              <option value="skip">skip</option>
            </select>
          </div>
          <div>
            <label className="block text-xs text-text-muted mb-1">Slug 策略</label>
            <select
              value={slugStrategy}
              onChange={(e) => setSlugStrategy(e.target.value as 'suffix' | 'skip' | 'overwrite')}
              className="w-full h-9 px-3 rounded-lg border border-border text-sm"
            >
              <option value="suffix">suffix</option>
              <option value="skip">skip</option>
              <option value="overwrite">overwrite</option>
            </select>
          </div>
          <div>
            <label className="block text-xs text-text-muted mb-1">语言策略</label>
            <select
              value={languageStrategy}
              onChange={(e) => setLanguageStrategy(e.target.value as 'keep_source' | 'map' | 'default')}
              className="w-full h-9 px-3 rounded-lg border border-border text-sm"
            >
              <option value="keep_source">keep_source</option>
              <option value="map">map</option>
              <option value="default">default</option>
            </select>
          </div>
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3 mt-3">
          <div>
            <label className="block text-xs text-text-muted mb-1">默认语言</label>
            <input
              value={defaultLanguage}
              onChange={(e) => setDefaultLanguage(e.target.value)}
              className="w-full h-9 px-3 rounded-lg border border-border text-sm"
              placeholder="例如 zh"
            />
          </div>
          <div className="flex items-end">
            <label className="inline-flex items-center gap-2 text-sm text-text-secondary">
              <input type="checkbox" checked={dryRun} onChange={(e) => setDryRun(e.target.checked)} />
              执行时使用 dry_run
            </label>
          </div>
        </div>
        {languageStrategy === 'map' && (
          <div className="mt-3">
            <label className="block text-xs text-text-muted mb-1">语言映射 JSON</label>
            <textarea
              value={languageMapText}
              onChange={(e) => setLanguageMapText(e.target.value)}
              rows={3}
              className="w-full px-3 py-2 rounded-lg border border-border text-sm font-mono"
              placeholder='{"zh-cn":"zh","en":"en"}'
            />
          </div>
        )}
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <input
            type="file"
            accept=".zip,.json,.xml"
            onChange={(e) => setFile(e.target.files?.[0] || null)}
            className="text-sm"
          />
          <button
            onClick={createJobFromUpload}
            disabled={submitting}
            className="inline-flex items-center gap-1.5 px-4 py-2 text-sm rounded-lg bg-primary text-white disabled:opacity-50"
          >
            {submitting ? <Loader2 size={14} className="animate-spin" /> : <FileUp size={14} />}
            上传并创建任务
          </button>
        </div>
      </div>

      <div className="bg-white border border-border rounded-xl p-4">
        <div className="flex items-center justify-between mb-3">
          <h2 className="text-base font-semibold text-text">导入任务</h2>
          <div className="flex items-center gap-2">
            <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} className="h-9 px-3 rounded-lg border border-border text-sm">
              <option value="">全部状态</option>
              <option value="draft">draft</option>
              <option value="ready">ready</option>
              <option value="running">running</option>
              <option value="completed">completed</option>
              <option value="failed">failed</option>
              <option value="canceled">canceled</option>
              <option value="rolled_back">rolled_back</option>
            </select>
            <button onClick={fetchJobs} className="inline-flex items-center gap-1 px-3 py-2 text-sm rounded-lg border border-border hover:bg-bg-secondary">
              <RefreshCw size={14} />
              刷新
            </button>
          </div>
        </div>

        {loading ? (
          <div className="py-10 text-center text-text-muted">
            <Loader2 size={18} className="inline animate-spin mr-2" />
            加载中...
          </div>
        ) : sortedJobs.length === 0 ? (
          <div className="py-10 text-center text-text-muted">暂无导入任务</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border text-left">
                  <th className="py-2 pr-3">ID</th>
                  <th className="py-2 pr-3">来源</th>
                  <th className="py-2 pr-3">状态</th>
                  <th className="py-2 pr-3">创建时间</th>
                  <th className="py-2 pr-3">错误</th>
                  <th className="py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {sortedJobs.map((job) => {
                  const token = getConfirmToken(job);
                  return (
                    <tr key={job.id} className="border-b border-border-light align-top">
                      <td className="py-2 pr-3 font-mono text-xs">#{job.id}</td>
                      <td className="py-2 pr-3">
                        <div>{job.source_type}</div>
                        <div className="text-xs text-text-muted">{job.source_mode}</div>
                      </td>
                      <td className="py-2 pr-3">
                        <span className={`inline-flex px-2 py-0.5 rounded-full text-xs ${statusClass(job.status)}`}>{job.status}</span>
                      </td>
                      <td className="py-2 pr-3 text-xs text-text-secondary">{formatTime(job.created_at)}</td>
                      <td className="py-2 pr-3 text-xs text-red-600 max-w-[260px] break-all">{job.error_message || '-'}</td>
                      <td className="py-2 text-right">
                        <div className="inline-flex flex-wrap justify-end gap-1.5">
                          <button
                            onClick={() => handlePreflight(job.id)}
                            disabled={busyJobID === job.id}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded border border-border text-xs hover:bg-bg-secondary disabled:opacity-50"
                          >
                            {busyJobID === job.id ? <Loader2 size={12} className="animate-spin" /> : <ScanSearch size={12} />}
                            预检
                          </button>
                          <button
                            onClick={() => handleExecute(job)}
                            disabled={busyJobID === job.id || !token}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded border border-border text-xs hover:bg-bg-secondary disabled:opacity-50"
                            title={token ? '执行导入' : '请先预检获取确认 token'}
                          >
                            <Play size={12} />
                            执行
                          </button>
                          <button
                            onClick={() => handleViewReport(job.id)}
                            disabled={busyJobID === job.id}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded border border-border text-xs hover:bg-bg-secondary disabled:opacity-50"
                          >
                            <Eye size={12} />
                            报告
                          </button>
                          <button
                            onClick={() => handleCancel(job.id)}
                            disabled={busyJobID === job.id}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded border border-border text-xs hover:bg-bg-secondary disabled:opacity-50"
                          >
                            <SquareX size={12} />
                            取消
                          </button>
                          <button
                            onClick={() => handleRollback(job.id)}
                            disabled={busyJobID === job.id}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded border border-border text-xs hover:bg-bg-secondary disabled:opacity-50"
                          >
                            <RotateCcw size={12} />
                            回滚
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {feedback && (
        <div className="rounded-lg border border-green-200 bg-green-50 px-4 py-2 text-sm text-green-700 flex items-center gap-2">
          <CheckCircle2 size={16} />
          {feedback}
        </div>
      )}
      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-sm text-red-700 flex items-center gap-2">
          <AlertCircle size={16} />
          {error}
        </div>
      )}

      {reportOpen && (
        <div className="fixed inset-0 bg-black/40 z-50 flex items-center justify-center" onClick={() => setReportOpen(false)}>
          <div
            className="bg-white rounded-xl border border-border w-full max-w-3xl max-h-[85vh] overflow-auto p-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between mb-3">
              <h3 className="text-base font-semibold text-text">导入报告</h3>
              <button onClick={() => setReportOpen(false)} className="px-3 py-1.5 text-sm rounded border border-border hover:bg-bg-secondary">
                关闭
              </button>
            </div>
            <pre className="text-xs bg-bg-secondary rounded-lg p-3 overflow-auto">
              {JSON.stringify(reportData, null, 2)}
            </pre>
          </div>
        </div>
      )}
    </div>
  );
}

