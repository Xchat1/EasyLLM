<template>
  <div class="p-3.5 sm:p-5 lg:p-6 space-y-6">
    <!-- Header -->
    <div class="flex flex-col gap-3.5 lg:flex-row lg:items-center lg:justify-between">
      <div class="flex items-center gap-3 shrink-0">
        <span class="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-violet-500/20 to-fuchsia-600/30 border border-violet-500/30 text-2xl shadow-lg shadow-violet-950/40">
          👻
        </span>
        <div class="min-w-0">
          <h1 class="text-xl font-bold text-white tracking-tight">Kiro 渠道管理</h1>
          <p class="text-gray-400 text-xs mt-0.5">Kiro IDE 账号凭据、Credit 配额监控与本地 SSO 缓存一键切号</p>
        </div>
      </div>
      <div class="stable-actions flex flex-wrap items-center gap-2 shrink-0">
        <button
          @click="detectLocal"
          :disabled="detectingLocal"
          class="btn btn-secondary header-action-btn border-violet-500/30 hover:border-violet-500/60 text-violet-200"
          title="自动扫描本地 ~/.aws/sso/cache/kiro-auth-token.json 并导入"
        >
          <svg class="w-4 h-4 text-violet-400" :class="{ 'animate-spin': detectingLocal }" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9.75 17L9 20l-1 1h8l-1-1-.75-3M3 13h18M5 17h14a2 2 0 002-2V5a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"/>
          </svg>
          {{ detectingLocal ? '检测本地中...' : '检测本地' }}
        </button>
        <button @click="showImportModal = true" class="btn btn-secondary header-action-btn" title="批量导入账号或 kiro-auth-token.json">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-8l-4-4m0 0L8 8m4-4v12"/>
          </svg>
          导入
        </button>
        <button @click="openAddModal" class="btn btn-primary header-action-btn" title="手动添加 Kiro 账号">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4"/>
          </svg>
          添加账号
        </button>
        <button @click="refreshAll" :disabled="refreshingAll" class="btn btn-secondary header-action-btn" title="全局刷新所有 Kiro 账号配额">
          <svg class="w-4 h-4" :class="{ 'animate-spin': refreshingAll }" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"/>
          </svg>
          刷新配额
        </button>
        <button @click="exportAccounts" class="btn btn-secondary header-action-btn" title="导出账号配置">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 10v6m0 0l-3-3m3 3l3-3m2 8H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/>
          </svg>
          导出
        </button>
        <button
          @click="togglePrivacyMode"
          class="btn header-action-btn"
          :class="privacyMode ? 'bg-violet-500/20 text-violet-300 border-violet-500/40' : 'btn-secondary'"
          :title="privacyMode ? '隐私模式已开启：点击显示账号邮箱与名称' : '点击开启隐私模式：隐藏账号邮箱与名称'"
        >
          <svg v-if="privacyMode" class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.543-7a9.97 9.97 0 011.563-3.029m5.858.908a3 3 0 114.243 4.243M9.878 9.878l4.242 4.242M9.88 9.88l-3.29-3.29m7.532 7.532l3.29 3.29M3 3l3.59 3.59m0 0A9.953 9.953 0 0112 5c4.478 0 8.268 2.943 9.543 7a10.025 10.025 0 01-4.132 5.411m0 0L21 21"/>
          </svg>
          <svg v-else class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"/>
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z"/>
          </svg>
          {{ privacyMode ? '隐私已开启' : '隐私模式' }}
        </button>
      </div>
    </div>

    <!-- Toolbar / Filter -->
    <div class="card p-4">
      <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
        <div class="flex flex-1 flex-wrap items-center gap-2.5">
          <div class="relative flex-1 min-w-[200px] max-w-sm">
            <input
              v-model="searchQuery"
              type="text"
              class="input w-full pl-9"
              placeholder="搜索邮箱、名称、套餐或备注..."
            />
            <svg class="w-4 h-4 text-gray-500 absolute left-3 top-2.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"/>
            </svg>
          </div>
          <select v-model="tierFilter" class="input w-36">
            <option value="all">所有套餐等级</option>
            <option value="power">KIRO POWER</option>
            <option value="pro">KIRO PRO / PRO+</option>
            <option value="free">KIRO FREE</option>
            <option value="error">异常 / 失效</option>
          </select>
          <select v-model="sortOrder" class="input w-40">
            <option value="default">默认排序</option>
            <option value="quota_high">Credit 剩余从多到少</option>
            <option value="quota_low">Credit 剩余从少到多</option>
            <option value="email">按邮箱排序</option>
          </select>
        </div>
        <div class="flex items-center gap-3 self-end md:self-center">
          <div class="flex items-center gap-1.5 text-xs text-gray-400">
            <span>自动刷新:</span>
            <select v-model="autoRefreshMinutes" @change="setupAutoRefresh" class="input input-sm py-1 px-2 text-xs w-auto">
              <option :value="0">关闭</option>
              <option :value="1">1 分钟</option>
              <option :value="5">5 分钟</option>
              <option :value="10">10 分钟</option>
            </select>
          </div>
          <div class="flex items-center rounded-xl border border-violet-500/30 bg-violet-500/10 p-0.5 shrink-0">
            <button
              @click="setViewMode('grid')"
              class="px-2.5 py-1 text-xs font-medium rounded-lg transition-colors flex items-center gap-1.5"
              :class="viewMode === 'grid' ? 'bg-violet-600 text-white font-bold shadow-sm' : 'text-violet-200/80 hover:text-white'"
              title="卡片网格模式"
            >
              <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6a2 2 0 012-2h2a2 2 0 012 2v2a2 2 0 01-2 2H6a2 2 0 01-2-2V6zM14 6a2 2 0 012-2h2a2 2 0 012 2v2a2 2 0 01-2 2h-2a2 2 0 01-2-2V6zM4 16a2 2 0 012-2h2a2 2 0 012 2v2a2 2 0 01-2 2H6a2 2 0 01-2-2v-2zM14 16a2 2 0 012-2h2a2 2 0 012 2v2a2 2 0 01-2 2h-2a2 2 0 01-2-2v-2z"/>
              </svg>
              <span>卡片</span>
            </button>
            <button
              @click="setViewMode('compact')"
              class="px-2.5 py-1 text-xs font-medium rounded-lg transition-colors flex items-center gap-1.5"
              :class="viewMode === 'compact' ? 'bg-violet-600 text-white font-bold shadow-sm' : 'text-violet-200/80 hover:text-white'"
              title="紧凑列表模式"
            >
              <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16"/>
              </svg>
              <span>紧凑</span>
            </button>
          </div>
          <span class="text-xs text-gray-400 font-medium whitespace-nowrap">共 {{ filteredAccounts.length }} 个账号</span>
          <button
            v-if="selectedIds.length > 0"
            @click="deleteSelected"
            class="btn btn-sm btn-danger ml-2"
          >
            批量删除 ({{ selectedIds.length }})
          </button>
        </div>
      </div>
    </div>

    <!-- Loading / Empty -->
    <div v-if="loading" class="text-center py-16 text-gray-400">
      <svg class="w-8 h-8 animate-spin mx-auto text-violet-500 mb-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"/>
      </svg>
      加载 Kiro 账号中...
    </div>

    <div v-else-if="filteredAccounts.length === 0" class="card py-16 text-center text-gray-500 space-y-3">
      <div class="text-4xl">👻</div>
      <div class="text-base text-gray-300">暂无符合条件的 Kiro 账号</div>
      <p class="text-xs text-gray-500 max-w-md mx-auto">
        若本机已安装并登录 Kiro IDE，可直接点击下方「检测本地 Kiro」读取 <code class="text-gray-400">~/.aws/sso/cache/kiro-auth-token.json</code>；亦可手动添加或导入 Token。
      </p>
      <div class="pt-2 flex justify-center gap-3">
        <button @click="detectLocal" :disabled="detectingLocal" class="btn btn-primary btn-sm">
          {{ detectingLocal ? '检测中...' : '检测本地 Kiro' }}
        </button>
        <button @click="openAddModal" class="btn btn-secondary btn-sm">手动添加账号</button>
      </div>
    </div>

    <!-- Grid View -->
    <div v-else-if="viewMode === 'grid'" class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
      <div
        v-for="acc in filteredAccounts"
        :key="acc.id"
        class="card p-4 flex flex-col justify-between gap-4 transition-all"
        :class="acc.active ? 'ring-2 ring-violet-500/50 border-violet-500/50 bg-gradient-to-b from-violet-950/20 to-slate-900/90' : 'hover:border-gray-700'"
      >
        <div class="space-y-3">
          <!-- Card top -->
          <div class="flex items-start justify-between gap-2">
            <div class="flex items-start gap-2.5 min-w-0">
              <input
                type="checkbox"
                :value="acc.id"
                v-model="selectedIds"
                class="mt-1 rounded border-gray-700 bg-gray-900 text-violet-500 focus:ring-violet-500"
              />
              <div class="min-w-0">
                <div class="flex items-center gap-2 flex-wrap">
                  <span class="font-semibold text-sm text-white truncate max-w-[200px]" :title="maskEmail(acc.email)">
                    {{ maskEmail(acc.email) }}
                  </span>
                  <span v-if="acc.active" class="px-1.5 py-0.5 text-[10px] font-bold rounded bg-emerald-500/20 text-emerald-300 border border-emerald-500/30">
                    当前激活
                  </span>
                </div>
                <div class="flex items-center gap-1.5 mt-1 flex-wrap text-[11px] text-gray-400">
                  <span class="px-1.5 py-0.5 rounded bg-violet-500/15 text-violet-300 border border-violet-500/25 font-medium">
                    {{ acc.subscription_title || 'KIRO FREE' }}
                  </span>
                  <span class="px-1.5 py-0.5 rounded bg-gray-800 text-gray-300 border border-gray-700">
                    {{ formatAuthBadge(acc) }}
                  </span>
                  <span class="text-gray-500 font-mono text-[10px]">{{ acc.region || 'us-east-1' }}</span>
                </div>
              </div>
            </div>
            <span
              class="px-2 py-0.5 rounded-full text-[10px] font-semibold shrink-0"
              :class="statusBadgeClass(acc.status)"
            >
              {{ statusLabel(acc.status) }}
            </span>
          </div>

          <!-- Credit progress -->
          <div class="space-y-1.5 bg-gray-950/50 rounded-xl p-3 border border-gray-800/80">
            <div class="flex items-center justify-between text-xs">
              <span class="text-gray-400">Credit 额度</span>
              <span class="font-mono font-bold" :class="quotaTextClass(acc.credit_percentage)">
                {{ acc.credit_percentage ?? 0 }}% 剩余
              </span>
            </div>
            <div class="w-full h-2 rounded-full bg-gray-800 overflow-hidden">
              <div
                class="h-full rounded-full transition-all duration-300"
                :class="quotaBarClass(acc.credit_percentage)"
                :style="{ width: `${Math.min(100, Math.max(0, acc.credit_percentage || 0))}%` }"
              />
            </div>
            <div class="flex items-center justify-between text-[11px] text-gray-400 pt-0.5">
              <span>已用 {{ formatNum(acc.credit_used) }} / {{ formatNum(acc.credit_limit) }}</span>
              <span class="text-gray-300 font-medium">剩余 {{ formatNum(acc.credit_remaining) }}</span>
            </div>
            <div v-if="acc.free_trial_status === 'ACTIVE' && acc.free_trial_limit > 0" class="text-[10px] text-amber-300/90 pt-0.5">
              含试用额度：{{ formatNum(acc.free_trial_used) }} / {{ formatNum(acc.free_trial_limit) }}
            </div>
            <div class="flex items-center justify-between text-[10px] text-gray-500 pt-0.5">
              <span v-if="acc.next_reset_at">重置: {{ formatDate(acc.next_reset_at) }}</span>
              <span v-else-if="acc.last_refresh_at">更新: {{ formatDate(acc.last_refresh_at) }}</span>
              <span v-else>尚未刷新</span>
              <span v-if="acc.overage_enabled" class="text-fuchsia-300">
                超额 ${{ Number(acc.overage_charges || 0).toFixed(2) }}
              </span>
            </div>
          </div>

          <!-- Error message / Notes -->
          <div v-if="acc.status_message" class="text-[11px] text-rose-300 bg-rose-500/10 border border-rose-500/20 rounded-lg px-2.5 py-1.5 break-all">
            {{ acc.status_message }}
          </div>
          <div v-if="acc.notes" class="text-[11px] text-gray-400 truncate" :title="acc.notes">
            备注: {{ acc.notes }}
          </div>
        </div>

        <!-- Card Actions -->
        <div class="flex items-center justify-between gap-2 pt-2 border-t border-gray-800/80">
          <button
            @click="activateAccount(acc)"
            :disabled="activatingId === acc.id"
            class="btn btn-sm flex-1"
            :class="acc.active ? 'border border-emerald-500/30 bg-emerald-500/10 text-emerald-300 hover:bg-emerald-500/20' : 'btn-primary'"
          >
            {{ activatingId === acc.id ? '切换中...' : (acc.active ? '重新写入本地' : '切换使用') }}
          </button>
          <button
            @click="refreshAccount(acc)"
            :disabled="refreshingId === acc.id"
            class="btn btn-secondary btn-sm"
            title="刷新 Token 与配额"
          >
            <svg class="w-3.5 h-3.5" :class="{ 'animate-spin': refreshingId === acc.id }" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"/>
            </svg>
          </button>
          <button
            @click="wakeupAccount(acc)"
            :disabled="wakingId === acc.id"
            class="btn btn-secondary btn-sm"
            title="连通性测试"
          >
            {{ wakingId === acc.id ? '...' : '测活' }}
          </button>
          <button @click="openEditModal(acc)" class="btn btn-secondary btn-sm" title="编辑">编辑</button>
          <button @click="deleteAccount(acc)" class="btn btn-sm text-rose-400 hover:bg-rose-500/15 border border-transparent hover:border-rose-500/30" title="删除">
            删除
          </button>
        </div>
      </div>
    </div>

    <!-- Compact Table View -->
    <div v-else class="card overflow-x-auto">
      <table class="w-full text-left text-xs">
        <thead class="border-b border-gray-800 text-gray-400 uppercase text-[11px]">
          <tr>
            <th class="p-3 w-8">
              <input type="checkbox" :checked="allSelected" @change="toggleSelectAll" class="rounded border-gray-700 bg-gray-900 text-violet-500" />
            </th>
            <th class="p-3">账号</th>
            <th class="p-3">套餐 / 认证</th>
            <th class="p-3">Credit 剩余</th>
            <th class="p-3">状态</th>
            <th class="p-3 text-right">操作</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-800/70">
          <tr
            v-for="acc in filteredAccounts"
            :key="acc.id"
            class="transition-colors hover:bg-gray-800/40"
            :class="acc.active ? 'bg-violet-500/10' : ''"
          >
            <td class="p-3">
              <input type="checkbox" :value="acc.id" v-model="selectedIds" class="rounded border-gray-700 bg-gray-900 text-violet-500" />
            </td>
            <td class="p-3">
              <div class="flex items-center gap-2">
                <span class="font-medium text-white">{{ maskEmail(acc.email) }}</span>
                <span v-if="acc.active" class="px-1.5 py-0.5 text-[10px] rounded bg-emerald-500/20 text-emerald-300">激活</span>
              </div>
              <div v-if="acc.notes" class="text-[10px] text-gray-500 truncate max-w-[220px]">{{ acc.notes }}</div>
            </td>
            <td class="p-3">
              <div class="text-violet-300 font-medium">{{ acc.subscription_title || 'KIRO FREE' }}</div>
              <div class="text-[10px] text-gray-500">{{ formatAuthBadge(acc) }} · {{ acc.region || 'us-east-1' }}</div>
            </td>
            <td class="p-3 min-w-[180px]">
              <div class="flex items-center justify-between text-[11px] mb-1">
                <span class="text-gray-400">{{ formatNum(acc.credit_used) }} / {{ formatNum(acc.credit_limit) }}</span>
                <span class="font-bold" :class="quotaTextClass(acc.credit_percentage)">{{ acc.credit_percentage ?? 0 }}%</span>
              </div>
              <div class="w-full h-1.5 rounded-full bg-gray-800 overflow-hidden">
                <div
                  class="h-full rounded-full"
                  :class="quotaBarClass(acc.credit_percentage)"
                  :style="{ width: `${Math.min(100, Math.max(0, acc.credit_percentage || 0))}%` }"
                />
              </div>
            </td>
            <td class="p-3">
              <span class="px-2 py-0.5 rounded-full text-[10px] font-semibold" :class="statusBadgeClass(acc.status)">
                {{ statusLabel(acc.status) }}
              </span>
            </td>
            <td class="p-3 text-right whitespace-nowrap space-x-1.5">
              <button @click="activateAccount(acc)" class="btn btn-primary btn-xs">
                {{ acc.active ? '重写本地' : '切换' }}
              </button>
              <button @click="refreshAccount(acc)" :disabled="refreshingId === acc.id" class="btn btn-secondary btn-xs">刷新</button>
              <button @click="openEditModal(acc)" class="btn btn-secondary btn-xs">编辑</button>
              <button @click="deleteAccount(acc)" class="btn btn-xs text-rose-400 hover:bg-rose-500/15">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Add / Edit Account Modal -->
    <div v-if="showAccountModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div class="card w-full max-w-lg max-h-[90vh] overflow-y-auto p-6 space-y-4">
        <div class="flex items-center justify-between">
          <h3 class="text-base font-bold text-white">{{ editingAccount ? '编辑 Kiro 账号' : '添加 Kiro 账号' }}</h3>
          <button @click="showAccountModal = false" class="text-gray-400 hover:text-white text-lg">✕</button>
        </div>

        <div class="space-y-3 text-xs">
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-gray-400 mb-1">认证方式</label>
              <select v-model="form.auth_method" class="input w-full">
                <option value="social">Social (Google / GitHub)</option>
                <option value="idc">AWS Builder ID / IdC (OIDC)</option>
              </select>
            </div>
            <div>
              <label class="block text-gray-400 mb-1">AWS Region</label>
              <input v-model="form.region" type="text" class="input w-full" placeholder="us-east-1" />
            </div>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-gray-400 mb-1">邮箱（可选，刷新时自动识别）</label>
              <input v-model="form.email" type="text" class="input w-full" placeholder="user@example.com" />
            </div>
            <div>
              <label class="block text-gray-400 mb-1">登录来源 (Provider)</label>
              <input v-model="form.provider" type="text" class="input w-full" placeholder="Google / Github / BuilderId" />
            </div>
          </div>

          <div>
            <label class="block text-gray-400 mb-1">Access Token</label>
            <textarea v-model="form.access_token" rows="2" class="input w-full font-mono text-[11px]" placeholder="aoaA..." />
          </div>

          <div>
            <label class="block text-gray-400 mb-1">Refresh Token（建议填写，支持自动续期）</label>
            <textarea v-model="form.refresh_token" rows="2" class="input w-full font-mono text-[11px]" placeholder="aorA..." />
          </div>

          <div>
            <label class="block text-gray-400 mb-1">Profile ARN（可选）</label>
            <input v-model="form.profile_arn" type="text" class="input w-full font-mono text-[11px]" placeholder="arn:aws:codewhisperer:us-east-1:...:profile/..." />
          </div>

          <template v-if="form.auth_method === 'idc'">
            <div class="rounded-xl border border-violet-500/25 bg-violet-500/5 p-3 space-y-2.5">
              <div class="text-[11px] font-semibold text-violet-300">AWS SSO OIDC 客户端凭据（用于 IdC / Builder ID 刷新）</div>
              <div class="grid grid-cols-2 gap-2.5">
                <div>
                  <label class="block text-gray-400 mb-1">Client ID</label>
                  <input v-model="form.client_id" type="text" class="input w-full font-mono text-[11px]" />
                </div>
                <div>
                  <label class="block text-gray-400 mb-1">Client ID Hash</label>
                  <input v-model="form.client_id_hash" type="text" class="input w-full font-mono text-[11px]" placeholder="可选，自动计算" />
                </div>
              </div>
              <div>
                <label class="block text-gray-400 mb-1">Client Secret</label>
                <input v-model="form.client_secret" type="password" class="input w-full font-mono text-[11px]" />
              </div>
              <div>
                <label class="block text-gray-400 mb-1">SSO Start URL（可选）</label>
                <input v-model="form.start_url" type="text" class="input w-full font-mono text-[11px]" placeholder="https://view.awsapps.com/start" />
              </div>
            </div>
          </template>

          <div>
            <label class="block text-gray-400 mb-1">备注</label>
            <input v-model="form.notes" type="text" class="input w-full" placeholder="可选备注" />
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button @click="showAccountModal = false" class="btn btn-secondary btn-sm">取消</button>
          <button @click="saveAccount" :disabled="saving" class="btn btn-primary btn-sm">
            {{ saving ? '保存中...' : '保存' }}
          </button>
        </div>
      </div>
    </div>

    <!-- Import Modal -->
    <div v-if="showImportModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div class="card w-full max-w-lg p-6 space-y-4">
        <div class="flex items-center justify-between">
          <h3 class="text-base font-bold text-white">导入 Kiro 账号</h3>
          <button @click="showImportModal = false" class="text-gray-400 hover:text-white text-lg">✕</button>
        </div>
        <p class="text-xs text-gray-400">
          支持粘贴 EasyLLM 导出的 JSON 数组，或直接粘贴单个 <code class="text-violet-300">kiro-auth-token.json</code> 文件内容。
        </p>
        <textarea
          v-model="importText"
          rows="8"
          class="input w-full font-mono text-[11px]"
          placeholder='{"accessToken": "...", "refreshToken": "...", "provider": "Google", "region": "us-east-1"}'
        />
        <div class="flex items-center justify-between">
          <label class="btn btn-secondary btn-sm cursor-pointer">
            选择 JSON 文件
            <input type="file" accept=".json" class="hidden" @change="handleImportFile" />
          </label>
          <div class="flex gap-2">
            <button @click="showImportModal = false" class="btn btn-secondary btn-sm">取消</button>
            <button @click="submitImport" :disabled="importing" class="btn btn-primary btn-sm">
              {{ importing ? '导入中...' : '开始导入' }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Toast -->
    <div
      v-if="toast.show"
      class="fixed bottom-5 right-5 z-50 px-4 py-2.5 rounded-xl text-xs font-medium shadow-xl border transition-all"
      :class="toast.type === 'error' ? 'bg-rose-950/90 text-rose-200 border-rose-500/40' : 'bg-emerald-950/90 text-emerald-200 border-emerald-500/40'"
    >
      {{ toast.message }}
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { kiroAPI } from '@/api'

const accounts = ref([])
const loading = ref(false)
const detectingLocal = ref(false)
const refreshingAll = ref(false)
const refreshingId = ref(null)
const activatingId = ref(null)
const wakingId = ref(null)
const selectedIds = ref([])

const searchQuery = ref('')
const tierFilter = ref('all')
const sortOrder = ref('default')
const viewMode = ref(localStorage.getItem('easyllm.kiro.viewMode') || 'grid')
const privacyMode = ref(localStorage.getItem('easyllm.kiro.privacyMode') === 'true')
const autoRefreshMinutes = ref(Number(localStorage.getItem('easyllm.kiro.autoRefresh') || 0))
let autoRefreshTimer = null

const showAccountModal = ref(false)
const editingAccount = ref(null)
const saving = ref(false)
const form = ref(defaultForm())

const showImportModal = ref(false)
const importText = ref('')
const importing = ref(false)

const toast = ref({ show: false, message: '', type: 'success' })
let toastTimer = null

function defaultForm() {
  return {
    email: '',
    auth_method: 'social',
    provider: '',
    region: 'us-east-1',
    access_token: '',
    refresh_token: '',
    profile_arn: '',
    client_id: '',
    client_secret: '',
    client_id_hash: '',
    start_url: '',
    notes: '',
  }
}

function showToast(message, type = 'success') {
  toast.value = { show: true, message, type }
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => {
    toast.value.show = false
  }, 3500)
}

