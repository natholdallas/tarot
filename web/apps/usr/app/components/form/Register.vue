<script setup lang="ts">
import { toTypedSchema } from '@vee-validate/zod'
import { Check } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import z from 'zod'
import { RegisterDraft } from '~/lib/forms'

const props = defineProps<{
  loading: boolean
}>()

const emit = defineEmits<{
  submit: []
}>()

const model = defineModel<RegisterDraft>({ default: () => inst(RegisterDraft) })
const step = ref<1 | 2 | 3>(1)

const STEPS = [
  { value: 1, label: 'sign.up.step.account', desc: 'sign.up.account.desc', optional: false },
  { value: 2, label: 'sign.up.step.email', desc: 'sign.up.email.desc', optional: true },
  { value: 3, label: 'sign.up.step.phone', desc: 'sign.up.phone.desc', optional: true },
] as const

const currentStep = computed(() => STEPS[step.value - 1]!)

const accountSchema = computed(() =>
  toTypedSchema(
    z
      .object({
        username: z
          .string({ message: $t('va.required') })
          .trim()
          .min(4, { message: $t('va.min', { v: 4 }) })
          .max(50, { message: $t('va.max', { v: 50 }) })
          .refine((value) => !value.includes('@') && !/^\+?\d{6,15}$/.test(value.replace(/[\s\-()]/g, '')), {
            message: $t('va.username'),
          }),
        password: z
          .string({ message: $t('va.required') })
          .min(4, { message: $t('va.min', { v: 4 }) })
          .max(72, { message: $t('va.max', { v: 72 }) }),
        confirm: z.string({ message: $t('va.required') }),
      })
      .refine((data) => data.password === data.confirm, {
        message: $t('va.eq.confirm'),
        path: ['confirm'],
      }),
  ),
)

const emailSchema = computed(() =>
  toTypedSchema(
    z
      .object({
        email: z
          .string()
          .trim()
          .email({ message: $t('va.email') })
          .max(256, { message: $t('va.max', { v: 256 }) })
          .or(z.literal('')),
        emailCode: z.string().trim().optional(),
      })
      .superRefine((data, ctx) => {
        const email = data.email.trim()
        const code = (data.emailCode ?? '').trim()
        if (!email) {
          if (code) {
            ctx.addIssue({ code: 'custom', path: ['emailCode'], message: $t('code.placeholder') })
          }
          return
        }
        if (code.length !== 6) {
          ctx.addIssue({ code: 'custom', path: ['emailCode'], message: $t('code.placeholder') })
        }
      }),
  ),
)

const phoneSchema = computed(() =>
  toTypedSchema(
    z
      .object({
        phone: z
          .string()
          .trim()
          .refine((value) => !value || /^\+?\d{6,15}$/.test(value.replace(/[\s\-()]/g, '')), {
            message: $t('va.phone'),
          })
          .or(z.literal('')),
        phoneCode: z.string().trim().optional(),
      })
      .superRefine((data, ctx) => {
        const phone = data.phone.trim()
        const code = (data.phoneCode ?? '').trim()
        if (!phone) {
          if (code) {
            ctx.addIssue({ code: 'custom', path: ['phoneCode'], message: $t('code.placeholder') })
          }
          return
        }
        if (code.length !== 6) {
          ctx.addIssue({ code: 'custom', path: ['phoneCode'], message: $t('code.placeholder') })
        }
      }),
  ),
)

const schema = computed(() => {
  if (step.value === 1) return accountSchema.value
  if (step.value === 2) return emailSchema.value
  return phoneSchema.value
})

watch(
  () => model.value.email,
  () => {
    model.value.emailCode = ''
  },
)
watch(
  () => model.value.phone,
  () => {
    model.value.phoneCode = ''
  },
)

function onStepSubmit() {
  if (step.value === 1) {
    step.value = 2
    return
  }
  if (step.value === 2) {
    step.value = 3
    return
  }
  emit('submit')
}

function back() {
  if (step.value === 2) step.value = 1
  else if (step.value === 3) step.value = 2
}

function skip() {
  if (step.value === 2) {
    model.value.email = ''
    model.value.emailCode = ''
    step.value = 3
    return
  }
  if (step.value === 3) {
    model.value.phone = ''
    model.value.phoneCode = ''
    emit('submit')
  }
}
</script>

