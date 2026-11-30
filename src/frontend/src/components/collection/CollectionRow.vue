<script setup lang="ts">
import { computed } from 'vue'

import type { CollectionItem } from '@/api/types'
import CardImage from '@/components/common/CardImage.vue'
import LangBadge from '@/components/common/LangBadge.vue'
import { conditionLabel } from '@/utils/condition'
import { formatKrw, formatPrice, formatShortDate, isStale, sourceLabel, STALE_DAYS, variantLabel } from '@/utils/format'

// 보유 카드 한 줄. 단가는 보유한 변형의 가격이고 카드 대표가와 다를 수 있다.
const props = defineProps<{ item: CollectionItem }>()

const unit = computed(() => props.item.unitPrice)
const to = computed(() => ({ name: 'card', params: { id: props.item.card.id } }))
</script>

<template>
  <li class="row">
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

@media (min-width: 640px) {
  .row {
    grid-template-columns: 56px minmax(0, 1fr) auto;
  }

  .thumb {
    grid-row: auto;
  }

  .price {
    align-items: flex-end;
    text-align: right;
  }
}
</style>
