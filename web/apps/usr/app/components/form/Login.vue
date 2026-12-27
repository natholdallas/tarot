<script setup lang="ts">
import { toTypedSchema } from '@vee-validate/zod'
import z from 'zod'
import { LoginForm } from '~/lib/forms'
import type { LoginPayload } from '~/lib/forms'

const props = defineProps<{
  loading: boolean
}>()

const emit = defineEmits<{
  submit: [payload: LoginPayload]
}>()

type Kind = 'password' | 'code'
type Method = 'username' | 'email' | 'phone'

const KIND_OPTIONS: { value: Kind; label: string }[] = [
  { value: 'password', label: 'sign.in.kind.password' },
  { value: 'code', label: 'sign.in.kind.code' },
]

const model = defineModel<LoginForm>({ default: () => inst(LoginForm) })
const kind = ref<Kind>('password')
const method = ref<Method>('username')
const methods = computed<Method[]>(() =>
  kind.value === 'password' ? ['username', 'email', 'phone'] : ['email', 'phone'],
)

function clearFields() {
  model.value.target = ''
  model.value.password = ''
  model.value.code = ''
}

function selectKind(next: Kind) {
  if (kind.value === next) return
  kind.value = next
  if (next === 'code' && method.value === 'username') method.value = 'email'
  clearFields()
}

function selectMethod(next: Method) {
  if (method.value === next) return
  method.value = next
  clearFields()
}

const targetLabel = computed(() => $t(`user.${method.value}`))
const targetPlaceholder = computed(() => $t(`user.${method.value}.placeholder`))
const targetType = computed(() => (method.value === 'phone' ? 'tel' : method.value === 'email' ? 'email' : 'text'))
const targetAutocomplete = computed(() =>
  method.value === 'phone' ? 'tel' : method.value === 'email' ? 'email' : 'username',
)

const targetSchema = computed(() => {
  if (method.value === 'email') {
    return z
      .string({ message: $t('va.required') })
      .trim()
      .email({ message: $t('va.email') })
      .max(256, { message: $t('va.max', { v: 256 }) })
  }
  if (method.value === 'phone') {
    return z
      .string({ message: $t('va.required') })
      .trim()
      .regex(/^\+?[0-9\s()-]{6,20}$/, { message: $t('va.phone') })
  }
  return z
    .string({ message: $t('va.required') })
    .trim()
    .min(4, { message: $t('va.min', { v: 4 }) })
    .max(50, { message: $t('va.max', { v: 50 }) })
})

const schema = computed(() =>
  toTypedSchema(
    z.object({
      target: targetSchema.value,
      password:
        kind.value === 'password'
          ? z
              .string({ message: $t('va.required') })
              .min(4, { message: $t('va.min', { v: 4 }) })
              .max(72, { message: $t('va.max', { v: 72 }) })
          : z.string().optional(),
      code:
        kind.value === 'code'
          ? z
              .string({ message: $t('va.required') })
              .trim()
              .length(6, { message: $t('code.placeholder') })
          : z.string().optional(),
    }),
  ),
)

function onSubmit() {
  if (kind.value === 'password') {
    emit('submit', {
      kind: 'password',
      account: model.value.target.trim(),
      password: model.value.password,
    })
    return
  }
  emit('submit', {
    kind: 'code',
    channel: method.value === 'phone' ? 'phone' : 'email',
    target: model.value.target.trim(),
    code: model.value.code.trim(),
  })
}
</script>

<template>
  <UixForm :key="`${kind}-${method}`" :model="model" :loading="props.loading" :schema="schema" @submit="onSubmit">
    <div class="space-y-3">
      <div class="grid grid-cols-2 gap-1 rounded-lg bg-muted p-1" role="radiogroup" :aria-label="$t('sign.in')">
        <button
          v-for="opt in KIND_OPTIONS"
          :key="opt.value"
          type="button"
          role="radio"
          :aria-checked="kind === opt.value"
          class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          :class="
            kind === opt.value ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'
          "
          @click="selectKind(opt.value)"
        >
          {{ $t(opt.label) }}
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <span class="text-xs text-muted-foreground">{{ $t('sign.in.target') }}</span>
        <div class="inline-flex rounded-lg bg-muted p-0.5" role="radiogroup" :aria-label="$t('sign.in.target')">
          <button
            v-for="m in methods"
            :key="m"
            type="button"
            role="radio"
            :aria-checked="method === m"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            :class="method === m ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
            @click="selectMethod(m)"
          >
            {{ $t(`user.${m}`) }}
          </button>
        </div>
      </div>
    </div>

    <UixFieldText
      v-model="model.target"
      name="target"
      :label="targetLabel"
      :placeholder="targetPlaceholder"
      :type="targetType"
      :autocomplete="targetAutocomplete"
      maxlength="256"
    />
    <UixFieldText
      v-if="kind === 'password'"
      v-model="model.password"
      name="password"
      :label="$t('user.password')"
      :placeholder="$t('user.password.placeholder')"
      type="password"
      autocomplete="current-password"
      maxlength="72"
    />
    <FormCodeField
      v-else
      v-model="model.code"
      name="code"
      mode="login"
      :channel="method === 'phone' ? 'phone' : 'email'"
      :target="model.target"
      :label="$t(method === 'phone' ? 'user.phone.code' : 'user.email.code')"
      :placeholder="$t('code.placeholder')"
    />

    <template #actions>
      <UiButton :disabled="props.loading" class="mt-auto w-full" type="submit">
        {{ kind === 'password' ? $t('sign.in.password.submit') : $t('sign.in.code.submit') }}
      </UiButton>
    </template>
  </UixForm>
</template>