<template>
  <div class="space-y-4">
    <div class="space-y-2">
      <ol class="flex items-center">
        <li
          v-for="(item, index) in STEPS"
          :key="item.value"
          class="flex flex-1 items-center last:flex-none"
          :aria-current="step === item.value ? 'step' : undefined"
        >
          <div class="flex flex-col items-center gap-1">
            <span
              class="grid size-6 place-items-center rounded-full border text-[11px] font-medium transition-colors"
              :class="
                step > item.value
                  ? 'border-primary bg-primary text-primary-foreground'
                  : step === item.value
                    ? 'border-primary bg-card text-primary ring-2 ring-primary/25'
                    : 'border-border bg-card text-muted-foreground'
              "
            >
              <Check v-if="step > item.value" class="size-3.5" />
              <template v-else>{{ index + 1 }}</template>
            </span>
            <span
              class="text-[11px] whitespace-nowrap"
              :class="step === item.value ? 'font-medium text-foreground' : 'text-muted-foreground'"
            >
              {{ $t(item.label) }}
            </span>
          </div>
          <span
            v-if="index < STEPS.length - 1"
            class="mx-2 mt-3 h-px flex-1 self-start transition-colors"
            :class="step > item.value ? 'bg-primary' : 'bg-border'"
            aria-hidden="true"
          />
        </li>
      </ol>
      <p class="text-xs text-muted-foreground">
        {{ $t('sign.up.step.count', { current: step, total: STEPS.length }) }}
      </p>
    </div>

    <UixForm :key="step" :model="model" :loading="props.loading" :schema="schema" @submit="onStepSubmit">
      <div class="space-y-1.5">
        <div class="flex items-center gap-2">
          <p class="text-sm font-medium">{{ $t(currentStep.label) }}</p>
          <UiBadge v-if="currentStep.optional" variant="secondary">{{ $t('sign.up.optional') }}</UiBadge>
        </div>
        <p class="text-xs text-muted-foreground">{{ $t(currentStep.desc) }}</p>
      </div>

      <template v-if="step === 1">
        <UixFieldText
          v-model="model.username"
          name="username"
          :label="$t('user.username')"
          :placeholder="$t('user.username.placeholder')"
          type="text"
          autocomplete="username"
          maxlength="50"
        />
        <UixFieldText
          v-model="model.password"
          name="password"
          :label="$t('user.password')"
          :placeholder="$t('user.password.placeholder')"
          type="password"
          autocomplete="new-password"
          maxlength="72"
        />
        <UixFieldText
          v-model="model.confirm"
          name="confirm"
          :label="$t('user.password.confirm')"
          :placeholder="$t('user.password.confirm.placeholder')"
          type="password"
          autocomplete="new-password"
          maxlength="72"
        />
      </template>

      <template v-else-if="step === 2">
        <UixFieldText
          v-model="model.email"
          name="email"
          :label="$t('user.email')"
          :placeholder="$t('user.email.placeholder')"
          type="email"
          autocomplete="email"
          maxlength="256"
        />
        <FormCodeField
          v-if="model.email.trim()"
          :key="model.email"
          v-model="model.emailCode"
          name="emailCode"
          mode="register"
          channel="email"
          :target="model.email"
          :label="$t('user.email.code')"
          :placeholder="$t('code.placeholder')"
        />
      </template>

      <template v-else>
        <UixFieldText
          v-model="model.phone"
          name="phone"
          :label="$t('user.phone')"
          :placeholder="$t('user.phone.placeholder')"
          type="tel"
          autocomplete="tel"
          maxlength="20"
        />
        <FormCodeField
          v-if="model.phone.trim()"
          :key="model.phone"
          v-model="model.phoneCode"
          name="phoneCode"
          mode="register"
          channel="phone"
          :target="model.phone"
          :label="$t('user.phone.code')"
          :placeholder="$t('code.placeholder')"
        />
      </template>

      <template #actions>
        <div class="space-y-2">
          <UiButton :disabled="props.loading" class="w-full" type="submit">
            {{ step === 3 ? $t('sign.up.finish') : $t('sign.up.next') }}
          </UiButton>
          <div v-if="step > 1" class="flex gap-2">
            <UiButton variant="ghost" class="flex-1" type="button" :disabled="props.loading" @click="back">
              {{ $t('sign.up.back') }}
            </UiButton>
            <UiButton variant="ghost" class="flex-1" type="button" :disabled="props.loading" @click="skip">
              {{ $t('sign.up.skip') }}
            </UiButton>
          </div>
        </div>
      </template>
    </UixForm>
  </div>
</template>
