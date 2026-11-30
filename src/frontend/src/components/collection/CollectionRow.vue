<script setup lang="ts">
import { computed, nextTick, ref, useId } from 'vue'

import { ApiError, errorMessage, isUncertain } from '@/api/client'
import type { CollectionItem, CollectionPatch, Condition } from '@/api/types'
import CardImage from '@/components/common/CardImage.vue'
import LangBadge from '@/components/common/LangBadge.vue'
import { useCollectionStore } from '@/stores/collection'
import { conditionLabel, CONDITIONS } from '@/utils/condition'
import { formatKrw, formatPrice, formatShortDate, isStale, sourceLabel, STALE_DAYS, variantLabel } from '@/utils/format'
import { parseQuantity, QUANTITY_ERROR } from '@/utils/quantity'

// 보유 카드 한 줄. 단가는 보유한 변형의 가격이고 카드 대표가와 다를 수 있다.
// 수정은 이 줄의 입력으로, 삭제는 그 자리에서 한 번 더 확인한다 (#14 Q5·Q6).
const props = defineProps<{ item: CollectionItem }>()
/** 바꾼 뒤 알릴 문구. 화면이 목록을 다시 받은 뒤 초점을 옮긴다 (남아 있으면 이 줄, 없으면 제목). */
const emit = defineEmits<{ changed: [message: string, id: number] }>()

const store = useCollectionStore()
const uid = useId()

const unit = computed(() => props.item.unitPrice)
const to = computed(() => ({ name: 'card', params: { id: props.item.card.id } }))

const mode = ref<'view' | 'edit' | 'confirm'>('view')
/** 지운 뒤 목록을 다시 받을 때까지 */
const gone = ref(false)
const busy = computed(() => !!store.busy[store.itemKey(props.item.id)])
const error = ref<string | null>(null)
const quantity = ref('')
const condition = ref<Condition>('near_mint')
/** 반영되었는지 모르는 요청이 있었는지. 취소할 때 목록을 다시 받는다. */
let uncertain = false

const editButton = ref<HTMLButtonElement>()
const deleteButton = ref<HTMLButtonElement>()
const cancelButton = ref<HTMLButtonElement>()
const quantityInput = ref<HTMLInputElement>()

async function openEdit() {
  quantity.value = String(props.item.quantity)
  condition.value = props.item.condition
  error.value = null
  mode.value = 'edit'
  await nextTick()
  quantityInput.value?.select()
}

async function openConfirm() {
  error.value = null
  mode.value = 'confirm'
  await nextTick()
  cancelButton.value?.focus()
}

async function cancel() {
  if (busy.value || mode.value === 'view') return
  const from = mode.value
  mode.value = 'view'
  error.value = null
  if (uncertain) {
    uncertain = false
    store.invalidate()
  }
  await nextTick()
  if (from === 'edit') editButton.value?.focus()
  else deleteButton.value?.focus()
}

/** 다른 곳에서 이미 지운 항목: 목록을 다시 받는다. */
function alreadyGone() {
  gone.value = true
  mode.value = 'view'
  emit('changed', '이미 삭제된 항목입니다.', props.item.id)
  store.invalidate()
}

function fail(e: unknown) {
  if (e instanceof ApiError && e.status === 404) {
    alreadyGone()
    return
  }
  uncertain ||= isUncertain(e)
  error.value = errorMessage(e)
}

async function save() {
  if (busy.value) return
  const n = parseQuantity(quantity.value)
  if (n === null) {
    error.value = QUANTITY_ERROR
    quantityInput.value?.focus()
    return
  }
  error.value = null
  const patch: CollectionPatch = {}
  // 반영 여부를 모르는 저장 뒤에는 화면의 값이 서버와 다를 수 있으므로 둘 다 보낸다.
  if (uncertain || n !== props.item.quantity) patch.quantity = n
  if (uncertain || condition.value !== props.item.condition) patch.condition = condition.value
  if (patch.quantity === undefined && patch.condition === undefined) {
    await cancel()
    return
  }
  try {
    if (!(await store.update(props.item.id, patch))) return
    uncertain = false
    mode.value = 'view'
    emit('changed', `${props.item.card.name}: 저장했습니다.`, props.item.id)
  } catch (e) {
    fail(e)
  }
}

async function remove() {
  if (busy.value) return
  error.value = null
  try {
    if (!(await store.remove(props.item.id))) return
    gone.value = true
    mode.value = 'view'
    emit('changed', `${props.item.card.name}: 삭제했습니다.`, props.item.id)
  } catch (e) {
    fail(e)
  }
}
</script>

