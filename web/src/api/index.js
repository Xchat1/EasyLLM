import axios from 'axios'

const api = axios.create({
  baseURL: '/api/v1',
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

const longApi = axios.create({
  baseURL: '/api/v1',
  timeout: 660000,
  headers: {
    'Content-Type': 'application/json'
  }
})

function attachToken(config) {
  const token = localStorage.getItem('easyllm_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
}

api.interceptors.request.use(attachToken)
longApi.interceptors.request.use(attachToken)

function handleResponseError(error) {
  if (error.response?.status === 401) {
    const path = window.location.pathname
    if (path !== '/login') {
      localStorage.removeItem('easyllm_token')
      window.location.href = '/login'
    }
  }
  const message = error.response?.data?.error || error.message || 'Unknown error'
  return Promise.reject(new Error(message))
}

longApi.interceptors.response.use(response => response.data, handleResponseError)
api.interceptors.response.use(response => response.data, handleResponseError)

// Auth API (uses raw axios to avoid redirect loops)
const rawApi = axios.create({ baseURL: '/api/v1', timeout: 10000, headers: { 'Content-Type': 'application/json' } })

export const authAPI = {
  check: () => rawApi.get('/auth/check').then(r => r.data),
  login: (password) => rawApi.post('/auth/login', { password }).then(r => r.data),
  setup: (password) => rawApi.post('/auth/setup', { password }).then(r => r.data),
  enable: (data) => rawApi.post('/auth/enable', data).then(r => r.data),
  disable: (data) => rawApi.post('/auth/disable', data).then(r => r.data),
  logout: () => api.post('/auth/logout'),
  changePassword: (old_password, new_password) => api.post('/auth/change-password', { old_password, new_password }),
}

// OpenAI API
export const openaiAPI = {
  list: (params = {}) => api.get('/openai/accounts', { params }),
  exportJSON: () => api.get('/openai/export'),
  detectLocalCodex: () => longApi.post('/openai/detect-local-codex'),
  refreshAll: () => longApi.post('/openai/accounts/refresh-all'),
  generateOAuthUrl: (data) => api.post('/openai/oauth/generate-url', data),
  getOAuthSession: (id) => api.get(`/openai/oauth/sessions/${id}`),
  cancelOAuthSession: (id) => api.delete(`/openai/oauth/sessions/${id}`),
  exchangeOAuthCode: (data) => api.post('/openai/oauth/exchange-code', data),
  add: (data) => api.post('/openai/accounts', data),
  update: (id, data) => api.put(`/openai/accounts/${id}`, data),
  delete: (id) => api.delete(`/openai/accounts/${id}`),
  deleteMany: (ids) => api.delete('/openai/accounts', { data: { ids } }),
  // API account test
  testAPIAccount: (id) => api.post(`/openai/api-accounts/${id}/test`),
  // Codex
  listCodex: () => api.get('/openai/codex/accounts'),
  addCodex: (data) => api.post('/openai/codex/accounts', data),
  updateCodex: (id, data) => api.put(`/openai/codex/accounts/${id}`, data),
  deleteCodex: (id) => api.delete(`/openai/codex/accounts/${id}`),
  toggleCodex: (id) => api.post(`/openai/codex/accounts/${id}/toggle`),
  getCodexPool: () => api.get('/openai/codex/pool'),
  refreshCodexPool: () => api.post('/openai/codex/pool/refresh'),
  getCodexCalls: () => api.get('/openai/codex/calls'),
  clearCodexCalls: () => api.delete('/openai/codex/calls'),
  getAvailableModels: (refresh = false) =>
    api.get('/openai/available-models', { params: refresh ? { refresh: '1' } : {} }),
}

// Settings API
export const settingsAPI = {
  get: () => api.get('/settings'),
  update: (data) => api.put('/settings', data),
  getSwitches: () => api.get('/settings/switches'),
  updateSwitches: (data) => api.put('/settings/switches', data),
  getIPBlacklist: () => api.get('/settings/ip-blacklist'),
  updateIPBlacklist: (data) => api.put('/settings/ip-blacklist', data),
  getProxy: () => api.get('/settings/proxy'),
  updateProxy: (data) => api.put('/settings/proxy', data),
  getDatabase: () => api.get('/settings/database'),
  updateDatabase: (data) => api.put('/settings/database', data),
  getQuotaCheck: () => api.get('/settings/quota-check'),
  updateQuotaCheck: (data) => api.put('/settings/quota-check', data),
  runQuotaCheck: () => longApi.post('/openai/accounts/fetch-quotas', { ids: [] }),
  health: () => api.get('/health'),
  systemInfo: () => api.get('/system/info'),
  apiServerStatus: () => api.get('/api-server/status'),
}

// Relay Config API
export const relayAPI = {
  getConfig: () => api.get('/relay/config'),
  updateConfig: (data) => api.put('/relay/config', data),
  clearSessions: () => api.post('/relay/sessions/clear'),
  getSessionStats: () => api.get('/relay/sessions/stats'),
  getUsage: () => api.get('/relay/usage'),
  getLogs: (limit = 100) => api.get('/relay/logs', { params: { limit } }),
  clearLogs: () => api.delete('/relay/logs'),
  injectCodex: (data) => api.post('/relay/inject-codex', data),
}

// Antigravity API
export const antigravityAPI = {
  list: () => api.get('/antigravity/accounts'),
  get: (id) => api.get(`/antigravity/accounts/${id}`),
  add: (data) => api.post('/antigravity/accounts', data),
  update: (id, data) => api.put(`/antigravity/accounts/${id}`, data),
  delete: (id) => api.delete(`/antigravity/accounts/${id}`),
  deleteMany: (ids) => api.delete('/antigravity/accounts', { data: { ids } }),
  activate: (id) => api.post(`/antigravity/accounts/${id}/activate`),
  refresh: (id) => longApi.post(`/antigravity/accounts/${id}/refresh`),
  refreshAll: () => longApi.post('/antigravity/accounts/refresh-all'),
  wakeup: (id, data = {}) => longApi.post(`/antigravity/accounts/${id}/wakeup`, data),
  detectLocalAgy: () => longApi.post('/antigravity/detect-local-agy'),
  // OAuth
  startOAuth: () => api.post('/antigravity/oauth/start'),
  completeOAuth: (data) => longApi.post('/antigravity/oauth/complete', data),
  submitCallback: (data) => api.post('/antigravity/oauth/submit-callback', data),
  cancelOAuth: (data) => api.post('/antigravity/oauth/cancel', data),
  // Import/Export
  importAccounts: (data) => api.post('/antigravity/accounts/import', data),
  exportJSON: () => api.get('/antigravity/accounts/export'),
}

// Cursor API
export const cursorAPI = {
  list: () => api.get('/cursor/accounts'),
  get: (id) => api.get(`/cursor/accounts/${id}`),
  add: (data) => api.post('/cursor/accounts', data),
  update: (id, data) => api.put(`/cursor/accounts/${id}`, data),
  delete: (id) => api.delete(`/cursor/accounts/${id}`),
  deleteMany: (ids) => api.delete('/cursor/accounts', { data: { ids } }),
  activate: (id) => api.post(`/cursor/accounts/${id}/activate`),
  refresh: (id) => longApi.post(`/cursor/accounts/${id}/refresh`),
  refreshAll: () => longApi.post('/cursor/accounts/refresh-all'),
  wakeup: (id) => longApi.post(`/cursor/accounts/${id}/wakeup`),
  detectLocal: () => longApi.post('/cursor/detect-local'),
  importAccounts: (data) => api.post('/cursor/accounts/import', data),
  exportJSON: () => api.get('/cursor/accounts/export'),
}

// Kiro API
export const kiroAPI = {
  list: () => api.get('/kiro/accounts'),
  get: (id) => api.get(`/kiro/accounts/${id}`),
  add: (data) => api.post('/kiro/accounts', data),
  update: (id, data) => api.put(`/kiro/accounts/${id}`, data),
  delete: (id) => api.delete(`/kiro/accounts/${id}`),
  deleteMany: (ids) => api.delete('/kiro/accounts', { data: { ids } }),
  activate: (id) => api.post(`/kiro/accounts/${id}/activate`),
  refresh: (id) => longApi.post(`/kiro/accounts/${id}/refresh`),
  refreshAll: () => longApi.post('/kiro/accounts/refresh-all'),
  wakeup: (id) => longApi.post(`/kiro/accounts/${id}/wakeup`),
  detectLocal: () => longApi.post('/kiro/detect-local'),
  importAccounts: (data) => api.post('/kiro/accounts/import', data),
  exportJSON: () => api.get('/kiro/accounts/export'),
}

export { longApi }
export default api
