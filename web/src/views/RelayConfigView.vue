<template>
  <div class="p-6 space-y-6">
    <section class="rounded-3xl border border-gray-800 bg-gradient-to-br from-slate-200/10 via-gray-200/5 to-gray-950 p-6">
      <div class="flex items-center gap-3 mb-2">
        <span class="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-blue-500/20 text-blue-400 text-xl border border-blue-500/30">
          🔄
        </span>
        <h1 class="text-2xl font-bold text-white">Relay 反向代理配置</h1>
      </div>
      <p class="max-w-3xl text-sm leading-relaxed text-gray-300">
        对接任意 OpenAI 兼容上游服务商（DeepSeek、Mistral、OpenRouter、Kimi 等），通过内置 Responses 协议转换，让 Codex 客户端自动轮询调度。
      </p>
    </section>

    <div v-if="loading" class="card p-5 text-center text-gray-400">
      加载中...
    </div>

    <div v-else class="space-y-6">

      <!-- ── 上游渠道 ─────────────────────────────────────────── -->
      <section class="card p-5 space-y-4">
        <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3 border-b border-gray-800/80 pb-4">
          <div>
            <h2 class="text-lg font-bold text-white flex items-center gap-2">
              <span>🌐</span> 上游渠道
            </h2>
            <p class="mt-1 text-xs text-gray-400">配置第三方模型服务源，支持多渠道负载均衡与故障分流。</p>
          </div>
          <div class="flex items-center gap-2.5">
            <select v-model="upstreamStrategy" class="input input-sm w-36">
              <option value="round_robin">轮询（Round Robin）</option>
            </select>
            <button class="btn btn-sm btn-primary" @click="openAddUpstream">+ 添加渠道</button>
          </div>
        </div>

        <!-- 渠道列表 -->
        <div v-if="upstreams.length === 0" class="text-center py-8 text-gray-500 text-sm border border-dashed border-gray-800 rounded-xl space-y-2">
          <div>暂无上游渠道</div>
          <button class="btn btn-sm btn-secondary" @click="openAddUpstream">+ 添加第一个渠道</button>
        </div>
        <div v-else class="space-y-2.5">
          <div
            v-for="(u, idx) in upstreams"
            :key="u.id"
            class="flex items-center justify-between p-3 rounded-xl border border-gray-800/80 bg-gray-950/60 hover:border-gray-700 transition-colors"
            :class="{ 'opacity-60': !u.enabled }"
          >
            <div class="flex items-center gap-3 min-w-0 flex-1">
              <label class="relative inline-flex items-center cursor-pointer shrink-0" :title="u.enabled ? '点击禁用' : '点击启用'">
                <input type="checkbox" v-model="upstreams[idx].enabled" class="sr-only peer" />
                <div class="w-8 h-4.5 bg-gray-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-gray-300 after:border after:rounded-full after:h-3.5 after:w-3.5 after:transition-all peer-checked:bg-blue-600"></div>
              </label>

              <div class="h-8 w-8 shrink-0 rounded-lg bg-gray-800/80 border border-gray-700/60 flex items-center justify-center text-xs shadow-sm">
                🌐
              </div>

              <div class="min-w-0 flex-1 flex flex-col sm:flex-row sm:items-center sm:gap-3">
                <span class="text-sm font-semibold text-white truncate max-w-[160px]">{{ u.name || '未命名渠道' }}</span>
                <span class="text-xs px-2 py-0.5 rounded-md bg-gray-900 border border-gray-800 text-gray-400 font-mono truncate max-w-[260px]" :title="u.upstream_url">{{ u.upstream_url }}</span>
                <span class="text-xs shrink-0 font-medium" :class="u.api_key ? 'text-emerald-400' : 'text-amber-400'">
                  {{ u.api_key ? '✓ 已配置 Key' : '⚠️ 未配置 Key' }}
                </span>
              </div>
            </div>

            <div class="flex items-center gap-1.5 shrink-0 ml-3">
              <button class="btn btn-sm btn-secondary" @click="editUpstream(idx)">编辑</button>
              <button class="btn btn-sm btn-secondary hover:!bg-red-500/20 hover:!border-red-500/40 hover:!text-red-300" @click="removeUpstream(idx)">删除</button>
            </div>
          </div>
        </div>

        <!-- 内联添加/编辑表单 -->
        <div v-if="editForm.open" class="upstream-form space-y-4">
          <div class="flex items-center justify-between mb-1">
            <h3 class="text-sm font-semibold text-white">{{ editForm.isNew ? '添加渠道' : '编辑渠道' }}</h3>
            <button class="text-gray-500 hover:text-white text-lg leading-none" @click="closeEditForm">✕</button>
          </div>

          <div class="grid gap-4 md:grid-cols-2">
            <div>
              <label class="label">渠道名称</label>
              <input v-model="editForm.data.name" type="text" class="input" placeholder="如：DeepSeek 主力" />
            </div>
            <div>
              <label class="label">提供商快选</label>
              <select v-model="editForm.selectedProvider" class="input" @change="applyProvider">
                <option value="custom">自定义</option>
                <option value="openai">OpenAI</option>
                <option value="deepseek">DeepSeek</option>
                <option value="kimi">Kimi (Moonshot)</option>
                <option value="qwen">Qwen (DashScope)</option>
                <option value="openrouter">OpenRouter</option>
                <option value="mistral">Mistral</option>
                <option value="groq">Groq</option>
                <option value="xai">xAI (Grok)</option>
                <option value="codestral">Codestral</option>
                <option value="xiaomi">Xiaomi (MiMo)</option>
                <option value="antigravity">Antigravity (Google Cloud Code)</option>
              </select>
            </div>
          </div>

          <div class="grid gap-4 md:grid-cols-2">
            <div>
              <label class="label">上游 Base URL</label>
              <input v-model="editForm.data.upstream_url" type="text" class="input" placeholder="https://api.openai.com/v1" />
            </div>
            <div>
              <label class="label">API Key</label>
              <input v-model="editForm.data.api_key" type="password" class="input" placeholder="sk-..." />
            </div>
          </div>

          <div class="grid gap-4 md:grid-cols-2">
            <div>
              <label class="label">认证请求头 <span class="text-gray-600 font-normal">（默认 Authorization）</span></label>
              <input v-model="editForm.data.auth_header" type="text" class="input" placeholder="Authorization" />
            </div>
            <div>
              <label class="label">认证值前缀 <span class="text-gray-600 font-normal">（默认 Bearer ）</span></label>
              <input v-model="editForm.data.auth_value_prefix" type="text" class="input" placeholder="Bearer " />
            </div>
          </div>

          <div class="flex items-center gap-2">
            <input id="upstream-enabled" v-model="editForm.data.enabled" type="checkbox" class="h-4 w-4 rounded border-gray-600 bg-gray-800 text-blue-500" />
            <label for="upstream-enabled" class="text-sm text-gray-300 cursor-pointer">启用此渠道</label>
          </div>

          <div class="flex gap-2 pt-1">
            <button class="btn btn-primary btn-sm" @click="saveEditForm">{{ editForm.isNew ? '添加' : '保存' }}</button>
            <button class="btn btn-secondary btn-sm" @click="closeEditForm">取消</button>
          </div>
        </div>
      </section>

      <!-- ── 模型映射（全局） ────────────────────────────────── -->
      <section class="card p-5 space-y-4">
        <div class="border-b border-gray-800/80 pb-3">
          <h2 class="text-lg font-bold text-white flex items-center gap-2">
            <span>🔀</span> 模型映射 <span class="text-xs font-normal text-gray-500">（全局适用于所有渠道）</span>
          </h2>
          <p class="mt-1 text-xs text-gray-400">将 Codex 客户端请求的模型名透明映射为上游服务商支持的模型名。</p>
        </div>

        <div>
          <label class="label" for="relay-default-model">默认模型</label>
          <div class="flex flex-wrap gap-1.5 mb-2">
            <button
              v-for="m in supportedCodexModels"
              :key="m.id"
              type="button"
              @click="globalConfig.default_model = m.id"
              class="text-xs px-2.5 py-1 rounded-lg border border-gray-700/80 bg-gray-800/80 hover:bg-gray-700 text-gray-300 transition-colors"
              :class="{ '!border-blue-500 !bg-blue-500/20 !text-blue-300 font-semibold shadow-sm': globalConfig.default_model === m.id }"
            >
              {{ m.label }}
            </button>
          </div>
          <input
            id="relay-default-model"
            v-model="globalConfig.default_model"
            type="text"
            class="input"
            placeholder="gpt-6.2-astra"
          />
          <p class="mt-1 text-xs text-gray-500">未在映射表中的 Codex 模型名将自动使用此默认上游模型</p>
        </div>

        <div>
          <div class="flex flex-wrap items-center justify-between mb-2 gap-2">
            <label class="label mb-0" for="relay-model-map">模型映射 (JSON)</label>
            <div class="flex items-center gap-2 text-xs">
              <button
                type="button"
                @click="formatModelMapJSON"
                class="btn btn-xs btn-secondary"
                title="美化并检查 JSON 语法"
              >
                格式化 JSON
              </button>
              <button
                type="button"
                @click="fillSampleModelMap"
                class="btn btn-xs btn-secondary text-blue-400 hover:text-blue-300"
                title="填入推荐的 GPT-6.2 / GPT-6 模型映射示例"
              >
                + 填入示例
              </button>
              <button
                type="button"
                @click="globalConfig.model_map_json = '{}'"
                class="btn btn-xs btn-secondary text-gray-400"
                title="清空模型映射"
              >
                清空
              </button>
            </div>
          </div>
          <textarea
            id="relay-model-map"
            v-model="globalConfig.model_map_json"
            class="input font-mono text-sm"
            rows="6"
            placeholder='{"gpt-6.2-astra": "upstream-reasoner", "gpt-6.2-sol": "upstream-reasoner", "gpt-6-astra": "upstream-reasoner", "gpt-6.1-sol": "upstream-reasoner", "gpt-6.1-terra": "upstream-chat", "gpt-6-luna": "upstream-chat"}'
          />
          <div class="flex items-center justify-between text-xs text-gray-500 mt-1.5">
            <span>模型名可自行填写，实际可用模型取决于上游和账号权限</span>
            <span v-if="jsonValidationText" :class="jsonValid ? 'text-emerald-400 font-mono font-medium' : 'text-red-400 font-mono font-medium'">
              {{ jsonValidationText }}
            </span>
          </div>
        </div>
      </section>

      <!-- ── 工具过滤 ─────────────────────────────────────────── -->
      <section class="card p-5 space-y-5">
        <div>
          <h2 class="text-lg font-semibold text-white">工具过滤</h2>
          <p class="mt-1 text-sm text-gray-500">拒绝列表中的工具将不会转发到上游。</p>
        </div>
        <div>
          <label class="label" for="relay-tool-denylist">工具拒绝列表</label>
          <input
            id="relay-tool-denylist"
            v-model="globalConfig.tool_denylist_str"
            type="text"
            class="input"
            placeholder="web_search,image_generation"
          />
          <p class="mt-1 text-xs text-gray-500">逗号分隔的工具名称列表</p>
        </div>
      </section>

      <!-- ── Codex 上下文 ─────────────────────────────────────── -->
      <section class="card p-5 space-y-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="text-lg font-semibold text-white">上下文与压缩阈值</h2>
            <p class="mt-1 text-sm text-gray-500">写入本机 Codex config.toml 的上下文参数。</p>
          </div>
          <button class="btn btn-sm btn-secondary" @click="loadConfig" :disabled="loading || saving">刷新</button>
        </div>

        <div class="relay-segment">
          <button
            v-for="preset in codexContextPresets"
            :key="preset.id"
            :class="{ 'is-active': globalConfig.codex_context_mode === preset.id }"
            @click="selectCodexContextMode(preset.id)"
          >
            {{ preset.label }}
          </button>
        </div>

        <div class="grid gap-4 md:grid-cols-2">
          <div>
            <label class="label" for="relay-context-window">上下文窗口</label>
            <input
              id="relay-context-window"
              v-model.number="globalConfig.model_context_window"
              :disabled="globalConfig.codex_context_mode !== 'custom'"
              type="number"
              min="1"
              class="input"
              placeholder="model_context_window"
            />
          </div>
          <div>
            <label class="label" for="relay-auto-compact-limit">自动压缩阈值</label>
            <input
              id="relay-auto-compact-limit"
              v-model.number="globalConfig.model_auto_compact_token_limit"
              :disabled="globalConfig.codex_context_mode !== 'custom'"
              type="number"
              min="1"
              class="input"
              placeholder="model_auto_compact_token_limit"
            />
          </div>
        </div>
        <p class="text-xs" :class="codexContextFormValid ? 'text-gray-500' : 'text-red-400'">{{ codexContextStatusText }}</p>
      </section>

      <!-- ── 会话管理 ─────────────────────────────────────────── -->
      <section class="card p-5 space-y-5">
        <div>
          <h2 class="text-lg font-semibold text-white">会话管理</h2>
          <p class="mt-1 text-sm text-gray-500">配置会话历史存储的限制。</p>
        </div>

        <div class="grid gap-4 md:grid-cols-3">
          <div>
            <label class="label" for="relay-max-sessions">最大会话数</label>
            <input id="relay-max-sessions" v-model.number="globalConfig.max_sessions" type="number" class="input" min="1" max="10000" />
          </div>
          <div>
            <label class="label" for="relay-max-session-bytes">最大历史字节</label>
            <input id="relay-max-session-bytes" v-model.number="globalConfig.max_session_bytes" type="number" class="input" min="1048576" />
            <p class="mt-1 text-xs text-gray-500">默认 536870912 (512MB)</p>
          </div>
          <div>
            <label class="label" for="relay-session-ttl">会话 TTL (小时)</label>
            <input id="relay-session-ttl" v-model.number="globalConfig.session_ttl_hours" type="number" class="input" min="1" max="8760" />
            <p class="mt-1 text-xs text-gray-500">默认 168 小时 (7 天)</p>
          </div>
        </div>
      </section>

      <!-- ── 会话统计 ─────────────────────────────────────────── -->
      <section class="card p-5 space-y-5">
        <div class="flex items-center justify-between">
          <div>
            <h2 class="text-lg font-semibold text-white">会话统计</h2>
            <p class="mt-1 text-sm text-gray-500">当前会话历史存储状态。</p>
          </div>
          <button class="btn btn-sm btn-secondary" @click="loadStats">刷新</button>
        </div>

        <div v-if="stats" class="grid gap-3 text-sm text-gray-400 md:grid-cols-4">
          <div class="settings-stat"><dt>会话数量</dt><dd>{{ stats.session_count || 0 }}</dd></div>
          <div class="settings-stat"><dt>Reasoning 条目</dt><dd>{{ stats.reasoning_count || 0 }}</dd></div>
          <div class="settings-stat"><dt>Turn 条目</dt><dd>{{ stats.turn_count || 0 }}</dd></div>
          <div class="settings-stat"><dt>存储字节</dt><dd>{{ formatBytes(stats.stored_bytes) }}</dd></div>
        </div>

        <div>
          <button class="btn btn-sm btn-danger" @click="clearSessions">清空会话历史</button>
        </div>
      </section>

      <!-- ── 服务配置 ─────────────────────────────────────────── -->
      <section class="card p-5 space-y-5">
        <div>
          <h2 class="text-lg font-semibold text-white">服务配置</h2>
          <p class="mt-1 text-sm text-gray-500">启动 Relay 服务并注入本机 Codex 配置。</p>
        </div>

        <div class="bg-gray-800 rounded-xl p-4 flex items-center justify-between">
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <div class="text-sm font-medium text-white">Codex Relay 注入</div>
              <span
                class="text-[10px] px-2 py-0.5 rounded-full font-medium"
                :class="relayInjected ? 'bg-green-500/20 text-green-300' : 'bg-gray-700 text-gray-500'"
              >
                {{ relayInjected ? '已注入' : '未注入' }}
              </span>
            </div>
            <div class="text-xs text-gray-400 mt-0.5">
              自动写入本机 <code class="text-blue-300">~/.codex/auth.json</code> 和 <code class="text-blue-300">config.toml</code>，Codex 直接走 EasyLLM 分流。
            </div>
          </div>
          <button
            @click="injectCodexConfig"
            :disabled="injecting || upstreams.filter(u => u.enabled).length === 0"
            class="btn btn-sm btn-primary shrink-0"
            :title="upstreams.filter(u => u.enabled).length === 0 ? '请先添加并启用至少一个渠道' : '启动 Relay 并注入本机 Codex 配置'"
          >
            {{ injecting ? '注入中...' : '启动并注入 Codex' }}
          </button>
        </div>

        <div class="grid md:grid-cols-2 gap-2 text-xs">
          <div class="flex items-center justify-between bg-gray-900/60 rounded-lg px-3 py-2 min-w-0">
            <span class="text-gray-500 shrink-0">Relay URL</span>
            <code class="text-blue-300 font-mono truncate mx-3">{{ relayServiceURL }}</code>
            <button @click="copyText(relayServiceURL)" class="text-gray-500 hover:text-white shrink-0">复制</button>
          </div>
          <div class="flex items-center justify-between bg-gray-900/60 rounded-lg px-3 py-2 min-w-0">
            <span class="text-gray-500 shrink-0">Wire API</span>
            <code class="text-emerald-300 font-mono truncate mx-3">responses</code>
            <span class="text-gray-600 shrink-0">model_provider=relay</span>
          </div>
        </div>
      </section>

      <!-- ── 实时日志 ─────────────────────────────────────────── -->
      <section class="card p-5 space-y-4">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <div class="flex items-center gap-2">
              <h2 class="text-lg font-semibold text-white">实时日志</h2>
              <span
                class="text-[10px] px-2 py-0.5 rounded-full font-medium"
                :class="logConnected ? 'bg-green-500/20 text-green-300' : 'bg-gray-700 text-gray-500'"
              >
                {{ logConnected ? '已连接' : '未连接' }}
              </span>
            </div>
            <p class="mt-1 text-sm text-gray-500">Relay 请求、上游响应与 Token 消耗的实时记录。</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button class="btn btn-sm btn-secondary" @click="toggleLogStream">{{ logConnected ? '暂停' : '连接' }}</button>
            <button class="btn btn-sm btn-secondary" @click="loadLogs">刷新</button>
            <button class="btn btn-sm btn-danger" @click="clearLogs">清空</button>
          </div>
        </div>

        <div ref="logPanelRef" class="relay-log-panel">
          <div v-if="logs.length === 0" class="relay-log-empty">暂无日志，在 Codex 中发起请求后将在此显示。</div>
          <div
            v-for="entry in logs"
            :key="entry.id"
            class="relay-log-line"
            :class="`relay-log-line--${entry.level || 'info'}`"
          >
            <span class="relay-log-time">{{ formatLogTime(entry.timestamp) }}</span>
            <span class="relay-log-level">{{ (entry.level || 'info').toUpperCase() }}</span>
            <span v-if="entry.model" class="relay-log-model">{{ entry.model }}</span>
            <span class="relay-log-message">{{ entry.message }}</span>
          </div>
        </div>
      </section>

      <!-- ── 保存按钮 ─────────────────────────────────────────── -->
      <section class="card p-5">
        <div class="flex items-center justify-between">
          <div>
            <p v-if="saveMessage" class="text-sm" :class="saveMessageType === 'success' ? 'text-green-400' : 'text-red-400'">
              {{ saveMessage }}
            </p>
          </div>
          <button class="btn btn-primary" @click="saveConfig" :disabled="saving">
            {{ saving ? '保存中...' : '保存配置' }}
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, inject } from 'vue'
import { openaiAPI, relayAPI } from '@/api'
import { localRelayServiceURL } from '@/lib/runtime'