<template>
  <li
    class="row"
    @keydown.esc="cancel"
  >
    <RouterLink
      class="thumb"
      :to="to"
      tabindex="-1"
      aria-hidden="true"
    >
      <CardImage
        :image-url="item.card.imageUrl"
        :from-ja="item.card.imageFromJa"
        :alt="item.card.name"
      />
    </RouterLink>
    <div class="info">
      <RouterLink
        class="name"
        :to="to"
      >
        {{ item.card.name }}
      </RouterLink>
      <span class="meta">
        <LangBadge :language="item.card.language" />
        <span class="set">{{ item.card.set.name }} · {{ item.card.localId }}</span>
      </span>
      <span class="meta">{{ variantLabel(item.variant) }} · {{ conditionLabel(item.condition) }} · {{ item.quantity.toLocaleString('ko-KR') }}장</span>
    </div>
    <div class="price">
      <template v-if="unit && item.valueKrw !== null">
        <span class="value">{{ formatKrw(item.valueKrw) }}</span>
        <span class="unit">1장 {{ formatKrw(unit.krw) }} ({{ formatPrice(unit) }})</span>
        <span class="unit">
          {{ sourceLabel(unit.source) }} · {{ formatShortDate(unit.date) }} 기준
          <span
            v-if="isStale(unit.date)"
            class="old"
            :title="`가격 기준일이 ${STALE_DAYS}일 넘게 지났습니다`"
          >오래된 가격</span>
        </span>
      </template>
      <template v-else>
        <span class="none">가격 없음</span>
        <span
          v-if="item.card.language === 'ko'"
          class="unit"
        >한글판 시세 없음</span>
      </template>
    </div>

    <form
      v-if="mode === 'edit'"
      class="actions edit"
      novalidate
      :aria-label="`${item.card.name} 수정`"
      @submit.prevent="save"
    >
      <label>
        <span>수량</span>
        <input
          ref="quantityInput"
          v-model="quantity"
          class="quantity"
          type="text"
          inputmode="numeric"
          autocomplete="off"
          maxlength="6"
          :aria-describedby="error ? `${uid}-error` : undefined"
        >
      </label>
      <label>
        <span>상태</span>
        <select v-model="condition">
          <option
            v-for="c in CONDITIONS"
            :key="c.value"
            :value="c.value"
          >
            {{ c.label }}
          </option>
        </select>
      </label>
      <button
        type="submit"
        class="primary"
        :disabled="busy"
      >
        {{ busy ? '저장하는 중…' : '저장' }}
      </button>
      <button
        type="button"
        :disabled="busy"
        @click="cancel"
      >
        취소
      </button>
    </form>
    <div
      v-else-if="mode === 'confirm'"
      class="actions"
      role="group"
      :aria-label="`${item.card.name} 삭제 확인`"
    >
      <button
        type="button"
        class="danger"
        :disabled="busy"
        @click="remove"
      >
        {{ busy ? '삭제하는 중…' : '정말 삭제' }}
      </button>
      <button
        ref="cancelButton"
        type="button"
        :disabled="busy"
        @click="cancel"
      >
        취소
      </button>
    </div>
    <div
      v-else-if="!gone"
      class="actions"
    >
      <button
        :id="`collection-edit-${item.id}`"
        ref="editButton"
        type="button"
        :aria-label="`${item.card.name} 수정`"
        @click="openEdit"
      >
        수정
      </button>
      <button
        ref="deleteButton"
        type="button"
        :aria-label="`${item.card.name} 삭제`"
        @click="openConfirm"
      >
        삭제
      </button>
    </div>
    <p
      v-if="error"
      :id="`${uid}-error`"
      class="error"
      role="alert"
    >
      {{ error }}
    </p>
  </li>
</template>

<style scoped>
.row {
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr);
  gap: var(--space-2) var(--space-3);
  align-items: start;
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-border);
}

.row:first-child {
  border-top: 0;
}

.thumb {
  grid-row: 1 / span 2;
  color: inherit;
  text-decoration: none;
}

.info,
.price {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.name {
  font-weight: 600;
  color: inherit;
  text-decoration: none;
  overflow-wrap: anywhere;
}

.name:hover {
  text-decoration: underline;
}

.meta {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  font-size: var(--font-sm);
  color: var(--color-text-muted);
}

.set {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.price {
  font-variant-numeric: tabular-nums;
}

.value {
  font-weight: 700;
}

.unit,
.none {
  color: var(--color-text-muted);
}

.unit {
  font-size: var(--font-sm);
}

.old {
  display: inline-block;
  padding: 0 0.4em;
  border: 1px solid var(--color-border);
  border-radius: 4px;
  font-size: 0.75rem;
  white-space: nowrap;
}

.actions {
  grid-column: 2 / -1;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: var(--space-2);
}

.actions button {
  min-height: 2.25rem;
  padding: 0 var(--space-3);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  background: var(--color-surface);
  font-size: var(--font-sm);
}

.actions button:disabled {
  opacity: 0.55;
  cursor: default;
}

.actions .primary {
  border-color: var(--color-accent);
  background: var(--color-accent);
  color: var(--color-accent-contrast);
  font-weight: 600;
}

.actions .danger {
  border-color: var(--color-danger);
  color: var(--color-danger);
  font-weight: 600;
}

.edit label {
  display: flex;
  flex-direction: column;
  min-width: 0;
  font-size: var(--font-sm);
}

.edit input,
.edit select {
  min-width: 0;
  max-width: 100%;
  min-height: 2.25rem;
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  background: var(--color-surface);
  font-size: var(--font-md);
}

.edit .quantity {
  width: 5rem;
}

.error {
  grid-column: 2 / -1;
  margin: 0;
  font-size: var(--font-sm);
  color: var(--color-danger);
}

@media (min-width: 640px) {
  .row {
    grid-template-columns: 56px minmax(0, 1fr) auto;
  }

  .price {
    align-items: flex-end;
    text-align: right;
  }
}
</style>