function setViewMode(mode) {
  viewMode.value = mode
  localStorage.setItem('easyllm.kiro.viewMode', mode)
}

function togglePrivacyMode() {
  privacyMode.value = !privacyMode.value
  localStorage.setItem('easyllm.kiro.privacyMode', String(privacyMode.value))
}

function maskEmail(email) {
  if (!privacyMode.value || !email) return email || '未命名账号'
  const [user, domain] = email.split('@')
  if (!domain) return '***'
  const prefix = user.slice(0, 2)
  return `${prefix}***@${domain}`
}

function formatAuthBadge(acc) {
  const m = (acc.auth_method || 'social').toLowerCase() === 'idc' ? 'IdC' : 'Social'
  return acc.provider ? `${m} · ${acc.provider}` : m
}

function formatNum(v) {
  const n = Number(v || 0)
  return Number.isInteger(n) ? String(n) : n.toFixed(2)
}

function formatDate(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

function statusLabel(status) {
  switch (status) {
    case 'active': return '正常'
    case 'expired': return '已过期'
    case 'forbidden': return '受限'
    case 'error': return '异常'
    default: return status || '未知'
  }
}

function statusBadgeClass(status) {
  switch (status) {
    case 'active': return 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30'
    case 'expired': return 'bg-amber-500/15 text-amber-300 border border-amber-500/30'
    case 'forbidden':
    case 'error': return 'bg-rose-500/15 text-rose-300 border border-rose-500/30'
    default: return 'bg-gray-800 text-gray-300 border border-gray-700'
  }
}

function quotaTextClass(pct) {
  const p = Number(pct ?? 0)
  if (p >= 50) return 'text-emerald-400'
  if (p >= 20) return 'text-amber-400'
  return 'text-rose-400'
}

function quotaBarClass(pct) {
  const p = Number(pct ?? 0)
  if (p >= 50) return 'bg-gradient-to-r from-violet-500 to-emerald-400'
  if (p >= 20) return 'bg-gradient-to-r from-amber-500 to-yellow-400'
  return 'bg-gradient-to-r from-rose-600 to-rose-400'
}

const filteredAccounts = computed(() => {
  let list = [...accounts.value]
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter(a =>
      (a.email || '').toLowerCase().includes(q) ||
      (a.display_name || '').toLowerCase().includes(q) ||
      (a.subscription_title || '').toLowerCase().includes(q) ||
      (a.provider || '').toLowerCase().includes(q) ||
      (a.notes || '').toLowerCase().includes(q)
    )
  }
  if (tierFilter.value !== 'all') {
    list = list.filter(a => {
      const title = (a.subscription_title || '').toUpperCase()
      if (tierFilter.value === 'error') return a.status && a.status !== 'active'
      if (tierFilter.value === 'power') return title.includes('POWER')
      if (tierFilter.value === 'pro') return title.includes('PRO')
      if (tierFilter.value === 'free') return title.includes('FREE') || !title
      return true
    })
  }
  if (sortOrder.value === 'quota_high') {
    list.sort((a, b) => (b.credit_remaining || 0) - (a.credit_remaining || 0))
  } else if (sortOrder.value === 'quota_low') {
    list.sort((a, b) => (a.credit_remaining || 0) - (b.credit_remaining || 0))
  } else if (sortOrder.value === 'email') {
    list.sort((a, b) => (a.email || '').localeCompare(b.email || ''))
  }
  return list
})

