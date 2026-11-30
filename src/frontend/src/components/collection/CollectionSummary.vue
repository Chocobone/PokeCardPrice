<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import type { CollectionSummary, Period } from '@/api/types'
import StateView from '@/components/common/StateView.vue'
import { useCollectionStore } from '@/stores/collection'
import { changeDirection, formatChangeRate, formatDate, formatKrw, formatKrwChange } from '@/utils/format'

// 총 평가액과 기간 증감. 모르는 값은 0 으로 쓰지 않고, 증감이 일부 항목의 값이면 몇 종 기준인지 함께 쓴다.
const PERIODS: { value: Period; label: string }[] = [
  { value: '7d', label: '7일' },
  { value: '30d', label: '30일' },
  { value: '90d', label: '90일' },
  { value: '1y', label: '1년' },
]

const store = useCollectionStore()
const period = ref<Period>('30d')

// 기간을 바꾸거나 컬렉션이 바뀌면 다시 부른다 (보관한 값이 있으면 스토어가 건너뛴다).
watch([period, () => store.version], () => void store.loadSummary(period.value), { immediate: true })

// 새 값을 받는 동안 이전 값을 흐리게 남긴다.
const last = ref<CollectionSummary | null>(null)
watch(
  () => store.summaries[period.value],
  (s) => {
    if (s) last.value = s
  },
  { immediate: true },
)
const shown = computed(() => store.summaries[period.value] ?? last.value)
const stale = computed(() => !!shown.value && !store.summaries[period.value])

const total = computed(() => (shown.value && shown.value.priced.items > 0 ? formatKrw(shown.value.totalKrw) : null))
const change = computed(() => {
  const s = shown.value
  if (!s || s.changeKrw === null) return null
  return {
    amount: formatKrwChange(s.changeKrw),
    rate: s.changeRate === null ? null : formatChangeRate(s.changeRate),
    dir: changeDirection(Number(s.changeKrw)),
  }
})
const num = (n: number) => n.toLocaleString('ko-KR')
</script>

<template>
  <section
    class="summary"
    aria-labelledby="summary-title"
  >
    <div class="head">
      <h2 id="summary-title">
        총 평가액
      </h2>
      <div
        class="tabs"
        role="group"
        aria-label="증감 기간"
      >
        <button
          v-for="p in PERIODS"
          :key="p.value"
          type="button"
          :aria-pressed="period === p.value"
          :class="{ active: period === p.value }"
          @click="period = p.value"
        >
          {{ p.label }}
        </button>
      </div>
    </div>

    <StateView
      v-if="store.summaryError"
      kind="error"
      :message="store.summaryError"
      retryable
      @retry="store.loadSummary(period)"
    />
    <div
      v-else-if="shown"
      class="body"
      :class="{ stale }"
      :aria-busy="stale"
    >
      <p
        class="total"
        :class="{ none: !total }"
      >
        {{ total ?? '평가할 가격 없음' }}
      </p>
      <template v-if="total">
        <p
          v-if="change"
          class="change"
        >
          <span :class="change.dir">
            <span aria-hidden="true">{{ change.dir === 'up' ? '▲' : change.dir === 'down' ? '▼' : '' }}</span>
            {{ change.amount }}<template v-if="change.rate"> ({{ change.rate }})</template>
          </span>
          <span class="since muted">{{ formatDate(shown.compareOn) }} 무렵 가격 대비</span>
        </p>
        <p
          v-else
          class="change muted"
        >
          {{ formatDate(shown.compareOn) }} 무렵의 비교할 가격 없음
        </p>
      </template>
      <ul class="notes muted">
        <li>보유 {{ num(shown.itemCount) }}종 · {{ num(shown.quantity) }}장</li>
        <li v-if="change && shown.comparable.items < shown.priced.items">
          증감은 {{ num(shown.comparable.items) }}종 기준 (가격이 있는 {{ num(shown.priced.items) }}종 중)
        </li>
        <li v-if="shown.unpriced.items > 0">
          가격 없음 {{ num(shown.unpriced.items) }}종 ({{ num(shown.unpriced.quantity) }}장)은 평가액에서 제외
        </li>
      </ul>
    </div>
    <StateView
      v-else
      kind="loading"
      message="평가액을 계산하는 중…"
    />
  </section>
</template>

<style scoped>
.summary {
  padding: var(--space-4);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  background: var(--color-surface);
}

.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2) var(--space-3);
}

h2 {
  margin: 0;
  font-size: var(--font-md);
  color: var(--color-text-muted);
}

.tabs {
  display: inline-flex;
  padding: 2px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  background: var(--color-surface-muted);
}

.tabs button {
  border: 0;
  border-radius: calc(var(--radius-md) - 2px);
  padding: var(--space-1) var(--space-3);
  background: transparent;
  color: var(--color-text-muted);
  font-weight: 600;
}

.tabs button.active {
  background: var(--color-surface);
  color: var(--color-text);
  box-shadow: var(--shadow-sm);
}

.body {
  font-variant-numeric: tabular-nums;
}

.stale {
  opacity: 0.55;
}

.total {
  margin: var(--space-2) 0 0;
  font-size: var(--font-2xl);
  font-weight: 700;
  line-height: 1.3;
  overflow-wrap: anywhere;
}

.total.none {
  font-size: var(--font-lg);
  color: var(--color-text-muted);
}

.change {
  margin: 0;
}

.since {
  margin-left: var(--space-2);
}

.up,
.down,
.flat {
  font-weight: 600;
}

.up {
  color: var(--color-up);
}

.down {
  color: var(--color-down);
}

.notes {
  margin: var(--space-3) 0 0;
  padding: 0;
  list-style: none;
  font-size: var(--font-sm);
}
</style>
