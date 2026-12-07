<template>
  <div class="flex flex-col h-full bg-white dark:bg-zinc-950 lg:border-r border-zinc-200 dark:border-zinc-800">
    <!-- 顶部搜索栏、过滤 Tab 与一键/批量操作条 -->
    <div class="p-3 border-b border-zinc-200 dark:border-zinc-800 space-y-2 shrink-0">
      <div class="flex items-center space-x-2">
        <div class="relative flex-1">
          <svg class="w-4 h-4 absolute left-2.5 top-2.5 text-zinc-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"></path>
          </svg>
          <input
            v-model="searchQuery"
            type="text"
            placeholder="搜索发件人、主题、验证码..."
            class="w-full pl-8 pr-3 py-1.5 text-xs bg-zinc-100 dark:bg-zinc-900 border border-transparent focus:border-blue-500 rounded-lg text-zinc-900 dark:text-zinc-100 placeholder-zinc-400 focus:outline-none transition"
          />
        </div>
        <button
          @click="$emit('refresh-current')"
          :disabled="isRefreshing"
          class="p-2 rounded-lg text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-200 hover:bg-zinc-100 dark:hover:bg-zinc-800 transition disabled:opacity-50"
          :title="isRefreshing ? '正在同步...' : '刷新当前邮箱邮件'"
        >
          <svg class="w-4 h-4" :class="{ 'animate-spin': isRefreshing }" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"></path>
          </svg>
        </button>
      </div>

      <!-- 子过滤 Tab (All / Unread / Code Radar) -->
      <div class="flex items-center space-x-1 bg-zinc-100 dark:bg-zinc-900 p-1 rounded-lg text-xs font-medium">
        <button
          @click="subFilter = 'all'"
          class="flex-1 py-1 rounded-md text-center transition"
          :class="subFilter === 'all' ? 'bg-white dark:bg-zinc-800 text-zinc-900 dark:text-zinc-100 shadow-sm' : 'text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-300'"
        >
          全部 ({{ totalCount }})
        </button>
        <button
          @click="subFilter = 'unread'"
          class="flex-1 py-1 rounded-md text-center transition"
          :class="subFilter === 'unread' ? 'bg-white dark:bg-zinc-800 text-zinc-900 dark:text-zinc-100 shadow-sm' : 'text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-300'"
        >
          未读 ({{ unreadCount }})
        </button>
        <button
          @click="subFilter = 'code'"
          class="flex-1 py-1 rounded-md text-center transition flex items-center justify-center space-x-1"
          :class="subFilter === 'code' ? 'bg-white dark:bg-zinc-800 text-blue-600 dark:text-blue-400 shadow-sm' : 'text-zinc-500 hover:text-zinc-800 dark:hover:text-zinc-300'"
        >
          <span>⚡ 验证码</span>
          <span v-if="codeCount > 0" class="text-[10px] px-1 bg-blue-100 dark:bg-blue-900/60 rounded">
            {{ codeCount }}
          </span>
        </button>
      </div>

      <!-- 快捷一键操作条 (非多选态) -->
      <div
        v-if="!selectionActive"
        class="flex flex-wrap items-center justify-between gap-1.5 pt-0.5 text-[11px]"
      >
        <button
          @click="enterSelectionMode"
          :disabled="filteredMails.length === 0 || isBatchBusy"
          class="px-2 py-1 rounded-md border border-zinc-200 dark:border-zinc-700/80 text-zinc-600 dark:text-zinc-300 hover:bg-zinc-100 dark:hover:bg-zinc-800 transition disabled:opacity-40 flex items-center space-x-1"
          title="开启批量勾选模式（支持 Shift 连选）"
          data-testid="enter-batch-mode"
        >
          <span>☑</span>
          <span>批量选择</span>
        </button>

        <div class="flex items-center space-x-1.5">
          <button
            @click="triggerMarkAllRead"
            :disabled="filteredUnreadCount === 0 || isBatchBusy"
            class="px-2 py-1 rounded-md border border-blue-200 dark:border-blue-900/70 bg-blue-50/70 dark:bg-blue-950/40 text-blue-700 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/60 transition disabled:opacity-40 font-medium inline-flex items-center space-x-1"
            :title="`将当前筛选视图中全部 ${filteredUnreadCount} 封未读邮件标记为已读（同步远端）`"
            data-testid="mark-all-read-btn"
          >
            <span
              v-if="batchStatus?.active && (batchStatus.action === 'read' || batchStatus.action === 'unread')"
              class="w-3 h-3 border-2 border-blue-400/40 border-t-blue-600 dark:border-t-blue-300 rounded-full animate-spin shrink-0"
            ></span>
            <span>{{ batchStatus?.active && (batchStatus.action === 'read' || batchStatus.action === 'unread') ? '同步中...' : '✓ 一键已读' }}<span v-if="!batchStatus?.active && filteredUnreadCount > 0" class="ml-0.5 font-mono">({{ filteredUnreadCount }})</span></span>
          </button>

          <button
            @click="triggerDeleteAll"
            :disabled="filteredMails.length === 0 || isBatchBusy"
            class="px-2 py-1 rounded-md border border-rose-200 dark:border-rose-900/60 bg-rose-50/60 dark:bg-rose-950/30 text-rose-600 dark:text-rose-400 hover:bg-rose-100 dark:hover:bg-rose-950/60 transition disabled:opacity-40 font-medium inline-flex items-center space-x-1"
            :title="`删除当前筛选视图中的全部 ${filteredMails.length} 封邮件（同步远端）`"
            data-testid="delete-all-btn"
          >
            <span
              v-if="batchStatus?.active && batchStatus.action === 'delete'"
              class="w-3 h-3 border-2 border-rose-400/40 border-t-rose-600 dark:border-t-rose-300 rounded-full animate-spin shrink-0"
            ></span>
            <span>{{ batchStatus?.active && batchStatus.action === 'delete' ? '删除中...' : '🗑 一键删除' }}</span>
          </button>
        </div>
      </div>

      <!-- 批量多选工具条 (多选态) -->
      <div
        v-else
        class="p-2 rounded-lg bg-blue-50/90 dark:bg-blue-950/50 border border-blue-200 dark:border-blue-900/70 space-y-1.5 text-[11px]"
        data-testid="batch-action-bar"
      >
        <div class="flex items-center justify-between gap-2">
          <label class="flex items-center space-x-1.5 cursor-pointer select-none text-blue-800 dark:text-blue-200 font-medium">
            <input
              type="checkbox"
              :checked="allDisplayedSelected"
              :indeterminate="someDisplayedSelected"
              @change="toggleSelectDisplayed"
              class="w-3.5 h-3.5 rounded accent-blue-600 cursor-pointer"
              data-testid="batch-select-all"
            />
            <span>已选 <b class="font-mono">{{ selectedCount }}</b> / {{ filteredMails.length }}</span>
          </label>

          <div class="flex items-center space-x-2">
            <button
              v-if="filteredMails.length > displayedMails.length && selectedCount < filteredMails.length"
              @click="selectAllFiltered"
              class="text-blue-600 dark:text-blue-400 hover:underline font-medium"
            >
              全选 {{ filteredMails.length }} 封
            </button>
            <button
              @click="exitSelectionMode"
              :disabled="isBatchBusy"
              class="text-zinc-500 hover:text-zinc-800 dark:text-zinc-400 dark:hover:text-zinc-200 disabled:opacity-40"
              data-testid="exit-batch-mode"
            >
              取消
            </button>
          </div>
        </div>

        <div class="flex items-center space-x-1.5">
          <button
            @click="triggerBatchRead(true)"
            :disabled="selectedCount === 0 || isBatchBusy"
            class="flex-1 py-1 px-2 rounded bg-white dark:bg-zinc-900 border border-blue-200 dark:border-blue-800 text-blue-700 dark:text-blue-300 hover:bg-blue-100/70 dark:hover:bg-blue-900/50 transition disabled:opacity-40 font-medium"
            data-testid="batch-mark-read-btn"
          >
            标为已读
          </button>
          <button
            @click="triggerBatchRead(false)"
            :disabled="selectedCount === 0 || isBatchBusy"
            class="flex-1 py-1 px-2 rounded bg-white dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-700 text-zinc-700 dark:text-zinc-300 hover:bg-zinc-100 dark:hover:bg-zinc-800 transition disabled:opacity-40 font-medium"
            data-testid="batch-mark-unread-btn"
          >
            标为未读
          </button>
          <button
            @click="triggerBatchDelete"
            :disabled="selectedCount === 0 || isBatchBusy"
            class="flex-1 py-1 px-2 rounded bg-rose-600 hover:bg-rose-700 text-white transition disabled:opacity-40 font-medium"
            data-testid="batch-delete-btn"
          >
            删除 ({{ selectedCount }})
          </button>
        </div>
      </div>

      <!-- 批量 / 一键操作实时同步进度横幅（远端同步期间清晰可见，杜绝只灰按钮误以为卡死） -->
      <div
        v-if="batchStatus?.active"
        class="p-2.5 rounded-lg border text-[11px] space-y-1.5 shadow-sm"
        :class="batchStatus.action === 'delete'
          ? 'bg-rose-50/90 dark:bg-rose-950/50 border-rose-200 dark:border-rose-900/70 text-rose-700 dark:text-rose-300'
          : 'bg-blue-50/90 dark:bg-blue-950/50 border-blue-200 dark:border-blue-900/70 text-blue-700 dark:text-blue-300'"
        data-testid="batch-progress-banner"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center space-x-1.5 min-w-0">
            <span
              class="w-3.5 h-3.5 border-2 rounded-full animate-spin shrink-0"
              :class="batchStatus.action === 'delete'
                ? 'border-rose-300 dark:border-rose-700 border-t-rose-600 dark:border-t-rose-300'
                : 'border-blue-300 dark:border-blue-700 border-t-blue-600 dark:border-t-blue-300'"
            ></span>
            <span class="font-semibold truncate">{{ batchStatus.label }}</span>
          </div>
          <span class="font-mono text-[10px] shrink-0 opacity-85">
            <template v-if="batchStatus.processed > 0 && batchStatus.total > 0">
              {{ batchStatus.processed }}/{{ batchStatus.total }} ·
            </template>
            {{ batchStatus.elapsedSec }}s
          </span>
        </div>

        <div class="text-[10px] opacity-85 truncate">
          {{ batchStatus.stage }}
        </div>

        <!-- 进度条：首批请求中脉冲动效，多批续传实时百分比推进 -->
        <div
          class="w-full h-1.5 rounded-full overflow-hidden"
          :class="batchStatus.action === 'delete' ? 'bg-rose-200/70 dark:bg-rose-900/60' : 'bg-blue-200/70 dark:bg-blue-900/60'"
        >
          <div
            v-if="batchStatus.processed > 0 && batchStatus.total > 0"
            class="h-full rounded-full transition-all duration-300 ease-out"
            :class="batchStatus.action === 'delete' ? 'bg-rose-600 dark:bg-rose-400' : 'bg-blue-600 dark:bg-blue-400'"
            :style="{ width: `${Math.max(8, Math.min(100, Math.round((batchStatus.processed / batchStatus.total) * 100)))}%` }"
          ></div>
          <div
            v-else
            class="h-full w-2/3 rounded-full animate-pulse"
            :class="batchStatus.action === 'delete' ? 'bg-rose-500/80 dark:bg-rose-400/80' : 'bg-blue-500/80 dark:bg-blue-400/80'"
          ></div>
        </div>
      </div>
    </div>

    <!-- 邮件卡片列表 -->
    <div class="flex-1 overflow-y-auto divide-y divide-zinc-100 dark:divide-zinc-800/60">
      <!-- 邮件卡片列表 (虚拟增量加载，保障海量邮件丝滑滑动) -->
      <div
        v-for="(mail, idx) in displayedMails"
        :key="mail.id"
        @click="handleCardClick(mail, idx, $event)"
        class="p-3 cursor-pointer transition select-none hover:bg-zinc-50 dark:hover:bg-zinc-900/80 group relative"
        :class="{
          'bg-blue-50/70 dark:bg-blue-950/40': selectedIds.has(mail.id),
          'bg-blue-50/50 dark:bg-blue-950/30 border-l-4 border-l-blue-600': selectedEmail?.id === mail.id && !selectedIds.has(mail.id),
          'border-l-4 border-l-blue-500': selectedIds.has(mail.id),
          'font-medium': !mail.is_read
        }"
      >
        <div class="flex items-start justify-between gap-2 mb-1">
          <div class="flex items-center space-x-2 truncate">
            <!-- 多选复选框（多选态常显，常态悬停轻显） -->
            <input
              type="checkbox"
              :checked="selectedIds.has(mail.id)"
              @click.stop="handleCheckboxToggle(mail.id, idx, $event)"
              class="w-3.5 h-3.5 rounded accent-blue-600 shrink-0 cursor-pointer transition-opacity"
              :class="selectionActive ? 'opacity-100' : 'opacity-0 group-hover:opacity-100 w-0 group-hover:w-3.5'"
              :aria-label="`选择邮件 ${mail.subject}`"
            />

            <!-- 未读蓝点 -->
            <span
              v-if="!mail.is_read"
              class="w-2 h-2 rounded-full bg-blue-600 shrink-0"
              title="未读"
            ></span>
            <span class="text-xs text-zinc-900 dark:text-zinc-100 truncate">
              {{ mail.sender_name || mail.sender_address }}
            </span>
          </div>
          <span class="text-[10px] text-zinc-400 shrink-0 whitespace-nowrap">
            {{ formatRelativeTime(mail.received_at) }}
          </span>
        </div>

        <!-- 主题 -->
        <div class="text-xs text-zinc-800 dark:text-zinc-200 mb-1 truncate leading-snug">
          {{ mail.subject || '(无主题)' }}
        </div>

        <!-- 纯文本摘要 -->
        <div class="text-[11px] text-zinc-500 dark:text-zinc-400 line-clamp-2 leading-relaxed mb-1.5">
          {{ mail.body_preview || '(无内容摘要)' }}
        </div>

        <!-- 底部元信息条：所属账号、垃圾邮件标签、验证码一键复制 -->
        <div class="flex items-center justify-between mt-2 pt-1.5 border-t border-zinc-100/80 dark:border-zinc-800/40">
          <div class="flex items-center space-x-1.5 truncate">
            <!-- 所属账号 Badge -->
            <span class="text-[10px] px-1.5 py-0.5 rounded bg-zinc-100 dark:bg-zinc-800 text-zinc-500 dark:text-zinc-400 font-mono truncate max-w-[140px]">
              {{ mail.account_email }}
            </span>
            <span v-if="mail.is_junk" class="text-[10px] px-1.5 py-0.5 rounded bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300 font-medium">
              垃圾箱
            </span>
          </div>

          <!-- 验证码微卡片 -->
          <div
            v-if="mail.extracted_code"
            @click.stop="quickCopy(mail.extracted_code, mail.id)"
            class="flex items-center space-x-1.5 px-2 py-0.5 rounded bg-blue-50 dark:bg-blue-950/50 border border-blue-200 dark:border-blue-900/60 text-blue-700 dark:text-blue-300 hover:bg-blue-100 dark:hover:bg-blue-900/80 transition cursor-pointer shrink-0"
            :title="copiedId === mail.id ? '已复制！' : '点击直接复制验证码'"
          >
            <span class="text-[10px]">⚡</span>
            <span class="font-mono text-xs font-bold tracking-wider">{{ mail.extracted_code }}</span>
            <span class="text-[10px] opacity-70">{{ copiedId === mail.id ? '✔' : '复制' }}</span>
          </div>
        </div>
      </div>

      <!-- 加载更多条目 (避免海量邮件一次性生成 DOM 导致卡顿) -->
      <div
        v-if="filteredMails.length > displayedMails.length"
        class="p-3 text-center bg-zinc-50 dark:bg-zinc-900/50 border-t border-zinc-100 dark:border-zinc-800"
      >
        <button
          @click="displayLimit += 50"
          class="w-full py-1.5 px-3 text-xs rounded-lg bg-white dark:bg-zinc-800 border border-zinc-200 dark:border-zinc-700 text-zinc-700 dark:text-zinc-300 hover:bg-zinc-100 dark:hover:bg-zinc-700 transition font-medium"
        >
          加载更多 (剩余 {{ filteredMails.length - displayedMails.length }} 封)
        </button>
      </div>

      <!-- 空白占位 -->
      <div v-if="filteredMails.length === 0" class="p-8 text-center text-xs text-zinc-400 space-y-2">
        <svg class="w-8 h-8 mx-auto opacity-30" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"></path>
        </svg>
        <div>暂无匹配邮件</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch } from 'vue';
