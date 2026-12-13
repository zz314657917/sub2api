<template>
  <fieldset class="home-publication" :disabled="disabled">
    <label><input v-model="enabled" type="checkbox" /> {{ en ? 'Publish selected plans on the homepage' : '首页展示总开关' }}</label>
    <p>{{ en ? 'Only plans marked for homepage display are public. Closing the gallery also hides these results.' : '仅公开测试计划中勾选「首页显示」的结果。关闭广场或此开关后，首页将隐藏全部测试结果。' }}</p>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, getCurrentInstance } from 'vue'
defineProps<{ disabled?: boolean }>()
const enabled = defineModel<boolean>('enabled', { default: false })
const vm = getCurrentInstance()
const en = computed(() => vm?.appContext.config.globalProperties.$i18n?.locale?.startsWith('en'))
</script>

<style scoped>
.home-publication { display:grid; gap:6px; min-width:0; border:0; padding:0 }
label { display:flex; align-items:center; gap:8px; font-weight:600 }
p { margin:0; font-size:13px; line-height:1.6; color:var(--text-secondary,inherit) }
</style>
