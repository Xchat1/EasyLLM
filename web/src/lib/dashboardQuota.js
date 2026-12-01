function remainingPercent(used) {
  if (used == null || used === '' || typeof used === 'boolean') return null
  const value = Number(used)
  return Number.isFinite(value) ? Math.round(Math.max(0, Math.min(100, 100 - value))) : null
}

function resetTimestamp(seconds, updatedAt) {
  if (seconds == null || seconds === '' || !updatedAt) return ''
  const value = Number(seconds)
  const updated = Date.parse(updatedAt)
  if (!Number.isFinite(value) || value < 0 || !Number.isFinite(updated)) return ''
  return new Date(updated + value * 1000).toISOString()
}

export function getCodexDashboardQuota(account, now = Date.now()) {
  const isAPI = account.account_type === 'api'
  const windows = []
  if (!isAPI) {
    for (const [key, label, used, seconds] of [
      ['weekly', '周额度', account.quota_7d_used_percent, account.quota_7d_reset_seconds],
      ['short', '5h 额度', account.quota_5h_used_percent, account.quota_5h_reset_seconds],
    ]) {
      const percentage = remainingPercent(used)
      if (percentage != null) windows.push({ key, label, percentage, resetAt: resetTimestamp(seconds, account.quota_updated_at) })
    }
  }

  const primary = windows[0] || null
  const httpStatus = Number(account._quota_http_status)
  let statusType = isAPI || !primary ? 'neutral' : 'success'
  let statusLabel = isAPI ? 'API 账号' : primary ? '正常' : '未查询'
  let statusMessage = isAPI ? '额度与账单由上游服务提供' : primary ? '额度已查询' : '尚无可用的额度数据'
  if (account.status === 'reauth_required' || httpStatus === 401) {
    statusType = 'danger'
    statusLabel = '需登录'
    statusMessage = '授权已失效，请重新登录'
  } else if (account.quota_is_forbidden || httpStatus === 402 || httpStatus === 403) {
    statusType = 'danger'
    statusLabel = '受限'
    statusMessage = account._quota_error || '账号访问受限'
  } else if (httpStatus >= 400 || account.status === 'error') {
    statusType = 'danger'
    statusLabel = '查询失败'
    statusMessage = account._quota_error || `额度查询异常${httpStatus >= 400 ? ` (HTTP ${httpStatus})` : ''}`
  } else if (!isAPI && account.expires_at && Date.parse(account.expires_at) < now) {
    statusType = 'warning'
    statusLabel = '待刷新'
    statusMessage = '授权已过期，请刷新账号'
  } else if (windows.some(window => window.percentage === 0)) {
    statusType = 'warning'
    statusLabel = '额度用尽'
    statusMessage = windows.filter(window => window.percentage === 0).map(window => `${window.label}已用尽`).join('、')
  } else if (!isAPI && !primary && httpStatus === 200) {
    statusLabel = '未返回'
    statusMessage = '上游未返回可用的额度窗口'
  }

  return { isAPI, windows, primary, primaryPct: primary?.percentage ?? null, statusType, statusLabel, statusMessage }
}

// Missing quota is unknown, rather than an exhausted allowance, in either order.
export function compareQuotaRemaining(a, b, direction = 'desc') {
  const left = a.primaryPct
  const right = b.primaryPct
  if (left == null && right == null) return 0
  if (left == null) return 1
  if (right == null) return -1
  return direction === 'asc' ? left - right : right - left
}

// Batch endpoints can return HTTP 200 while individual accounts fail.
export function quotaRefreshProblem(result) {
  if (result?.results?.some(account => account.is_forbidden)) return '部分账号访问受限'
  if (Number(result?.failed) > 0 || result?.success === false || result?.results?.some(account => account.success === false)) {
    return result.error || '部分账号未能更新，请查看账号状态'
  }
  return ''
}
