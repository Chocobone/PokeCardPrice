<script setup lang="ts">
import { computed, ref, useId } from 'vue'

import { errorMessage, isUncertain } from '@/api/client'
import type { CardDetail, Condition } from '@/api/types'
import { useCollectionStore } from '@/stores/collection'
import { representativeVariant } from '@/utils/cardPrice'
import { CONDITIONS } from '@/utils/condition'
import { variantLabel } from '@/utils/format'
import { parseQuantity, QUANTITY_ERROR } from '@/utils/quantity'

// 카드 상세의 "내 컬렉션에 추가". 카드가 바뀌면 화면이 key 로 새로 만들어, 늦게 온 결과가 다른 카드에 보이지 않는다.
// 다시 보내면 수량이 합산되므로 자동으로 다시 보내지 않고, 반영 여부를 모르면 확인을 안내한다.
const UNCERTAIN_TEXT =
  '추가되었는지 확인하지 못했습니다. 다시 추가하면 수량이 더해질 수 있으니 컬렉션에서 먼저 확인해 주세요.'

const props = defineProps<{ card: CardDetail }>()

const store = useCollectionStore()
const uid = useId()

const variant = ref(representativeVariant(props.card) ?? props.card.variants[0]?.variant ?? '')
const condition = ref<Condition>('near_mint')
const quantity = ref('1')
const busy = computed(() => !!store.busy[store.addKey(props.card.id)])

/** 결과. link 이면 컬렉션 링크를 함께 보인다. */
const result = ref<{ kind: 'ok' | 'error'; text: string; link: boolean } | null>(null)
const quantityError = ref(false)

async function submit() {
  if (busy.value) return
  result.value = null
  const n = parseQuantity(quantity.value)
  quantityError.value = n === null
  if (n === null) return
  try {
    const res = await store.add({ cardId: props.card.id, variant: variant.value, condition: condition.value, quantity: n })
    if (!res) return
    quantity.value = '1'
    const total = res.entry.quantity.toLocaleString('ko-KR')
    result.value = {
      kind: 'ok',
      text: res.merged ? `이미 있어 수량을 더했습니다 (모두 ${total}장).` : '컬렉션에 추가했습니다.',
      link: true,
    }
  } catch (e) {
    const uncertain = isUncertain(e)
    // 반영 여부를 모를 때 "다시 시도"를 권하면 수량이 두 배가 될 수 있다.
    result.value = {
      kind: 'error',
      text: uncertain ? UNCERTAIN_TEXT : errorMessage(e),
      link: uncertain,
    }
  }
}
</script>

<template>
  <section
    class="add"
    :aria-labelledby="`${uid}-title`"
  >
    <h2 :id="`${uid}-title`">
      내 컬렉션에 추가
    </h2>
    <p
      v-if="!card.variants.length"
      class="muted none"
    >
      추가할 수 있는 변형이 없습니다.
    </p>
    <form
      v-else
      novalidate
      @submit.prevent="submit"
    >
      <label>
        <span>변형</span>
        <select v-model="variant">
          <option
            v-for="v in card.variants"
            :key="v.variant"
            :value="v.variant"
          >
            {{ variantLabel(v.variant) }}
          </option>
        </select>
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
      <label class="quantity">
        <span>수량</span>
        <input
          v-model="quantity"
          type="text"
          inputmode="numeric"
          autocomplete="off"
          maxlength="6"
          :aria-invalid="quantityError"
          :aria-describedby="quantityError ? `${uid}-error` : undefined"
        >
      </label>
      <button
        type="submit"
        :disabled="busy"
      >
        {{ busy ? '추가하는 중…' : '추가' }}
      </button>
    </form>
    <p
      v-if="quantityError"
      :id="`${uid}-error`"
      class="message error"
      role="alert"
    >
      {{ QUANTITY_ERROR }}
    </p>
    <div aria-live="polite">
      <p
        v-if="result"
        class="message"
        :class="result.kind"
      >
        {{ result.text }}
        <RouterLink
          v-if="result.link"
          to="/collection"
        >
          내 컬렉션 보기
        </RouterLink>
      </p>
    </div>
  </section>
</template>

<style scoped>
.add {
  margin-top: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  background: var(--color-surface);
}

h2 {
  margin: 0 0 var(--space-2);
  font-size: var(--font-sm);
  font-weight: 400;
  color: var(--color-text-muted);
}

form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: var(--space-2) var(--space-3);
}

label {
  display: flex;
  flex-direction: column;
  flex: 1 1 9rem;
  min-width: 0;
  font-size: var(--font-sm);
}

label.quantity {
  flex: 0 1 5rem;
}

select,
input {
  width: 100%;
  min-width: 0;
  min-height: 2.5rem;
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  background: var(--color-surface);
  font-size: var(--font-md);
}

input[aria-invalid='true'] {
  border-color: var(--color-danger);
}

button {
  min-height: 2.5rem;
  padding: 0 var(--space-4);
  border: 0;
  border-radius: var(--radius-sm);
  background: var(--color-accent);
  color: var(--color-accent-contrast);
  font-weight: 600;
}

button:disabled {
  opacity: 0.55;
  cursor: default;
}

.none {
  margin: 0;
}

.message {
  margin: var(--space-2) 0 0;
  font-size: var(--font-sm);
}

.error {
  color: var(--color-danger);
}
</style>
