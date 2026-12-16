<script setup>
import { computed, reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiRequest } from '../api'
import { formatDateTime } from '../utils/date'

const visible = defineModel({ type: Boolean, default: false })
const emit = defineEmits(['unauthorized'])

const { t } = useI18n()

const links = shallowRef([])
const loading = shallowRef(false)
const searchQuery = shallowRef('')
const filteredLinks = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  if (!query) {
    return links.value
  }
  return links.value.filter((row) =>
    (row.short_code || '').toLowerCase().includes(query) ||
    (row.short_url || '').toLowerCase().includes(query) ||
    (row.original_url || '').toLowerCase().includes(query)
  )
})
const editVisible = shallowRef(false)
const editingCode = shallowRef('')
const saving = shallowRef(false)
const editForm = reactive({
  originalUrl: '',
  expiresAt: null,
})

watch(visible, (open) => {
  if (open) {
    searchQuery.value = ''
    loadLinks()
  }
})

function handleUnauthorized() {
  visible.value = false
  editVisible.value = false
  emit('unauthorized')
}

async function loadLinks() {
  loading.value = true
  try {
    const { ok, status, data } = await apiRequest('/api/urls')
    if (status === 401) {
      handleUnauthorized()
      return
    }
    if (!ok || data?.code !== 0) {
      ElMessage.error(data?.msg || t('myLinks.loadFailed'))
      return
    }
    links.value = data.data?.urls || []
  } catch {
    ElMessage.error(t('myLinks.loadFailed'))
  } finally {
    loading.value = false
  }
}

function startEdit(row) {
  editingCode.value = row.short_code
  editForm.originalUrl = row.original_url
  editForm.expiresAt = row.expires_at ? new Date(row.expires_at) : null
  editVisible.value = true
}

function disablePast(date) {
  const startOfToday = new Date()
  startOfToday.setHours(0, 0, 0, 0)
  return date.getTime() < startOfToday.getTime()
}

async function saveEdit() {
  const normalUrl = editForm.originalUrl.trim()
  if (!normalUrl) {
    ElMessage.warning(t('myLinks.invalidUrl'))
    return
  }
  try {
    const parsed = new URL(normalUrl)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
      ElMessage.warning(t('myLinks.invalidUrl'))
      return
    }
  } catch {
    ElMessage.warning(t('myLinks.invalidUrl'))
    return
  }

  const payload = {
    original_url: normalUrl,
    expires_at: editForm.expiresAt ? new Date(editForm.expiresAt).toISOString() : '',
  }

  saving.value = true
  try {
    const { ok, status, data } = await apiRequest(`/api/urls/${encodeURIComponent(editingCode.value)}`, {
      method: 'PUT',
      body: payload,
    })
    if (status === 401) {
      handleUnauthorized()
      return
    }
    if (!ok || data?.code !== 0) {
      ElMessage.error(data?.msg || t('myLinks.saveFailed'))
      return
    }
    ElMessage.success(t('myLinks.saved'))
    editVisible.value = false
    await loadLinks()
  } catch {
    ElMessage.error(t('myLinks.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="$t('myLinks.title')"
    width="min(900px, 94vw)"
    destroy-on-close
  >
    <el-skeleton v-if="loading" :rows="3" animated />
    <template v-else-if="links.length">
      <el-input
        v-model="searchQuery"
        class="search-input"
        clearable
        :placeholder="$t('myLinks.searchPlaceholder')"
      />
      <el-table :data="filteredLinks" class="links-table">
        <template #empty>
          <el-empty :description="$t('myLinks.noMatches')" :image-size="80" />
        </template>
        <el-table-column prop="short_code" :label="$t('myLinks.shortUrl')" min-width="200">
          <template #default="{ row }">
            <a :href="row.short_url" target="_blank" rel="noopener" class="link-anchor">
              {{ row.short_code }}
            </a>
          </template>
        </el-table-column>
        <el-table-column
          prop="original_url"
          :label="$t('myLinks.originalUrl')"
          min-width="220"
          show-overflow-tooltip
        />
        <el-table-column :label="$t('myLinks.expiresAt')" min-width="160">
          <template #default="{ row }">
            {{ row.expires_at ? formatDateTime(row.expires_at) : $t('myLinks.never') }}
          </template>
        </el-table-column>
        <el-table-column :label="$t('myLinks.status')" width="100">
          <template #default="{ row }">
            <el-tag :type="row.banned ? 'danger' : 'success'" size="small">
              {{ row.banned ? $t('myLinks.banned') : $t('myLinks.active') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="$t('myLinks.actions')" width="110">
          <template #default="{ row }">
            <el-button
              text
              type="primary"
              :disabled="row.banned"
              @click="startEdit(row)"
            >
              {{ $t('myLinks.edit') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </template>
    <el-empty v-else :description="$t('myLinks.empty')" />

    <el-dialog
      v-model="editVisible"
      :title="$t('myLinks.editTitle')"
      width="min(520px, 92vw)"
      append-to-body
    >
      <el-form label-position="top" @submit.prevent="saveEdit">
        <el-form-item :label="$t('myLinks.originalUrl')">
          <el-input v-model="editForm.originalUrl" />
        </el-form-item>
        <el-form-item :label="$t('myLinks.expiresAt')">
          <el-date-picker
            v-model="editForm.expiresAt"
            type="datetime"
            class="expiry-picker"
            :placeholder="$t('form.expiresAtPlaceholder')"
            :disabled-date="disablePast"
            clearable
          />
        </el-form-item>
        <div class="edit-actions">
          <el-button @click="editVisible = false">
            {{ $t('myLinks.cancel') }}
          </el-button>
          <el-button type="primary" :loading="saving" @click="saveEdit">
            {{ $t('myLinks.save') }}
          </el-button>
        </div>
      </el-form>
    </el-dialog>
  </el-dialog>
</template>

<style scoped>
.search-input {
  margin-bottom: 12px;
}

.links-table {
  width: 100%;
}

.link-anchor {
  color: #409eff;
  text-decoration: none;
  word-break: break-all;
}

.link-anchor:hover {
  text-decoration: underline;
}

.expiry-picker {
  width: 100%;
}

.edit-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