const allSelected = computed(() =>
  filteredAccounts.value.length > 0 && selectedIds.value.length === filteredAccounts.value.length
)

function toggleSelectAll(e) {
  selectedIds.value = e.target.checked ? filteredAccounts.value.map(a => a.id) : []
}

async function fetchAccounts() {
  loading.value = true
  try {
    const data = await kiroAPI.list()
    accounts.value = Array.isArray(data) ? data : []
  } catch (err) {
    showToast(err.message || '加载 Kiro 账号失败', 'error')
  } finally {
    loading.value = false
  }
}

async function detectLocal() {
  detectingLocal.value = true
  try {
    const res = await kiroAPI.detectLocal()
    showToast(res.message || '已导入本地 Kiro 账号')
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '检测本地 Kiro 失败', 'error')
  } finally {
    detectingLocal.value = false
  }
}

function openAddModal() {
  editingAccount.value = null
  form.value = defaultForm()
  showAccountModal.value = true
}

function openEditModal(acc) {
  editingAccount.value = acc
  form.value = {
    email: acc.email || '',
    auth_method: acc.auth_method || 'social',
    provider: acc.provider || '',
    region: acc.region || 'us-east-1',
    access_token: acc.access_token || '',
    refresh_token: acc.refresh_token || '',
    profile_arn: acc.profile_arn || '',
    client_id: acc.client_id || '',
    client_secret: acc.client_secret || '',
    client_id_hash: acc.client_id_hash || '',
    start_url: acc.start_url || '',
    notes: acc.notes || '',
  }
  showAccountModal.value = true
}