// ── State ──────────────────────────────────────────────────────
const confirmOperation = inject('confirmOperation')
const notify = inject('notify', (msg, type) => {})
const loading = ref(false)
const saving = ref(false)
const saveMessage = ref('')
const saveMessageType = ref('success')
const stats = ref(null)
const logs = ref([])
const logConnected = ref(false)
const logPanelRef = ref(null)
const autoReconnect = ref(true)
let logEventSource = null
let logReconnectTimer = null
const MAX_LOG_LINES = 500

const relayInjected = ref(false)
const injecting = ref(false)
const relayServiceURL = ref(localRelayServiceURL())

// Multi-upstream
const upstreams = ref([])
const upstreamStrategy = ref('round_robin')

// Global options
const globalConfig = ref({
  default_model: '',
  model_map_json: '',
  tool_denylist_str: '',
  max_sessions: 256,
  max_session_bytes: 536870912,
  session_ttl_hours: 168,
  codex_context_mode: 'default',
  model_context_window: null,
  model_auto_compact_token_limit: null,
})

const codexContextPresets = [
  { id: 'default', label: '默认', context: 0, compact: 0 },
  { id: 'preset_516k', label: '预设516K', context: 516000, compact: 460000 },
  { id: 'preset_1m', label: '预设1M', context: 1000000, compact: 900000 },
  { id: 'custom', label: '自定义', context: 0, compact: 0 },
]