import type { StoredEmail } from '../../db';
import type { BatchProgressStatus } from '../../types/api';

const props = defineProps<{
  emails: StoredEmail[];
  selectedEmail: StoredEmail | null;
  isRefreshing?: boolean;
  isBatchBusy?: boolean;
  batchStatus?: BatchProgressStatus | null;
  scopeKey?: string;
}>();

const emit = defineEmits<{
  (e: 'select', email: StoredEmail): void;
  (e: 'refresh-current'): void;
  (e: 'batch-read', payload: { ids: string[]; isRead: boolean }): void;
  (e: 'batch-delete', payload: { ids: string[]; onConfirmed?: () => void }): void;
  (e: 'mark-all-read', payload: { subFilter: 'all' | 'unread' | 'code'; search: string; targetIds: string[]; count: number }): void;
  (e: 'delete-all', payload: { subFilter: 'all' | 'unread' | 'code'; search: string; targetIds: string[]; count: number }): void;
}>();

const searchQuery = ref('');
const subFilter = ref<'all' | 'unread' | 'code'>('all');
const copiedId = ref<string | null>(null);

// 批量选择状态
const isSelectionMode = ref(false);
const selectedIds = ref<Set<string>>(new Set());
const lastClickedIdx = ref<number | null>(null);

// 虚拟增量加载限制 (初始 50 封，按需递增)
const displayLimit = ref(50);