async function saveAccount() {
  if (!form.value.access_token.trim() && !form.value.refresh_token.trim()) {
    showToast('请至少填写 Access Token 或 Refresh Token', 'error')
    return
  }
  saving.value = true
  try {
    const payload = { ...form.value }
    if (editingAccount.value) {
      await kiroAPI.update(editingAccount.value.id, payload)
      showToast('Kiro 账号已更新')
    } else {
      await kiroAPI.add(payload)
      showToast('Kiro 账号已添加')
    }
    showAccountModal.value = false
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '保存失败', 'error')
  } finally {
    saving.value = false
  }
}

async function activateAccount(acc) {
  activatingId.value = acc.id
  try {
    const res = await kiroAPI.activate(acc.id)
    showToast(res.synced_local ? '已切换并写入本地 ~/.aws/sso/cache/kiro-auth-token.json' : '已设为当前激活账号')
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '切换失败', 'error')
  } finally {
    activatingId.value = null
  }
}

async function refreshAccount(acc) {
  refreshingId.value = acc.id
  try {
    await kiroAPI.refresh(acc.id)
    showToast('配额刷新成功')
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '刷新失败', 'error')
    await fetchAccounts()
  } finally {
    refreshingId.value = null
  }
}

async function refreshAll() {
  refreshingAll.value = true
  try {
    const res = await kiroAPI.refreshAll()
    showToast(`刷新完成：成功 ${res.updated || 0}，失败 ${res.failed || 0}`, res.failed > 0 ? 'error' : 'success')
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '全局刷新失败', 'error')
  } finally {
    refreshingAll.value = false
  }
}

