<script setup>
import { reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../composables/useAuth'

const visible = defineModel({ type: Boolean, default: false })
const props = defineProps({
  token: { type: String, default: '' },
})
const emit = defineEmits(['success'])

const { t } = useI18n()
const { resetPassword } = useAuth()

const form = reactive({ password: '', confirmPassword: '' })
const submitting = shallowRef(false)

watch(visible, (open) => {
  if (open) {
    form.password = ''
    form.confirmPassword = ''
    submitting.value = false
  }
})

async function submit() {
  if (!props.token) {
    ElMessage.error(t('auth.resetInvalid'))
    return
  }
  if (!form.password) {
    ElMessage.warning(t('auth.passwordRequired'))
    return
  }
  if (form.password !== form.confirmPassword) {
    ElMessage.warning(t('auth.passwordMismatch'))
    return
  }
  submitting.value = true
  try {
    const result = await resetPassword(props.token, form.password)
    if (!result.ok) {
      ElMessage.error(result.msg)
      return
    }
    ElMessage.success(t('auth.resetSuccess'))
    visible.value = false
    emit('success')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="$t('auth.resetTitle')"
    width="min(420px, 92vw)"
    destroy-on-close
  >
    <p class="hint">{{ $t('auth.resetDescription') }}</p>
    <el-form label-position="top" @submit.prevent="submit">
      <el-form-item :label="$t('auth.newPassword')">
        <el-input
          v-model="form.password"
          type="password"
          show-password
          :placeholder="$t('auth.newPasswordPlaceholder')"
          autocomplete="new-password"
        />
      </el-form-item>
      <el-form-item :label="$t('auth.confirmPassword')">
        <el-input
          v-model="form.confirmPassword"
          type="password"
          show-password
          :placeholder="$t('auth.confirmPasswordPlaceholder')"
          autocomplete="new-password"
          @keyup.enter="submit"
        />
      </el-form-item>
      <el-button
        type="primary"
        class="submit-button"
        :loading="submitting"
        @click="submit"
      >
        {{ $t('auth.resetButton') }}
      </el-button>
    </el-form>
  </el-dialog>
</template>

<style scoped>
.hint {
  margin-bottom: 16px;
  color: #606266;
  line-height: 1.6;
}

.submit-button {
  width: 100%;
}
</style>