const totalCount = computed(() => props.emails.length);
const unreadCount = computed(() => props.emails.filter(e => !e.is_read).length);
const codeCount = computed(() => props.emails.filter(e => Boolean(e.extracted_code)).length);

const filteredMails = computed(() => {
  let list = props.emails;

  if (subFilter.value === 'unread') {
    list = list.filter(e => !e.is_read);
  } else if (subFilter.value === 'code') {
    list = list.filter(e => Boolean(e.extracted_code));
  }

  if (searchQuery.value.trim()) {
    const q = searchQuery.value.toLowerCase().trim();
    list = list.filter(e =>
      e.subject?.toLowerCase().includes(q) ||
      e.sender_name?.toLowerCase().includes(q) ||
      e.sender_address?.toLowerCase().includes(q) ||
      e.account_email?.toLowerCase().includes(q) ||
      e.extracted_code?.toLowerCase().includes(q) ||
      e.body_preview?.toLowerCase().includes(q)
    );
  }

  return list;
});

const displayedMails = computed(() => filteredMails.value.slice(0, displayLimit.value));
const filteredUnreadMails = computed(() => filteredMails.value.filter(e => !e.is_read));
const filteredUnreadCount = computed(() => filteredUnreadMails.value.length);

const selectionActive = computed(() => isSelectionMode.value || selectedIds.value.size > 0);
const selectedCount = computed(() => selectedIds.value.size);

