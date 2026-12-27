<script setup lang="ts">
import { Bell } from '@lucide/vue'
import { onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import { notificationPermission, notificationsSupported, requestNotifications } from '~/lib/notify'

const conf = useConfStore()
const { t } = useI18n()
const supported = ref(notificationsSupported())

async function onToggle(value: boolean) {
  if (!value) {
    conf.notifications = false
    toast(t('settings.notify.disabled'))
    return
  }
  if (await requestNotifications()) {
    conf.notifications = true
    toast.success(t('settings.notify.enabled'))
    return
  }
  conf.notifications = false
  toast.error(t('settings.notify.denied'))
}

onMounted(async () => {
  if (!supported.value || !conf.notifications) return
  if ((await notificationPermission()) !== 'granted') conf.notifications = false
})
</script>

<template>
  <div v-if="supported" class="flex flex-wrap items-center gap-3 px-4 py-3">
    <span class="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
      <Bell class="size-4" />
    </span>
    <div class="min-w-0 flex-1 space-y-0.5">
      <p class="text-sm font-medium">{{ $t('settings.notify') }}</p>
      <p class="text-xs text-muted-foreground">{{ $t('settings.notify.desc') }}</p>
    </div>
    <UiSwitch :model-value="conf.notifications" :aria-label="$t('settings.notify')" @update:model-value="onToggle" />
  </div>
</template>
