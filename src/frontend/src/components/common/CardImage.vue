<script setup lang="ts">
import { computed, ref, watch } from 'vue'

// TCGdex 카드 이미지. imageUrl 은 확장자 없는 기본 주소이고, 크기에 맞춰 "/low.webp"·"/high.webp" 를 붙인다.
// 이미지가 없거나 불러오지 못하면 대체 화면을 보여 준다.
const props = withDefaults(
  defineProps<{
    imageUrl: string | null
    alt: string
    /** 연결된 일본판 카드의 사진인지. 사진이 보일 때만 표기한다. */
    fromJa?: boolean
    size?: 'low' | 'high'
  }>(),
  { fromJa: false, size: 'low' },
)

const failed = ref(false)
watch(
  () => props.imageUrl,
  () => (failed.value = false),
)
const src = computed(() => (props.imageUrl && !failed.value ? `${props.imageUrl}/${props.size}.webp` : null))
</script>

<template>
  <div class="card-image">
    <img
      v-if="src"
      :src="src"
      :alt="fromJa ? `${alt} (일본판 이미지)` : alt"
      loading="lazy"
      decoding="async"
      @error="failed = true"
    >
    <div
      v-else
      class="placeholder"
      role="img"
      :aria-label="`${alt} (이미지 없음)`"
    >
      <span aria-hidden="true">이미지<br>없음</span>
    </div>
    <span
      v-if="src && fromJa"
      class="from-ja"
      aria-hidden="true"
    ><span class="full">일본판 이미지</span><span class="short">일본판</span></span>
  </div>
</template>

<style scoped>
.card-image {
  position: relative;
  container-type: inline-size;
  aspect-ratio: 63 / 88;
  width: 100%;
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--color-surface-muted);
}

img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.placeholder {
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
  border: 1px dashed var(--color-border);
  border-radius: inherit;
  color: var(--color-text-muted);
  font-size: 0.7rem;
  text-align: center;
  line-height: 1.3;
}

/* 사진 위에 얹으므로 밝음·어두움과 관계없이 같은 색을 쓴다. */
.from-ja {
  position: absolute;
  inset: auto 0 0;
  padding: 2px 4px;
  background: rgb(0 0 0 / 72%);
  color: #fff;
  font-size: 0.7rem;
  line-height: 1.3;
  text-align: center;
  white-space: nowrap;
}

.short {
  display: none;
}

/* 순위의 작은 사진(40px)에는 짧은 표기를 쓴다. */
@container (max-width: 80px) {
  .from-ja {
    padding: 1px 0;
    font-size: 0.625rem;
  }

  .full {
    display: none;
  }

  .short {
    display: inline;
  }
}
</style>