async function wakeupAccount(acc) {
  wakingId.value = acc.id
  try {
    const res = await kiroAPI.wakeup(acc.id)
    showToast(`${res.message} (${res.duration_ms}ms)`)
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '测活失败', 'error')
    await fetchAccounts()
  } finally {
    wakingId.value = null
  }
}

async function deleteAccount(acc) {
  if (!confirm(`确认删除 Kiro 账号 ${acc.email}？`)) return
  try {
    await kiroAPI.delete(acc.id)
    selectedIds.value = selectedIds.value.filter(id => id !== acc.id)
    showToast('账号已删除')
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '删除失败', 'error')
  }
}

async function deleteSelected() {
  if (!selectedIds.value.length) return
  if (!confirm(`确认批量删除选中的 ${selectedIds.value.length} 个 Kiro 账号？`)) return
  try {
    await kiroAPI.deleteMany(selectedIds.value)
    selectedIds.value = []
    showToast('已批量删除')
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '批量删除失败', 'error')
  }
}

function handleImportFile(e) {
  const file = e.target.files?.[0]
  if (!file) return
  const reader = new FileReader()
  reader.onload = () => {
    importText.value = String(reader.result || '')
  }
  reader.readAsText(file)
}

async function submitImport() {
  if (!importText.value.trim()) {
    showToast('请粘贴 JSON 内容', 'error')
    return
  }
  let parsed
  try {
    parsed = JSON.parse(importText.value)
  } catch {
    showToast('JSON 格式无效，请检查内容', 'error')
    return
  }
  importing.value = true
  try {
    const res = await kiroAPI.importAccounts(parsed)
    showToast(`成功导入 ${res.imported || 0} 个 Kiro 账号`)
    showImportModal.value = false
    importText.value = ''
    await fetchAccounts()
  } catch (err) {
    showToast(err.message || '导入失败', 'error')
  } finally {
    importing.value = false
  }
}

async function exportAccounts() {
  try {
    const data = await kiroAPI.exportJSON()
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `kiro-accounts-${new Date().toISOString().slice(0, 10)}.json`
    a.click()
    URL.revokeObjectURL(url)
    showToast('导出成功')
  } catch (err) {
    showToast(err.message || '导出失败', 'error')
  }
}

function setupAutoRefresh() {
  localStorage.setItem('easyllm.kiro.autoRefresh', String(autoRefreshMinutes.value))
  if (autoRefreshTimer) {
    clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
  if (autoRefreshMinutes.value > 0) {
    autoRefreshTimer = setInterval(() => {
      refreshAll()
    }, autoRefreshMinutes.value * 60 * 1000)
  }
}

onMounted(() => {
  fetchAccounts()
  setupAutoRefresh()
})

onUnmounted(() => {
  if (autoRefreshTimer) clearInterval(autoRefreshTimer)
  if (toastTimer) clearTimeout(toastTimer)
})
</script>