const allDisplayedSelected = computed(() => {
  if (displayedMails.value.length === 0) return false;
  return displayedMails.value.every(m => selectedIds.value.has(m.id));
});

const someDisplayedSelected = computed(() => {
  if (displayedMails.value.length === 0) return false;
  let hits = 0;
  for (const m of displayedMails.value) {
    if (selectedIds.value.has(m.id)) hits++;
  }
  return hits > 0 && hits < displayedMails.value.length;
});

// 切换视图作用域、子过滤或搜索词时自动清空选中，防止误操作不可见邮件
watch([() => props.scopeKey, searchQuery, subFilter], () => {
  displayLimit.value = 50;
  exitSelectionMode();
});

// 当邮件被删除或移出当前列表时自动清理失效选中 ID
watch(filteredMails, (list) => {
  if (selectedIds.value.size === 0) return;
  const validSet = new Set(list.map(m => m.id));
  const next = new Set<string>();
  let changed = false;
  for (const id of selectedIds.value) {
    if (validSet.has(id)) {
      next.add(id);
    } else {
      changed = true;
    }
  }
  if (changed) {
    selectedIds.value = next;
  }
});

function enterSelectionMode() {
  isSelectionMode.value = true;
}

function exitSelectionMode() {
  isSelectionMode.value = false;
  selectedIds.value = new Set();
  lastClickedIdx.value = null;
}

