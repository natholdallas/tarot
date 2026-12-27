import { useLocalStorage } from '@vueuse/core'

type Conf = {
  isSidebarOpen: boolean
  chatSelfAlign: 'right' | 'left'
  notifications: boolean
}

export const useConfStore = defineStore('conf', () => {
  const conf = useLocalStorage<Conf>(
    'conf',
    { isSidebarOpen: false, chatSelfAlign: 'right', notifications: false },
    { mergeDefaults: true },
  )

  const isSidebarOpen = computed({
    get: () => conf.value.isSidebarOpen,
    set: (value: boolean) => {
      conf.value.isSidebarOpen = value
    },
  })
  const chatSelfAlign = computed({
    get: () => conf.value.chatSelfAlign,
    set: (value: 'right' | 'left') => {
      conf.value.chatSelfAlign = value
    },
  })
  const notifications = computed({
    get: () => conf.value.notifications,
    set: (value: boolean) => {
      conf.value.notifications = value
    },
  })

  return { isSidebarOpen, chatSelfAlign, notifications }
})
