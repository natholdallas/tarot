import cloneDeep from 'lodash/cloneDeep'
import { ref, shallowRef } from 'vue'

// Example:
// const { mi, mo, sc, su, sr, reset } = useCrud<>()
export function useCrud<I, O = I>(mi?: I, mo?: O) {
  // Keep pristine copies: `v-model` mutates the objects inside the refs, so
  // cloning the original argument on reset would clone the edited values.
  const initialMi = mi === undefined ? undefined : cloneDeep(mi)
  const initialMo = mo === undefined ? cloneDeep<any>(mi) : cloneDeep(mo)
  const crud = {
    mi: ref(cloneDeep(initialMi) as I),
    mo: ref(cloneDeep(initialMo) as O),
    sc: shallowRef(false),
    su: shallowRef(false),
    sr: shallowRef(false),
  }
  return {
    ...crud,
    reset() {
      crud.sc.value = false
      crud.su.value = false
      crud.sr.value = false
      crud.mi.value = cloneDeep(initialMi) as I
      crud.mo.value = cloneDeep(initialMo) as O
    },
    smc(v?: Partial<I>) {
      if (v && crud.mi?.value) {
        Object.assign(crud.mi.value, v)
      }
      crud.sc.value = true
    },
    smu(mo: O) {
      crud.mo.value = cloneDeep(mo)
      crud.su.value = true
    },
    smr(mo: O) {
      crud.mo.value = cloneDeep(mo)
      crud.sr.value = true
    },
  }
}

// export function useNeoCrud(v: {}) {}
