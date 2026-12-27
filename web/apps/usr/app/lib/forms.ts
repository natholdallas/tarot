import { ResetPasswordIn } from '@sdk/client/usr'

// `confirm` is a client-only form field: the API only takes old/new, so the
// form model extends the generated request model instead of the SDK mirroring a
// field the backend does not have.
export type ResetPasswordForm = ResetPasswordIn & { confirm: string }

export const ResetPasswordForm: ResetPasswordForm = { ...ResetPasswordIn, confirm: '' }

export type LoginPayload =
  | { kind: 'password'; account: string; password: string }
  | { kind: 'code'; channel: 'email' | 'phone'; target: string; code: string }

export type LoginForm = { target: string; password: string; code: string }

export const LoginForm: LoginForm = { target: '', password: '', code: '' }

export type RegisterDraft = {
  username: string
  password: string
  confirm: string
  email: string
  emailCode: string
  phone: string
  phoneCode: string
}

export const RegisterDraft: RegisterDraft = {
  username: '',
  password: '',
  confirm: '',
  email: '',
  emailCode: '',
  phone: '',
  phoneCode: '',
}
