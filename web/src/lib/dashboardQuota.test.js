import test from 'node:test'
import assert from 'node:assert/strict'
import { compareQuotaRemaining, getCodexDashboardQuota, quotaRefreshProblem } from './dashboardQuota.js'

test('weekly-only Codex accounts use weekly remaining quota and its actual reset time', () => {
  const quota = getCodexDashboardQuota({ quota_7d_used_percent: 7, quota_7d_reset_seconds: 3600, quota_updated_at: '2026-10-16T06:00:00Z' })
  assert.equal(quota.primaryPct, 93)
  assert.equal(quota.primary.key, 'weekly')
  assert.equal(quota.primary.resetAt, '2026-10-16T07:00:00.000Z')
  assert.equal(quota.windows.length, 1)
  assert.equal(quota.statusType, 'success')
})

test('a returned short window is retained and only exhausted windows are named', () => {
  const quota = getCodexDashboardQuota({ quota_7d_used_percent: 20, quota_5h_used_percent: 100 })
  assert.equal(quota.primaryPct, 80)
  assert.equal(quota.windows.length, 2)
  assert.equal(quota.statusLabel, '额度用尽')
  assert.equal(quota.statusMessage, '5h 额度已用尽')
})

test('missing quota never becomes a full or exhausted meter', () => {
  const quota = getCodexDashboardQuota({ _quota_http_status: 200, quota_total: 100, quota_used: 0 })
  assert.equal(quota.primary, null)
  assert.equal(quota.primaryPct, null)
  assert.equal(quota.statusLabel, '未返回')
  assert.equal(quota.statusType, 'neutral')
  assert.equal(getCodexDashboardQuota({ quota_7d_used_percent: 'invalid' }).windows.length, 0)
})

test('API accounts do not display cached OAuth limits', () => {
  const quota = getCodexDashboardQuota({ account_type: 'api', quota_7d_used_percent: 20 })
  assert.equal(quota.primary, null)
  assert.equal(quota.statusLabel, 'API 账号')
  assert.equal(quota.statusType, 'neutral')
})

test('quota and authorization failures override cached positive quota', () => {
  assert.equal(getCodexDashboardQuota({ quota_7d_used_percent: 7, _quota_http_status: 401 }).statusLabel, '需登录')
  assert.equal(getCodexDashboardQuota({ quota_7d_used_percent: 7, _quota_http_status: 503 }).statusType, 'danger')
  assert.equal(getCodexDashboardQuota({ quota_7d_used_percent: 100 }).statusMessage, '周额度已用尽')
})

test('quota sorting places unknown values last, preserving real zero percentages', () => {
  const accounts = [{ primaryPct: null }, { primaryPct: 93 }, { primaryPct: 0 }]
  assert.deepEqual(accounts.toSorted((a, b) => compareQuotaRemaining(a, b, 'asc')).map(a => a.primaryPct), [0, 93, null])
  assert.deepEqual(accounts.toSorted(compareQuotaRemaining).map(a => a.primaryPct), [93, 0, null])
})

test('batch quota refresh does not treat partial failures or forbidden accounts as success', () => {
  assert.equal(quotaRefreshProblem({ success: 2, failed: 0 }), '')
  assert.ok(quotaRefreshProblem({ success: 1, failed: 1 }))
  assert.ok(quotaRefreshProblem({ success: true, updated: 1, failed: 1 }))
  assert.ok(quotaRefreshProblem({ success: 1, failed: 0, results: [{ success: true, is_forbidden: true }] }))
  assert.ok(quotaRefreshProblem({ results: [{ success: false }] }))
})