function handleCheckboxToggle(id: string, idx: number, evt: MouseEvent) {
  isSelectionMode.value = true;
  const next = new Set(selectedIds.value);

  if (evt.shiftKey && lastClickedIdx.value !== null) {
    const start = Math.min(lastClickedIdx.value, idx);
    const end = Math.max(lastClickedIdx.value, idx);
    const shouldSelect = !next.has(id);
    for (let i = start; i <= end; i++) {
      const m = displayedMails.value[i];
      if (m) {
        if (shouldSelect) next.add(m.id);
        else next.delete(m.id);
      }
    }
  } else {
    if (next.has(id)) {
      next.delete(id);
    } else {
      next.add(id);
    }
  }

  lastClickedIdx.value = idx;
  selectedIds.value = next;
}

function handleCardClick(mail: StoredEmail, idx: number, evt: MouseEvent) {
  if (isSelectionMode.value) {
    handleCheckboxToggle(mail.id, idx, evt);
    return;
  }
  emit('select', mail);
}

function toggleSelectDisplayed() {
  const next = new Set(selectedIds.value);
  if (allDisplayedSelected.value) {
    for (const m of displayedMails.value) {
      next.delete(m.id);
    }
  } else {
    for (const m of displayedMails.value) {
      next.add(m.id);
    }
  }
  selectedIds.value = next;
}