// ── Upstream edit form ──────────────────────────────────────────
const editForm = reactive({
  open: false,
  isNew: true,
  editIdx: -1,
  selectedProvider: 'custom',
  data: emptyUpstream(),
})

function emptyUpstream() {
  return {
    id: '',
    name: '',
    enabled: true,
    upstream_url: '',
    api_key: '',
    auth_header: '',
    auth_value_prefix: '',
  }
}

function openAddUpstream() {
  editForm.open = true
  editForm.isNew = true
  editForm.editIdx = -1
  editForm.selectedProvider = 'custom'
  editForm.data = emptyUpstream()
}

function editUpstream(idx) {
  editForm.open = true
  editForm.isNew = false
  editForm.editIdx = idx
  editForm.selectedProvider = 'custom'
  editForm.data = { ...upstreams.value[idx] }
  // Auto-detect provider
  for (const [key, cfg] of Object.entries(providerConfigs)) {
    if (cfg.base_url === editForm.data.upstream_url) {
      editForm.selectedProvider = key
      break
    }
  }
}

function closeEditForm() {
  editForm.open = false
}

function saveEditForm() {
  if (!editForm.data.upstream_url) {
    return
  }
  const entry = { ...editForm.data }
  if (!entry.id) {
    entry.id = Date.now().toString(36) + Math.random().toString(36).slice(2, 6)
  }
  if (!entry.name) {
    entry.name = entry.upstream_url.replace(/^https?:\/\//, '').split('/')[0]
  }
  if (editForm.isNew) {
    upstreams.value.push(entry)
  } else {
    upstreams.value[editForm.editIdx] = entry
  }
  closeEditForm()
}

async function removeUpstream(idx) {
  const upstream = upstreams.value[idx]
  const confirmed = await requestOperationConfirm({
    title: '删除上游渠道',
    message: `确认删除「${upstream?.name || '未命名渠道'}」吗？`,
    details: '删除后需要保存配置才会写入服务端。',
    confirmText: '删除渠道',
    tone: 'danger',
  })
  if (!confirmed) return
  upstreams.value.splice(idx, 1)
}

const fallbackCodexModels = [
  { id: 'gpt-6.2-astra', label: 'GPT-6.2 Astra' },
  { id: 'gpt-6.2-sol', label: 'GPT-6.2 Sol' },
  { id: 'gpt-6-astra', label: 'GPT-6 Astra' },
  { id: 'gpt-6.1-sol', label: 'GPT-6.1 Sol' },
  { id: 'gpt-6.1-terra', label: 'GPT-6.1 Terra' },
  { id: 'gpt-6-luna', label: 'GPT-6 Luna' },
]
const cachedCodexModels = ref([])
const supportedCodexModels = computed(() => cachedCodexModels.value.length ? cachedCodexModels.value : fallbackCodexModels)

async function loadCachedCodexModels() {
  try {
    const data = await openaiAPI.getAvailableModels()
    if (Array.isArray(data.models)) cachedCodexModels.value = data.models
  } catch {
    // The bundled examples remain available if the local cache is unavailable.
  }
}

function fillSampleModelMap() {
  globalConfig.value.model_map_json = JSON.stringify({
    'gpt-6.2-astra': 'deepseek-reasoner',
    'gpt-6.2-sol': 'deepseek-reasoner',
    'gpt-6-astra': 'deepseek-reasoner',
    'gpt-6.1-sol': 'deepseek-reasoner',
    'gpt-6.1-terra': 'deepseek-chat',
    'gpt-6-luna': 'deepseek-chat'
  }, null, 2)
  notify('已填入 GPT-6.2 / GPT-6 模型映射示例', 'info')
}

function formatModelMapJSON() {
  if (!globalConfig.value.model_map_json || !globalConfig.value.model_map_json.trim()) {
    notify('模型映射为空', 'warning')
    return
  }
  try {
    const parsed = JSON.parse(globalConfig.value.model_map_json)
    globalConfig.value.model_map_json = JSON.stringify(parsed, null, 2)
    notify('JSON 格式化成功', 'success')
  } catch (err) {
    notify('JSON 语法错误: ' + err.message, 'error')
  }
}

const jsonValid = computed(() => {
  if (!globalConfig.value.model_map_json || !globalConfig.value.model_map_json.trim()) return true
  try {
    JSON.parse(globalConfig.value.model_map_json)
    return true
  } catch {
    return false
  }
})

const jsonValidationText = computed(() => {
  if (!globalConfig.value.model_map_json || !globalConfig.value.model_map_json.trim()) return ''
  return jsonValid.value ? '✓ JSON 格式正确' : '✗ JSON 语法错误'
})

// Provider quick-fill
const providerConfigs = {
  openai:     { base_url: 'https://api.openai.com/v1',                         auth_header: '', auth_value_prefix: '' },
  deepseek:   { base_url: 'https://api.deepseek.com/v1',                        auth_header: '', auth_value_prefix: '' },
  kimi:       { base_url: 'https://api.moonshot.cn/v1',                         auth_header: '', auth_value_prefix: '' },
  qwen:       { base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',  auth_header: '', auth_value_prefix: '' },
  openrouter: { base_url: 'https://openrouter.ai/api/v1',                       auth_header: '', auth_value_prefix: '' },
  mistral:    { base_url: 'https://api.mistral.ai/v1',                          auth_header: '', auth_value_prefix: '' },
  groq:       { base_url: 'https://api.groq.com/openai/v1',                     auth_header: '', auth_value_prefix: '' },
  xai:        { base_url: 'https://api.x.ai/v1',                                auth_header: '', auth_value_prefix: '' },
  codestral:  { base_url: 'https://api.mistral.ai/v1',                          auth_header: '', auth_value_prefix: '' },
  xiaomi:     { base_url: 'https://token-plan-cn.xiaomimimo.com/v1',            auth_header: 'api-key', auth_value_prefix: '' },
  antigravity:{ base_url: 'https://daily-cloudcode-pa.googleapis.com',          auth_header: 'Authorization', auth_value_prefix: 'Bearer ' },
}

function applyProvider() {
  if (editForm.selectedProvider === 'custom') return
  const cfg = providerConfigs[editForm.selectedProvider]
  if (!cfg) return
  editForm.data.upstream_url = cfg.base_url
  editForm.data.auth_header = cfg.auth_header || ''
  editForm.data.auth_value_prefix = cfg.auth_value_prefix || ''
}

const codexContextFormValid = computed(() => {
  if (globalConfig.value.codex_context_mode !== 'custom') return true
  const context = Number(globalConfig.value.model_context_window || 0)
  const compact = Number(globalConfig.value.model_auto_compact_token_limit || 0)
  return Number.isFinite(context) && Number.isFinite(compact) && context > 0 && compact > 0 && compact <= context
})

const codexContextStatusText = computed(() => {
  if (!codexContextFormValid.value) return '自定义阈值需大于 0，且不能超过上下文窗口'
  if (globalConfig.value.codex_context_mode === 'default') return '默认模式会移除两个字段'
  return `写入 ${Number(globalConfig.value.model_context_window || 0)} / ${Number(globalConfig.value.model_auto_compact_token_limit || 0)}`
})

function selectCodexContextMode(mode) {
  const preset = codexContextPresets.find(item => item.id === mode) || codexContextPresets[0]
  globalConfig.value.codex_context_mode = preset.id
  if (preset.id !== 'custom') {
    globalConfig.value.model_context_window = preset.context || null
    globalConfig.value.model_auto_compact_token_limit = preset.compact || null
  }
}

function normalizeCodexContextFromResponse(data = {}) {
  const mode = data.codex_context_mode || 'default'
  const preset = codexContextPresets.find(item => item.id === mode) || codexContextPresets[0]
  return {
    codex_context_mode: preset.id,
    model_context_window: Number(data.model_context_window || preset.context || 0) || null,
    model_auto_compact_token_limit: Number(data.model_auto_compact_token_limit || preset.compact || 0) || null,
  }
}

// ── Load / Save ─────────────────────────────────────────────────
async function loadConfig() {
  loading.value = true
  try {
    const data = await relayAPI.getConfig()

    // Multi-upstream
    if (Array.isArray(data.upstreams) && data.upstreams.length > 0) {
      upstreams.value = data.upstreams
    } else if (data.upstream_url) {
      // Migrate legacy single-upstream
      upstreams.value = [{
        id: 'default',
        name: '默认',
        enabled: true,
        upstream_url: data.upstream_url,
        api_key: data.api_key || '',
        auth_header: data.auth_header || '',
        auth_value_prefix: data.auth_value_prefix || '',
      }]
    } else {
      upstreams.value = []
    }
    upstreamStrategy.value = data.upstream_strategy || 'round_robin'

    // Global options
    globalConfig.value = {
      default_model: data.default_model || '',
      model_map_json: data.model_map_json || '',
      tool_denylist_str: data.tool_denylist_str || '',
      max_sessions: data.max_sessions || 256,
      max_session_bytes: data.max_session_bytes || 536870912,
      session_ttl_hours: data.session_ttl_hours || 168,
      ...normalizeCodexContextFromResponse(data),
    }

    relayServiceURL.value = data.relay_url || localRelayServiceURL()
    relayInjected.value = !!data.codex_injected

    await loadStats()
  } catch (err) {
    console.error('Failed to load relay config:', err)
    relayServiceURL.value = localRelayServiceURL()
  } finally {
    loading.value = false
  }
}

async function saveConfig() {
  if (!codexContextFormValid.value) {
    saveMessage.value = '上下文与压缩阈值不合法'
    saveMessageType.value = 'error'
    notify(saveMessage.value, 'error')
    return false
  }
  saving.value = true
  saveMessage.value = ''
  try {
    await relayAPI.updateConfig({
      upstreams: upstreams.value,
      upstream_strategy: upstreamStrategy.value,
      ...globalConfig.value,
    })
    await loadConfig()
    saveMessage.value = '配置已保存'
    saveMessageType.value = 'success'
    notify('Relay 配置已保存', 'success')
    return true
  } catch (err) {
    saveMessage.value = '保存失败: ' + (err.message || '未知错误')
    saveMessageType.value = 'error'
    notify(saveMessage.value, 'error')
    return false
  } finally {
    saving.value = false
  }
}

// ── Session stats ────────────────────────────────────────────────
async function loadStats() {
  try {
    stats.value = await relayAPI.getSessionStats()
  } catch (err) {
    console.error('Failed to load session stats:', err)
  }
}

async function clearSessions() {
  const confirmed = await requestOperationConfirm({
    title: '清空会话历史',
    message: '确认清空所有 Relay 会话历史吗？',
    details: '此操作会移除已记录的会话、reasoning 和 turn 统计。',
    confirmText: '清空会话',
    tone: 'danger',
  })
  if (!confirmed) return
  try {
    await relayAPI.clearSessions()
    saveMessage.value = '会话历史已清空'
    saveMessageType.value = 'success'
    notify('会话历史已清空', 'success')
    await loadStats()
  } catch (err) {
    saveMessage.value = '清空失败: ' + (err.message || '未知错误')
    saveMessageType.value = 'error'
    notify(saveMessage.value, 'error')
  }
}

// ── Inject Codex ────────────────────────────────────────────────
async function injectCodexConfig() {
  const enabled = upstreams.value.filter(u => u.enabled)
  if (enabled.length === 0) {
    saveMessage.value = '请先添加并启用至少一个上游渠道'
    saveMessageType.value = 'error'
    notify(saveMessage.value, 'warning')
    return
  }
  // Save first
  const saved = await saveConfig()
  if (!saved) {
    return
  }

  injecting.value = true
  try {
    // Pass empty body — backend selects the first enabled upstream automatically
    const data = await relayAPI.injectCodex({
      default_model: globalConfig.value.default_model || '',
    })
    if (data.success) {
      relayInjected.value = !!data.codex_injected
      relayServiceURL.value = data.relay_url || localRelayServiceURL()
      const restarted = data.codex_app_restarted ? '已重启' : (data.codex_app_started ? '已启动' : '')
      saveMessage.value = restarted
        ? `Codex 配置注入成功，Codex 客户端${restarted}。`
        : 'Codex 配置注入成功！请重启 Codex 客户端或 Codex CLI。'
      saveMessageType.value = 'success'
      notify(saveMessage.value, 'success')
    } else {
      throw new Error(data.message || '注入失败')
    }
  } catch (err) {
    saveMessage.value = '注入失败: ' + err.message
    saveMessageType.value = 'error'
    notify(saveMessage.value, 'error')
  } finally {
    injecting.value = false
  }
}

// ── Utilities ────────────────────────────────────────────────────
function copyText(text) {
  navigator.clipboard.writeText(text).then(() => {
    saveMessage.value = '已复制到剪贴板'
    saveMessageType.value = 'success'
    notify('已复制到剪贴板', 'success')
    setTimeout(() => { saveMessage.value = '' }, 2000)
  })
}

function formatBytes(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

function formatLogTime(iso) {
  if (!iso) return '--:--:--'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return date.toLocaleTimeString()
}

// ── Log stream ───────────────────────────────────────────────────
function appendLog(entry) {
  if (!entry?.id) return
  if (logs.value.some((item) => item.id === entry.id)) return
  logs.value.push(entry)
  if (logs.value.length > MAX_LOG_LINES) {
    logs.value = logs.value.slice(-MAX_LOG_LINES)
  }
  nextTick(scrollLogToBottom)
}

function scrollLogToBottom() {
  const panel = logPanelRef.value
  if (panel) panel.scrollTop = panel.scrollHeight
}

function disconnectLogStream() {
  if (logReconnectTimer) { clearTimeout(logReconnectTimer); logReconnectTimer = null }
  if (logEventSource) { logEventSource.close(); logEventSource = null }
  logConnected.value = false
}

function connectLogStream() {
  disconnectLogStream()
  const token = localStorage.getItem('easyllm_token')
  const streamURL = token
    ? `/api/v1/relay/logs/stream?token=${encodeURIComponent(token)}`
    : '/api/v1/relay/logs/stream'
  logEventSource = new EventSource(streamURL)

  logEventSource.addEventListener('ready', (event) => {
    try {
      const data = JSON.parse(event.data)
      if (Array.isArray(data.entries) && data.entries.length > 0) {
        logs.value = data.entries.slice(-MAX_LOG_LINES)
        nextTick(scrollLogToBottom)
      }
    } catch {}
  })

  logEventSource.addEventListener('log', (event) => {
    try { appendLog(JSON.parse(event.data)) } catch {}
  })

  logEventSource.onopen = () => { logConnected.value = true }

  logEventSource.onerror = () => {
    logConnected.value = false
    disconnectLogStream()
    if (autoReconnect.value) {
      logReconnectTimer = setTimeout(connectLogStream, 3000)
    }
  }
}

function toggleLogStream() {
  autoReconnect.value = !logConnected.value
  if (logConnected.value) {
    autoReconnect.value = false
    disconnectLogStream()
    return
  }
  autoReconnect.value = true
  connectLogStream()
}

async function loadLogs() {
  try {
    const data = await relayAPI.getLogs(MAX_LOG_LINES)
    logs.value = Array.isArray(data.entries) ? data.entries : []
    nextTick(scrollLogToBottom)
  } catch {}
}

async function clearLogs() {
  const confirmed = await requestOperationConfirm({
    title: '清空 Relay 日志',
    message: '确认清空当前 Relay 日志吗？',
    details: '清空后日志面板会从空状态继续接收新的实时日志。',
    confirmText: '清空日志',
    tone: 'danger',
  })
  if (!confirmed) return
  try {
    await relayAPI.clearLogs()
    logs.value = []
  } catch (err) {
    saveMessage.value = '清空日志失败: ' + (err.message || '未知错误')
    saveMessageType.value = 'error'
  }
}

async function requestOperationConfirm(options) {
  if (typeof confirmOperation !== 'function') return false
  return await confirmOperation(options)
}

onMounted(() => {
  loadCachedCodexModels()
  loadConfig()
  loadLogs()
  connectLogStream()
})

onUnmounted(() => {
  autoReconnect.value = false
  disconnectLogStream()
})
</script>

<style scoped>
/* ── Upstream card ───────────────────────────────────── */
.upstream-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  border-radius: 0.75rem;
  border: 1px solid var(--app-border);
  background: var(--app-control-bg);
  padding: 0.75rem 1rem;
  transition: border-color 0.15s;
}
.upstream-card:hover {
  border-color: var(--app-accent-soft);
}
.upstream-card--disabled {
  opacity: 0.5;
}

.upstream-toggle {
  position: relative;
  width: 2rem;
  height: 1.125rem;
  background: var(--app-border);
  border-radius: 999px;
  transition: background 0.15s;
}
.upstream-toggle::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 0.875rem;
  height: 0.875rem;
  background: white;
  border-radius: 50%;
  transition: transform 0.15s;
}
.peer:checked ~ .upstream-toggle::after {
  transform: translateX(0.875rem);
}

.relay-segment {
  display: inline-flex;
  flex-wrap: wrap;
  gap: .2rem;
  border: 1px solid var(--app-border);
  border-radius: .75rem;
  background: var(--app-control-bg);
  padding: .25rem;
}

.relay-segment button {
  border-radius: .6rem;
  padding: .4rem .65rem;
  color: var(--app-text-secondary);
  font-size: .78rem;
  font-weight: 700;
}

.relay-segment button.is-active {
  color: var(--app-accent);
  background: var(--app-accent-tint);
}

/* ── Add/edit form ───────────────────────────────────── */
.upstream-form {
  border: 1px solid var(--app-accent-soft);
  border-radius: 0.75rem;
  background: var(--app-surface-muted);
  padding: 1.25rem;
  margin-top: 0.5rem;
}

/* ── Log panel ───────────────────────────────────────── */
.relay-log-panel {
  max-height: 360px;
  overflow-y: auto;
  border-radius: 0.75rem;
  border: 1px solid var(--app-border);
  background: var(--app-surface-muted);
  padding: 0.75rem;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.75rem;
}
.relay-log-empty {
  padding: 2rem 0;
  text-align: center;
  color: var(--app-text-muted);
}
.relay-log-line {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.25rem 0.5rem;
  border-bottom: 1px solid color-mix(in srgb, var(--app-border) 55%, transparent);
  padding: 0.375rem 0;
}
.relay-log-line:last-child { border-bottom: none; }
.relay-log-time { flex-shrink: 0; color: var(--app-text-muted); }
.relay-log-level {
  flex-shrink: 0;
  border-radius: 0.25rem;
  padding: 0.125rem 0.25rem;
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.04em;
}
.relay-log-model {
  flex-shrink: 0;
  border-radius: 0.25rem;
  background: var(--app-control-bg);
  padding: 0.125rem 0.375rem;
  font-size: 10px;
  color: var(--app-accent);
}
.relay-log-message { min-width: 0; flex: 1; word-break: break-all; color: var(--app-text-secondary); }
.relay-log-line--info .relay-log-level { background: var(--app-control-bg); color: var(--app-text-muted); }
.relay-log-line--warn .relay-log-level { background: color-mix(in srgb, var(--app-warning) 15%, transparent); color: var(--app-warning); }
.relay-log-line--warn .relay-log-message { color: var(--app-text); }
.relay-log-line--error .relay-log-level { background: color-mix(in srgb, var(--app-danger) 15%, transparent); color: var(--app-danger); }
.relay-log-line--error .relay-log-message { color: var(--app-text); }
</style>
