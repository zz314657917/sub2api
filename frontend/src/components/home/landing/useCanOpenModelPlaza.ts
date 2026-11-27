import { computed } from 'vue'
import { useAppStore, useAuthStore } from '@/stores'

/** Match the model plaza route guard without requiring a second settings request. */
export function useCanOpenModelPlaza() {
  const app = useAppStore()
  const auth = useAuthStore()
  return computed(() => app.cachedPublicSettings?.model_plaza_enabled === true && (!app.backendModeEnabled || auth.isAdmin))
}