function selectAllFiltered() {
  selectedIds.value = new Set(filteredMails.value.map(m => m.id));
}

function triggerBatchRead(isRead: boolean) {
  const ids = Array.from(selectedIds.value);
  if (ids.length === 0) return;
  emit('batch-read', { ids, isRead });
  exitSelectionMode();
}

function triggerBatchDelete() {
  const ids = Array.from(selectedIds.value);
  if (ids.length === 0) return;
  emit('batch-delete', {
    ids,
    onConfirmed: () => exitSelectionMode(),
  });
}

function triggerMarkAllRead() {
  const unreadIds = filteredUnreadMails.value.map(m => m.id);
  if (unreadIds.length === 0) return;
  emit('mark-all-read', {
    subFilter: subFilter.value,
    search: searchQuery.value.trim(),
    targetIds: unreadIds,
    count: unreadIds.length,
  });
}

function triggerDeleteAll() {
  const allIds = filteredMails.value.map(m => m.id);
  if (allIds.length === 0) return;
  emit('delete-all', {
    subFilter: subFilter.value,
    search: searchQuery.value.trim(),
    targetIds: allIds,
    count: allIds.length,
  });
}

function quickCopy(code: string, id: string) {
  navigator.clipboard.writeText(code);
  copiedId.value = id;
  setTimeout(() => {
    if (copiedId.value === id) copiedId.value = null;
  }, 1500);
}

function formatRelativeTime(iso: string) {
  try {
    const diff = (Date.now() - new Date(iso).getTime()) / 1000;
    if (diff < 60) return '刚刚';
    if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
    if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
    return new Date(iso).toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' });
  } catch {
    return iso;
  }
}
</script>
