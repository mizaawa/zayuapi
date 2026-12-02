<template>
    <div class="space-y-6">
      <!-- S3 Storage Config -->
      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.backup.s3.title') }}
            </h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.backup.s3.descriptionPrefix') }}
              <button type="button" class="text-primary-600 underline hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300" @click="showR2Guide = true">Cloudflare R2</button>
              {{ t('admin.backup.s3.descriptionSuffix') }}
            </p>
          </div>
        </div>
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.endpoint') }}</label>
            <input v-model="s3Form.endpoint" class="input w-full" placeholder="https://<account_id>.r2.cloudflarestorage.com" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.region') }}</label>
            <input v-model="s3Form.region" class="input w-full" placeholder="auto" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.bucket') }}</label>
            <input v-model="s3Form.bucket" class="input w-full" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.prefix') }}</label>
            <input v-model="s3Form.prefix" class="input w-full" placeholder="backups/" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.accessKeyId') }}</label>
            <input v-model="s3Form.access_key_id" class="input w-full" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.secretAccessKey') }}</label>
            <input v-model="s3Form.secret_access_key" type="password" class="input w-full" :placeholder="s3SecretConfigured ? t('admin.backup.s3.secretConfigured') : ''" />
          </div>
          <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300 md:col-span-2">
            <input v-model="s3Form.force_path_style" type="checkbox" />
            <span>{{ t('admin.backup.s3.forcePathStyle') }}</span>
          </label>
        </div>
        <div class="mt-4 flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="testingS3" @click="testS3">
            {{ testingS3 ? t('common.loading') : t('admin.backup.s3.testConnection') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="savingS3" @click="saveS3Config">
            {{ savingS3 ? t('common.loading') : t('common.save') }}
          </button>
        </div>
      </div>

      <!-- WebDAV Storage Config -->
      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.backup.webdav.title') }}
            </h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.backup.webdav.description') }}
            </p>
          </div>
          <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="webdavForm.enabled" type="checkbox" />
            <span>{{ t('admin.backup.webdav.enabled') }}</span>
          </label>
        </div>
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.webdav.url') }}</label>
            <input v-model="webdavForm.url" class="input w-full" placeholder="https://dav.example.com/remote.php/dav/files/user" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.webdav.path') }}</label>
            <input v-model="webdavForm.path" class="input w-full" placeholder="backups/" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.webdav.username') }}</label>
            <input v-model="webdavForm.username" class="input w-full" autocomplete="username" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.webdav.password') }}</label>
            <input v-model="webdavForm.password" type="password" class="input w-full" autocomplete="new-password" :placeholder="webdavPasswordConfigured ? t('admin.backup.webdav.passwordConfigured') : ''" />
          </div>
        </div>
        <div class="mt-4 flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="testingWebDAV" @click="testWebDAV">
            {{ testingWebDAV ? t('common.loading') : t('admin.backup.webdav.testConnection') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="savingWebDAV" @click="saveWebDAVConfig">
            {{ savingWebDAV ? t('common.loading') : t('common.save') }}
          </button>
        </div>
      </div>

      <!-- Async image object storage -->
      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.backup.imageStorage.title') }}
            </h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.backup.imageStorage.description') }}
            </p>
          </div>
          <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="imageStorageForm.enabled" type="checkbox" />
            <span>{{ t('admin.backup.imageStorage.enabled') }}</span>
          </label>
        </div>

        <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input v-model="imageStorageForm.reuse_backup_s3" type="checkbox" />
          <span>{{ t('admin.backup.imageStorage.reuseBackupS3') }}</span>
        </label>

        <div class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.imageStorage.bucket') }}</label>
            <input v-model="imageStorageForm.bucket" class="input w-full" :placeholder="imageStorageForm.reuse_backup_s3 ? t('admin.backup.imageStorage.bucketInherited') : ''" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.imageStorage.prefix') }}</label>
            <input v-model="imageStorageForm.prefix" class="input w-full" placeholder="images/" />
          </div>

          <template v-if="!imageStorageForm.reuse_backup_s3">
            <div>
              <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.endpoint') }}</label>
              <input v-model="imageStorageForm.endpoint" class="input w-full" placeholder="https://<account_id>.r2.cloudflarestorage.com" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.region') }}</label>
              <input v-model="imageStorageForm.region" class="input w-full" placeholder="auto" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.accessKeyId') }}</label>
              <input v-model="imageStorageForm.access_key_id" class="input w-full" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.s3.secretAccessKey') }}</label>
              <input v-model="imageStorageForm.secret_access_key" type="password" class="input w-full" :placeholder="imageStorageSecretConfigured ? t('admin.backup.s3.secretConfigured') : ''" />
            </div>
            <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300 md:col-span-2">
              <input v-model="imageStorageForm.force_path_style" type="checkbox" />
              <span>{{ t('admin.backup.s3.forcePathStyle') }}</span>
            </label>
          </template>

          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.imageStorage.publicBaseUrl') }}</label>
            <input v-model="imageStorageForm.public_base_url" class="input w-full" :placeholder="t('admin.backup.imageStorage.publicBaseUrlPlaceholder')" />
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.imageStorage.presignExpiryHours') }}</label>
            <input v-model.number="imageStorageForm.presign_expiry_hours" type="number" min="1" class="input w-full" />
          </div>
        </div>

        <div class="mt-4 flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="testingImageStorage" @click="testImageStorage">
            {{ testingImageStorage ? t('common.loading') : t('admin.backup.s3.testConnection') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="savingImageStorage" @click="saveImageStorageConfig">
            {{ savingImageStorage ? t('common.loading') : t('common.save') }}
          </button>
        </div>
      </div>

      <!-- Schedule Config -->
      <div class="card p-6">
        <div class="mb-4">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">
            {{ t('admin.backup.schedule.title') }}
          </h3>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
            {{ t('admin.backup.schedule.description') }}
          </p>
        </div>
        <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300 md:col-span-2">
            <input v-model="scheduleForm.enabled" type="checkbox" />
            <span>{{ t('admin.backup.schedule.enabled') }}</span>
          </label>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.schedule.cronExpr') }}</label>
            <input v-model="scheduleForm.cron_expr" class="input w-full" placeholder="0 2 * * *" />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.schedule.cronHint') }}</p>
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.schedule.retainDays') }}</label>
            <input v-model.number="scheduleForm.retain_days" type="number" min="0" class="input w-full" />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.schedule.retainDaysHint') }}</p>
          </div>
          <div>
            <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ t('admin.backup.schedule.retainCount') }}</label>
            <input v-model.number="scheduleForm.retain_count" type="number" min="0" class="input w-full" />
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.schedule.retainCountHint') }}</p>
          </div>
        </div>
        <div class="mt-4">
          <button type="button" class="btn btn-primary btn-sm" :disabled="savingSchedule" @click="saveSchedule">
            {{ savingSchedule ? t('common.loading') : t('common.save') }}
          </button>
        </div>
      </div>

      <!-- Backup Operations -->
      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.backup.operations.title') }}
            </h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.backup.operations.description') }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <div class="flex items-center gap-1">
              <label class="text-xs text-gray-600 dark:text-gray-400">{{ t('admin.backup.operations.expireDays') }}</label>
              <input v-model.number="manualExpireDays" type="number" min="0" class="input w-20 text-xs" />
            </div>
            <button type="button" class="btn btn-primary btn-sm" :disabled="creatingBackup" @click="createBackup">
              {{ creatingBackup ? t('admin.backup.operations.backing') : t('admin.backup.operations.createBackup') }}
            </button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingBackups" @click="loadBackups">
              <LoadingSpinner v-if="loadingBackups && backups.length" size="sm" />
              {{ loadingBackups ? t('common.loading') : t('common.refresh') }}
            </button>
          </div>
        </div>

        <div class="overflow-x-auto">
          <table class="w-full min-w-[800px] text-sm">
            <thead>
              <tr class="border-b border-gray-200 text-left text-xs uppercase tracking-wide text-gray-500 dark:border-dark-700 dark:text-gray-400">
                <th class="py-2 pr-4">ID</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.status') }}</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.fileName') }}</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.size') }}</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.parts') }}</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.expiresAt') }}</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.triggeredBy') }}</th>
                <th class="py-2 pr-4">{{ t('admin.backup.columns.startedAt') }}</th>
                <th class="py-2">{{ t('admin.backup.columns.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="record in backups" :key="record.id" class="border-b border-gray-100 align-top dark:border-dark-800">
                <td class="py-3 pr-4 font-mono text-xs">{{ record.id }}</td>
                <td class="py-3 pr-4">
                  <span
                    class="rounded px-2 py-0.5 text-xs"
                    :class="statusClass(record.status)"
                  >
                    {{ record.status === 'running' && record.progress
                      ? t(`admin.backup.progress.${record.progress}`)
                      : t(`admin.backup.status.${record.status}`) }}
                  </span>
                </td>
                <td class="py-3 pr-4 text-xs">{{ record.file_name }}</td>
                <td class="py-3 pr-4 text-xs">{{ formatSize(record.size_bytes) }}</td>
                <td class="py-3 pr-4 text-xs">{{ record.parts?.length || (record.status === 'running' ? '-' : 1) }}</td>
                <td class="py-3 pr-4 text-xs">
                  {{ record.expires_at ? formatDate(record.expires_at) : t('admin.backup.neverExpire') }}
                </td>
                <td class="py-3 pr-4 text-xs">
                  {{ record.triggered_by === 'scheduled' ? t('admin.backup.trigger.scheduled') : t('admin.backup.trigger.manual') }}
                </td>
                <td class="py-3 pr-4 text-xs">{{ formatDate(record.started_at) }}</td>
                <td class="py-3 text-xs">
                  <div class="flex flex-wrap gap-1">
                    <button
                      v-if="record.status === 'completed'"
                      type="button"
                      class="btn btn-secondary btn-xs"
                      @click="downloadBackup(record.id)"
                    >
                      {{ t('admin.backup.actions.download') }}
                    </button>
                    <button
                      v-if="record.status === 'completed'"
                      type="button"
                      class="btn btn-secondary btn-xs"
                      :disabled="restoringId === record.id"
                      @click="restoreBackup(record.id)"
                    >
                      {{ restoringId === record.id ? t('common.loading') : t('admin.backup.actions.restore') }}
                    </button>
                    <button
                      v-if="record.status !== 'running'"
                      type="button"
                      class="btn btn-danger btn-xs"
                      @click="removeBackup(record.id)"
                    >
                      {{ t('common.delete') }}
                    </button>
                  </div>
                </td>
              </tr>
              <tr v-if="backups.length === 0">
                <td colspan="9" class="py-6 text-center text-sm text-gray-500 dark:text-gray-400">
                  <PageLoader v-if="loadingBackups" compact delayed />
                  <span v-else>{{ t('admin.backup.empty') }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.backup.databaseStorage.title') }}
            </h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.backup.databaseStorage.description') }}
            </p>
          </div>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="loadingDatabaseStorageStats"
            @click="measureDatabaseStorage"
          >
            <LoadingSpinner v-if="loadingDatabaseStorageStats && databaseStorageStats" size="sm" />
            <Icon v-else :name="databaseStorageStats ? 'refresh' : 'database'" size="sm" />
            {{ loadingDatabaseStorageStats
              ? t('common.loading')
              : databaseStorageStats ? t('admin.backup.databaseStorage.remeasure') : t('admin.backup.databaseStorage.measure') }}
          </button>
        </div>

        <div v-if="databaseStorageStats" class="border-y border-gray-200 py-4 dark:border-dark-700">
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
            <div>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.databaseStorage.database') }}</p>
              <p class="mt-1 break-all text-lg font-semibold text-gray-900 dark:text-white">{{ databaseStorageStats.database_name }}</p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.databaseStorage.databaseSize') }}</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{{ formatSize(databaseStorageStats.database_bytes) }}</p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.databaseStorage.tableSize') }}</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{{ formatSize(databaseStorageStats.table_bytes) }}</p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.databaseStorage.indexSizeTotal') }}</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{{ formatSize(databaseStorageStats.index_bytes) }}</p>
            </div>
            <div>
              <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.backup.databaseStorage.businessTotal') }}</p>
              <p class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{{ formatSize(databaseStorageStats.total_bytes) }}</p>
            </div>
          </div>

          <div class="mt-4 max-h-96 overflow-auto border-t border-gray-200 dark:border-dark-700">
            <table class="min-w-full text-left">
              <thead class="sticky top-0 bg-gray-50 dark:bg-dark-800">
                <tr class="text-xs text-gray-500 dark:text-gray-400">
                  <th class="py-2 pr-4 font-medium">{{ t('admin.backup.databaseStorage.tableName') }}</th>
                  <th class="py-2 pr-4 text-right font-medium">{{ t('admin.backup.databaseStorage.tableData') }}</th>
                  <th class="py-2 pr-4 text-right font-medium">{{ t('admin.backup.databaseStorage.indexSize') }}</th>
                  <th class="py-2 text-right font-medium">{{ t('admin.backup.databaseStorage.totalSize') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
                <tr v-for="table in databaseStorageStats.tables" :key="table.table_name">
                  <td class="py-2 pr-4 font-mono text-xs text-gray-800 dark:text-gray-200">{{ table.table_name }}</td>
                  <td class="py-2 pr-4 text-right text-xs text-gray-600 dark:text-gray-300">{{ formatSize(table.table_bytes) }}</td>
                  <td class="py-2 pr-4 text-right text-xs text-gray-600 dark:text-gray-300">{{ formatSize(table.index_bytes) }}</td>
                  <td class="py-2 text-right text-xs font-medium text-gray-800 dark:text-gray-200">{{ formatSize(table.total_bytes) }}</td>
                </tr>
                <tr v-if="databaseStorageStats.tables.length === 0">
                  <td colspan="4" class="py-4 text-center text-sm text-gray-500 dark:text-gray-400">
                    {{ t('admin.backup.databaseStorage.noTables') }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="mt-3 text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.backup.databaseStorage.measuredAt', { time: formatDate(databaseStorageStats.measured_at) }) }}
          </p>
        </div>
        <div v-else-if="loadingDatabaseStorageStats" class="flex justify-center py-4">
          <PageLoader compact delayed />
        </div>
        <p v-else class="border-y border-gray-200 py-4 text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400">
          {{ t('admin.backup.databaseStorage.notMeasured') }}
        </p>
      </div>

      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('admin.backup.usageLogs.title') }}
            </h3>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
              {{ t('admin.backup.usageLogs.description') }}
            </p>
          </div>
          <PageLoader v-if="loadingUsageCleanupSettings" compact delayed />
        </div>

        <div class="mt-5">
          <div class="space-y-3">
            <label class="inline-flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-300">
              <input v-model="usageCleanupSettings.enabled" type="checkbox" :disabled="!usageCleanupSettingsReady || savingUsageCleanupSettings" />
              <span>{{ t('admin.backup.usageLogs.scheduledEnabled') }}</span>
            </label>
            <div v-if="usageCleanupSettings.enabled" class="max-w-xs">
              <label for="usage-cleanup-interval" class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
                {{ t('admin.backup.usageLogs.intervalDays') }}
              </label>
              <input
                id="usage-cleanup-interval"
                v-model.number="usageCleanupSettings.interval_days"
                type="number"
                min="1"
                max="365"
                step="1"
                class="input w-full"
              />
              <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                {{ t('admin.backup.usageLogs.intervalHint', { days: usageCleanupSettings.interval_days }) }}
              </p>
            </div>
          </div>
        </div>

        <div class="mt-5 flex flex-wrap items-center justify-end gap-2 border-t border-gray-200 pt-4 dark:border-dark-700">
          <button type="button" class="btn btn-primary btn-sm" :disabled="!usageCleanupSettingsReady || savingUsageCleanupSettings" @click="saveUsageCleanupSettings">
            {{ savingUsageCleanupSettings ? t('common.loading') : t('common.save') }}
          </button>
          <button type="button" class="btn btn-primary btn-sm" :disabled="!usageCleanupSettingsReady || creatingUsageCleanup" @click="openUsageCleanupConfirm">
            <Icon name="trash" size="sm" />
            {{ creatingUsageCleanup ? t('common.loading') : t('admin.backup.usageLogs.manualCleanup') }}
          </button>
        </div>
      </div>
    </div>

    <!-- Cloudflare R2 Setup Guide Modal -->
    <teleport to="body">
      <transition name="modal">
        <div v-if="showR2Guide" class="fixed inset-0 z-50 flex items-center justify-center p-4" @mousedown.self="showR2Guide = false">
          <div class="fixed inset-0 bg-black/50" @click="showR2Guide = false"></div>
          <div class="relative max-h-[85vh] w-full max-w-2xl overflow-y-auto rounded-xl bg-white p-6 shadow-2xl dark:bg-dark-800">
            <button type="button" class="absolute right-4 top-4 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200" @click="showR2Guide = false">
              <svg class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" /></svg>
            </button>

            <h2 class="mb-4 text-lg font-bold text-gray-900 dark:text-white">{{ t('admin.backup.r2Guide.title') }}</h2>
            <p class="mb-4 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.backup.r2Guide.intro') }}</p>

            <!-- Step 1 -->
            <div class="mb-5">
              <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
                <span class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">1</span>
                {{ t('admin.backup.r2Guide.step1.title') }}
              </h3>
              <ol class="ml-8 list-decimal space-y-1 text-sm text-gray-600 dark:text-gray-300">
                <li>{{ t('admin.backup.r2Guide.step1.line1') }}</li>
                <li>{{ t('admin.backup.r2Guide.step1.line2') }}</li>
                <li>{{ t('admin.backup.r2Guide.step1.line3') }}</li>
              </ol>
            </div>

            <!-- Step 2 -->
            <div class="mb-5">
              <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
                <span class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">2</span>
                {{ t('admin.backup.r2Guide.step2.title') }}
              </h3>
              <ol class="ml-8 list-decimal space-y-1 text-sm text-gray-600 dark:text-gray-300">
                <li>{{ t('admin.backup.r2Guide.step2.line1') }}</li>
                <li>{{ t('admin.backup.r2Guide.step2.line2') }}</li>
                <li>{{ t('admin.backup.r2Guide.step2.line3') }}</li>
                <li>{{ t('admin.backup.r2Guide.step2.line4') }}</li>
              </ol>
              <div class="mt-2 rounded-lg bg-amber-50 p-3 text-xs text-amber-700 dark:bg-amber-900/20 dark:text-amber-300">
                {{ t('admin.backup.r2Guide.step2.warning') }}
              </div>
            </div>

            <!-- Step 3 -->
            <div class="mb-5">
              <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
                <span class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">3</span>
                {{ t('admin.backup.r2Guide.step3.title') }}
              </h3>
              <p class="ml-8 text-sm text-gray-600 dark:text-gray-300">{{ t('admin.backup.r2Guide.step3.desc') }}</p>
              <code class="ml-8 mt-1 block rounded bg-gray-100 px-3 py-2 text-xs text-gray-800 dark:bg-dark-700 dark:text-gray-200">https://&lt;{{ t('admin.backup.r2Guide.step3.accountId') }}&gt;.r2.cloudflarestorage.com</code>
            </div>

            <!-- Step 4: Fill form -->
            <div class="mb-5">
              <h3 class="mb-2 flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
                <span class="flex h-6 w-6 items-center justify-center rounded-full bg-primary-100 text-xs font-bold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">4</span>
                {{ t('admin.backup.r2Guide.step4.title') }}
              </h3>
              <div class="ml-8 overflow-hidden rounded-lg border border-gray-200 dark:border-dark-600">
                <table class="w-full text-sm">
                  <tbody>
                    <tr v-for="(row, i) in r2ConfigRows" :key="i" class="border-b border-gray-100 dark:border-dark-700 last:border-0">
                      <td class="whitespace-nowrap bg-gray-50 px-3 py-2 font-medium text-gray-700 dark:bg-dark-700 dark:text-gray-300">{{ row.field }}</td>
                      <td class="px-3 py-2 text-gray-600 dark:text-gray-400"><code class="text-xs">{{ row.value }}</code></td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>

            <!-- Free tier note -->
            <div class="rounded-lg bg-green-50 p-3 text-xs text-green-700 dark:bg-green-900/20 dark:text-green-300">
              {{ t('admin.backup.r2Guide.freeTier') }}
            </div>

            <div class="mt-4 text-right">
              <button type="button" class="btn btn-primary btn-sm" @click="showR2Guide = false">{{ t('common.close') }}</button>
            </div>
          </div>
        </div>
      </transition>
    </teleport>
    <!-- 分卷下载链接 -->
    <teleport to="body">
      <transition name="modal">
        <div
          v-if="downloadPartsModalOpen"
          class="fixed inset-0 z-50 flex items-center justify-center p-4"
          @mousedown.self="closeDownloadParts"
        >
          <div class="fixed inset-0 bg-black/50" @click="closeDownloadParts"></div>
          <div class="relative max-h-[85vh] w-full max-w-lg overflow-y-auto rounded-xl bg-white p-6 shadow-2xl dark:bg-dark-800">
            <button
              type="button"
              class="absolute right-4 top-4 text-gray-400 hover:text-gray-600 dark:hover:text-gray-200"
              :aria-label="t('common.close')"
              @click="closeDownloadParts"
            >
              <svg class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" /></svg>
            </button>
            <h2 class="mb-1 text-lg font-bold text-gray-900 dark:text-white">{{ t('admin.backup.actions.downloadParts') }}</h2>
            <p class="mb-4 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.backup.actions.downloadPartsHint') }}</p>
            <div class="space-y-2">
              <div
                v-for="part in downloadParts"
                :key="part.index"
                class="flex items-center justify-between gap-3 rounded-lg border border-gray-200 px-3 py-2 dark:border-dark-600"
              >
                <span class="text-sm text-gray-700 dark:text-gray-300">
                  {{ t('admin.backup.actions.partLabel', { index: part.index }) }}
                  <span class="ml-2 text-xs text-gray-500 dark:text-gray-400">{{ formatSize(part.size_bytes) }}</span>
                </span>
                <a :href="part.url" class="btn btn-secondary btn-xs" rel="noopener">
                  {{ t('admin.backup.actions.download') }}
                </a>
              </div>
            </div>
            <div class="mt-4 text-right">
              <button type="button" class="btn btn-primary btn-sm" @click="closeDownloadParts">{{ t('common.close') }}</button>
            </div>
          </div>
        </div>
      </transition>
    </teleport>
    <TotpStepUpDialog :controller="backupStepUp" />
    <ConfirmDialog
      :show="showUsageCleanupConfirm"
      :title="t('admin.backup.usageLogs.confirmTitle')"
      :message="manualUsageDeleteAll
        ? t('admin.backup.usageLogs.confirmMessageAll')
        : t('admin.backup.usageLogs.confirmMessage', { days: manualUsageRetentionDays })"
      :confirm-text="t('admin.backup.usageLogs.confirmCleanup')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      :loading="creatingUsageCleanup"
      @confirm="confirmUsageCleanup"
      @cancel="showUsageCleanupConfirm = false"
    >
      <div>
        <div class="mb-1 flex flex-wrap items-center gap-x-3 gap-y-1">
          <label for="manual-usage-retention" class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.backup.usageLogs.retentionDays') }}
          </label>
          <label class="inline-flex items-center gap-1.5 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="manualUsageDeleteAll" type="checkbox" :disabled="creatingUsageCleanup" />
            <span>{{ t('admin.backup.usageLogs.deleteAll') }}</span>
          </label>
        </div>
        <input id="manual-usage-retention" v-model.number="manualUsageRetentionDays" type="number" min="1" max="3650" step="1" class="input w-full" :disabled="creatingUsageCleanup || manualUsageDeleteAll" />
      </div>
    </ConfirmDialog>
    <ConfirmDialog
      :show="showScheduledDeleteAllConfirm"
      :title="t('admin.backup.usageLogs.confirmScheduledDeleteAllTitle')"
      :message="t('admin.backup.usageLogs.confirmScheduledDeleteAllMessage', { days: usageCleanupSettings.interval_days })"
      :confirm-text="t('admin.backup.usageLogs.confirmScheduledDeleteAll')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      :loading="savingUsageCleanupSettings"
      @confirm="confirmScheduledDeleteAllSettings"
      @cancel="showScheduledDeleteAllConfirm = false"
    />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api'
import { useAppStore } from '@/stores'
import type {
  BackupS3Config,
  BackupWebDAVConfig,
  BackupScheduleConfig,
  BackupRecord,
  BackupDownloadResponse,
  BackupDownloadPart,
  ImageStorageConfig,
} from '@/api/admin/backup'
import type { DatabaseStorageStats, UsageCleanupScheduleSettings } from '@/api/admin/usage'
import { useStepUp, isStepUpBlocked, isStepUpCancelled, stepUpBlockReason } from '@/composables/useStepUp'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import PageLoader from '@/components/common/PageLoader.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const { t } = useI18n()
const appStore = useAppStore()
const backupStepUp = useStepUp()

const databaseStorageStats = ref<DatabaseStorageStats | null>(null)
const loadingDatabaseStorageStats = ref(false)
const usageCleanupSettings = ref<UsageCleanupScheduleSettings>({ enabled: false, interval_days: 1, retention_days: 90, delete_all: false })
const loadingUsageCleanupSettings = ref(false)
const usageCleanupSettingsReady = ref(false)
const savingUsageCleanupSettings = ref(false)
const showUsageCleanupConfirm = ref(false)
const showScheduledDeleteAllConfirm = ref(false)
const creatingUsageCleanup = ref(false)
const manualUsageRetentionDays = ref(90)
const manualUsageDeleteAll = ref(false)

// 敏感操作被 2FA 门控拦截时的统一提示。
function reportStepUpBlocked(error: unknown): boolean {
  if (!isStepUpBlocked(error)) return false
  appStore.showError(
    stepUpBlockReason(error) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
      ? t('stepUp.adminApiKeyForbidden')
      : t('stepUp.notEnabled')
  )
  return true
}

// S3 config
const s3Form = ref<BackupS3Config>({
  endpoint: '',
  region: 'auto',
  bucket: '',
  access_key_id: '',
  secret_access_key: '',
  prefix: 'backups/',
  force_path_style: false,
})
const s3SecretConfigured = ref(false)
const savingS3 = ref(false)
const testingS3 = ref(false)

// WebDAV backup storage
const webdavForm = ref<BackupWebDAVConfig>({
  enabled: false,
  url: '',
  username: '',
  password: '',
  path: 'backups/',
})
const webdavPasswordConfigured = ref(false)
const savingWebDAV = ref(false)
const testingWebDAV = ref(false)

// Async image object storage. Shares the S3 client with backups, so the default is
// to reuse the credentials configured above and only differ by prefix.
const imageStorageForm = ref<ImageStorageConfig>({
  enabled: false,
  reuse_backup_s3: true,
  bucket: '',
  prefix: 'images/',
  public_base_url: '',
  presign_expiry_hours: 24,
  max_download_bytes: 33554432,
  endpoint: '',
  region: 'auto',
  access_key_id: '',
  secret_access_key: '',
  force_path_style: false,
})
const imageStorageSecretConfigured = ref(false)
const savingImageStorage = ref(false)
const testingImageStorage = ref(false)

// Schedule config
const scheduleForm = ref<BackupScheduleConfig>({
  enabled: false,
  cron_expr: '0 2 * * *',
  retain_days: 14,
  retain_count: 10,
})
const savingSchedule = ref(false)

// Backups
const backups = ref<BackupRecord[]>([])
const loadingBackups = ref(false)
const creatingBackup = ref(false)
const restoringId = ref('')
const manualExpireDays = ref(14)
const downloadParts = ref<BackupDownloadPart[]>([])
const downloadPartsModalOpen = ref(false)

// Polling
let cancelBackupPoll: (() => void) | undefined
let cancelRestorePoll: (() => void) | undefined
let storageController: AbortController | null = null
const MAX_POLL_COUNT = 900
let disposed = false

function updateRecordInList(updated: BackupRecord) {
  const idx = backups.value.findIndex(r => r.id === updated.id)
  if (idx >= 0) {
    backups.value[idx] = updated
  }
}

// One status read in flight per operation. Stopping the poll only cancels the read,
// not the server-side backup/restore. The original 2 s cadence and tick limit remain.
function pollRecord(backupId: string, onRecord: (record: BackupRecord) => void | Promise<void>, onTimeout: () => void) {
  const controller = new AbortController()
  let count = 0
  let pending = false
  const timer = setInterval(async () => {
    if (count++ >= MAX_POLL_COUNT) { stop(); onTimeout(); return }
    if (pending) return
    pending = true
    try {
      const record = await adminAPI.backup.getBackup(backupId, { signal: controller.signal })
      if (!controller.signal.aborted) {
        updateRecordInList(record)
        await onRecord(record)
      }
    } catch {
      // Transient read failures are retried on the next tick.
    } finally {
      pending = false
    }
  }, 2000)
  function stop() { clearInterval(timer); controller.abort() }
  return stop
}

function startPolling(backupId: string) {
  if (disposed || document.hidden) return
  stopPolling()
  cancelBackupPoll = pollRecord(backupId, async record => {
    if (record.status !== 'completed' && record.status !== 'failed') return
    stopPolling()
    creatingBackup.value = false
    if (record.status === 'completed') appStore.showSuccess(t('admin.backup.operations.backupCreated'))
    else appStore.showError(record.error_message || t('admin.backup.operations.backupFailed'))
    await loadBackups()
  }, () => {
    creatingBackup.value = false
    appStore.showWarning(t('admin.backup.operations.backupRunning'))
  })
}

function stopPolling() {
  cancelBackupPoll?.()
  cancelBackupPoll = undefined
}

function startRestorePolling(backupId: string) {
  if (disposed || document.hidden) return
  stopRestorePolling()
  cancelRestorePoll = pollRecord(backupId, async record => {
    if (record.restore_status !== 'completed' && record.restore_status !== 'failed') return
    stopRestorePolling()
    restoringId.value = ''
    if (record.restore_status === 'completed') {
      appStore.showSuccess(t('admin.backup.actions.restoreSuccess'))
      databaseStorageStats.value = null
      await Promise.all([loadS3Config(), loadWebDAVConfig(), loadImageStorageConfig(), loadSchedule(), loadUsageCleanupSettings()])
    } else {
      appStore.showError(record.restore_error || t('admin.backup.operations.restoreFailed'))
    }
    if (!disposed) await loadBackups()
  }, () => {
    restoringId.value = ''
    appStore.showWarning(t('admin.backup.operations.restoreRunning'))
  })
}

function stopRestorePolling() {
  cancelRestorePoll?.()
  cancelRestorePoll = undefined
}

function handleVisibilityChange() {
  if (document.hidden) {
    stopPolling()
    stopRestorePolling()
  } else {
    // 标签页恢复时刷新列表，检查是否仍有活跃操作
    loadBackups().then(() => {
      const running = backups.value.find(r => r.status === 'running')
      if (running) {
        creatingBackup.value = true
        startPolling(running.id)
      }
      const restoring = backups.value.find(r => r.restore_status === 'running')
      if (restoring) {
        restoringId.value = restoring.id
        startRestorePolling(restoring.id)
      }
    })
  }
}

// R2 guide
const showR2Guide = ref(false)
const r2ConfigRows = computed(() => [
  { field: t('admin.backup.s3.endpoint'), value: 'https://<account_id>.r2.cloudflarestorage.com' },
  { field: t('admin.backup.s3.region'), value: 'auto' },
  { field: t('admin.backup.s3.bucket'), value: t('admin.backup.r2Guide.step4.bucketValue') },
  { field: t('admin.backup.s3.prefix'), value: 'backups/' },
  { field: 'Access Key ID', value: t('admin.backup.r2Guide.step4.fromStep2') },
  { field: 'Secret Access Key', value: t('admin.backup.r2Guide.step4.fromStep2') },
  { field: t('admin.backup.s3.forcePathStyle'), value: t('admin.backup.r2Guide.step4.unchecked') },
])

async function loadS3Config() {
  try {
    const cfg = await adminAPI.backup.getS3Config()
    s3Form.value = {
      endpoint: cfg.endpoint || '',
      region: cfg.region || 'auto',
      bucket: cfg.bucket || '',
      access_key_id: cfg.access_key_id || '',
      secret_access_key: '',
      prefix: cfg.prefix || 'backups/',
      force_path_style: cfg.force_path_style,
    }
    s3SecretConfigured.value = Boolean(cfg.access_key_id)
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function saveS3Config() {
  savingS3.value = true
  try {
    await backupStepUp.run(() => adminAPI.backup.updateS3Config(s3Form.value))
    appStore.showSuccess(t('admin.backup.s3.saved'))
    await loadS3Config()
  } catch (error) {
    if (isStepUpCancelled(error)) {
      savingS3.value = false
      return
    }
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingS3.value = false
  }
}

async function loadImageStorageConfig() {
  try {
    const { config, secret_configured } = await adminAPI.backup.getImageStorageConfig()
    imageStorageForm.value = {
      ...config,
      prefix: config.prefix || 'images/',
      region: config.region || 'auto',
      secret_access_key: '',
    }
    imageStorageSecretConfigured.value = secret_configured
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function saveImageStorageConfig() {
  savingImageStorage.value = true
  try {
    await backupStepUp.run(() => adminAPI.backup.updateImageStorageConfig(imageStorageForm.value))
    appStore.showSuccess(t('admin.backup.imageStorage.saved'))
    await loadImageStorageConfig()
  } catch (error) {
    if (isStepUpCancelled(error)) {
      savingImageStorage.value = false
      return
    }
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingImageStorage.value = false
  }
}

async function testImageStorage() {
  testingImageStorage.value = true
  try {
    const result = await adminAPI.backup.testImageStorageConnection(imageStorageForm.value)
    if (result.ok) {
      appStore.showSuccess(result.message || t('admin.backup.s3.testSuccess'))
    } else {
      appStore.showError(result.message || t('admin.backup.s3.testFailed'))
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    testingImageStorage.value = false
  }
}

async function testS3() {
  testingS3.value = true
  try {
    const result = await adminAPI.backup.testS3Connection(s3Form.value)
    if (result.ok) {
      appStore.showSuccess(result.message || t('admin.backup.s3.testSuccess'))
    } else {
      appStore.showError(result.message || t('admin.backup.s3.testFailed'))
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    testingS3.value = false
  }
}

async function loadWebDAVConfig() {
  try {
    const cfg = await adminAPI.backup.getWebDAVConfig()
    webdavForm.value = {
      enabled: cfg.enabled ?? false,
      url: cfg.url || '',
      username: cfg.username || '',
      password: '',
      path: cfg.path || 'backups/',
    }
    webdavPasswordConfigured.value = cfg.password_configured ?? Boolean(cfg.username)
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function loadUsageCleanupSettings() {
  loadingUsageCleanupSettings.value = true
  try {
    usageCleanupSettings.value = await adminAPI.usage.getRetentionSettings()
    usageCleanupSettingsReady.value = true
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    loadingUsageCleanupSettings.value = false
  }
}

async function saveUsageCleanupSettings() {
  const days = usageCleanupSettings.value.retention_days
  const intervalDays = usageCleanupSettings.value.interval_days
  if (!usageCleanupSettings.value.delete_all && (!Number.isInteger(days) || days < 1 || days > 3650)) {
    appStore.showError(t('admin.backup.usageLogs.invalidRetentionDays'))
    return
  }
  if (!Number.isInteger(intervalDays) || intervalDays < 1 || intervalDays > 365) {
    appStore.showError(t('admin.backup.usageLogs.invalidIntervalDays'))
    return
  }
  if (usageCleanupSettings.value.enabled && usageCleanupSettings.value.delete_all) {
    showScheduledDeleteAllConfirm.value = true
    return
  }
  await persistUsageCleanupSettings()
}

async function confirmScheduledDeleteAllSettings() {
  showScheduledDeleteAllConfirm.value = false
  await persistUsageCleanupSettings()
}

async function persistUsageCleanupSettings() {
  savingUsageCleanupSettings.value = true
  try {
    usageCleanupSettings.value = await adminAPI.usage.updateRetentionSettings(usageCleanupSettings.value)
    appStore.showSuccess(t('admin.backup.usageLogs.settingsSaved'))
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingUsageCleanupSettings.value = false
  }
}

async function measureDatabaseStorage() {
  if (disposed || storageController) return
  const controller = new AbortController()
  storageController = controller
  loadingDatabaseStorageStats.value = true
  try {
    const stats = await adminAPI.usage.getDatabaseStorageStats({ signal: controller.signal })
    if (!controller.signal.aborted) databaseStorageStats.value = stats
  } catch (error) {
    if (!controller.signal.aborted) appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    storageController = null
    loadingDatabaseStorageStats.value = false
  }
}

async function confirmUsageCleanup() {
  const days = manualUsageRetentionDays.value
  if (!manualUsageDeleteAll.value && (!Number.isInteger(days) || days < 1 || days > 3650)) {
    appStore.showError(t('admin.backup.usageLogs.invalidRetentionDays'))
    return
  }
  creatingUsageCleanup.value = true
  try {
    const task = await adminAPI.usage.createRetentionCleanup(days, manualUsageDeleteAll.value)
    showUsageCleanupConfirm.value = false
    appStore.showSuccess(t('admin.backup.usageLogs.cleanupQueued', { id: task.id }))
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    creatingUsageCleanup.value = false
  }
}

function openUsageCleanupConfirm() {
  manualUsageRetentionDays.value = usageCleanupSettings.value.retention_days
  manualUsageDeleteAll.value = usageCleanupSettings.value.delete_all
  showUsageCleanupConfirm.value = true
}

async function saveWebDAVConfig() {
  savingWebDAV.value = true
  try {
    await backupStepUp.run(() => adminAPI.backup.updateWebDAVConfig(webdavForm.value))
    appStore.showSuccess(t('admin.backup.webdav.saved'))
    await loadWebDAVConfig()
  } catch (error) {
    if (isStepUpCancelled(error)) {
      savingWebDAV.value = false
      return
    }
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingWebDAV.value = false
  }
}

async function testWebDAV() {
  testingWebDAV.value = true
  try {
    const result = await adminAPI.backup.testWebDAVConnection(webdavForm.value)
    if (result.ok) {
      appStore.showSuccess(result.message || t('admin.backup.webdav.testSuccess'))
    } else {
      appStore.showError(result.message || t('admin.backup.webdav.testFailed'))
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    testingWebDAV.value = false
  }
}

async function loadSchedule() {
  try {
    const cfg = await adminAPI.backup.getSchedule()
    scheduleForm.value = {
      enabled: cfg.enabled,
      cron_expr: cfg.cron_expr || '0 2 * * *',
      retain_days: cfg.retain_days ?? 14,
      retain_count: cfg.retain_count ?? 10,
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

async function saveSchedule() {
  savingSchedule.value = true
  try {
    await adminAPI.backup.updateSchedule(scheduleForm.value)
    appStore.showSuccess(t('admin.backup.schedule.saved'))
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    savingSchedule.value = false
  }
}

async function loadBackups() {
  loadingBackups.value = true
  try {
    const result = await adminAPI.backup.listBackups()
    backups.value = result.items || []
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  } finally {
    loadingBackups.value = false
  }
}

async function createBackup() {
  creatingBackup.value = true
  try {
    const record = await backupStepUp.run(() => adminAPI.backup.createBackup({ expire_days: manualExpireDays.value }))
    // 插入到列表顶部
    backups.value.unshift(record)
    startPolling(record.id)
  } catch (error: any) {
    if (isStepUpCancelled(error)) {
      creatingBackup.value = false
      return
    }
    if (reportStepUpBlocked(error)) {
      creatingBackup.value = false
      return
    }
    if (error?.status === 409 || error?.response?.status === 409) {
      appStore.showWarning(t('admin.backup.operations.operationInProgress'))
    } else {
      appStore.showError(error?.message || t('errors.networkError'))
    }
    creatingBackup.value = false
  }
}

async function downloadBackup(id: string) {
  try {
    const result = await backupStepUp.run(async (): Promise<BackupDownloadResponse & { blob?: Blob }> => {
      const download = await adminAPI.backup.getDownloadURL(id)
      if (download.url?.startsWith(`/admin/backups/${id}/download`)) {
        return { ...download, blob: await adminAPI.backup.downloadBackupFile(id) }
      }
      return download
    })
    if (result.parts && result.parts.length > 0) {
      downloadParts.value = result.parts
      downloadPartsModalOpen.value = true
      return
    }
    if (result.blob) {
      const link = document.createElement('a')
      const objectURL = URL.createObjectURL(result.blob)
      link.href = objectURL
      link.download = backups.value.find(record => record.id === id)?.file_name || `backup-${id}.sql.gz`
      link.click()
      window.setTimeout(() => URL.revokeObjectURL(objectURL), 1000)
      return
    }
    if (!result.url) {
      throw new Error(t('admin.backup.actions.downloadFailed'))
    }
    // 预签名 URL 带 attachment disposition，同页 anchor 导航直接触发下载；
    // 不用 window.open：step-up 弹窗 await 会耗尽瞬态用户激活，新标签页会被浏览器拦截。
    const link = document.createElement('a')
    link.href = result.url
    link.rel = 'noopener'
    link.click()
  } catch (error) {
    if (isStepUpCancelled(error)) return
    if (reportStepUpBlocked(error)) return
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

function closeDownloadParts() {
  downloadPartsModalOpen.value = false
  downloadParts.value = []
}

async function restoreBackup(id: string) {
  if (!window.confirm(t('admin.backup.actions.restoreConfirm'))) return
  const password = window.prompt(t('admin.backup.actions.restorePasswordPrompt'))
  if (!password) return
  restoringId.value = id
  try {
    const record = await backupStepUp.run(() => adminAPI.backup.restoreBackup(id, password))
    updateRecordInList(record)
    startRestorePolling(id)
  } catch (error: any) {
    restoringId.value = ''
    if (isStepUpCancelled(error)) return
    if (reportStepUpBlocked(error)) return
    // apiClient 拦截器把 HTTP 错误归一化为顶层 { status } 平面对象（无 response 字段）
    if (error?.status === 409 || error?.response?.status === 409) {
      appStore.showWarning(t('admin.backup.operations.operationInProgress'))
    } else {
      appStore.showError(error?.message || t('errors.networkError'))
    }
  }
}

async function removeBackup(id: string) {
  if (!window.confirm(t('admin.backup.actions.deleteConfirm'))) return
  try {
    await adminAPI.backup.deleteBackup(id)
    appStore.showSuccess(t('admin.backup.actions.deleted'))
    await loadBackups()
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || t('errors.networkError'))
  }
}

function statusClass(status: string): string {
  switch (status) {
    case 'completed':
      return 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300'
    case 'running':
      return 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
    case 'failed':
      return 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300'
    default:
      return 'bg-gray-100 text-gray-700 dark:bg-dark-800 dark:text-gray-300'
  }
}

function formatSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '-'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  if (bytes < 1024 * 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
  return `${(bytes / (1024 * 1024 * 1024 * 1024)).toFixed(1)} TB`
}

function formatDate(value?: string): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

onMounted(async () => {
  document.addEventListener('visibilitychange', handleVisibilityChange)
  await Promise.all([loadS3Config(), loadWebDAVConfig(), loadImageStorageConfig(), loadSchedule(), loadBackups(), loadUsageCleanupSettings()])

  // 如果有正在 running 的备份，恢复轮询
  const runningBackup = backups.value.find(r => r.status === 'running')
  if (runningBackup) {
    creatingBackup.value = true
    startPolling(runningBackup.id)
  }
  const restoringBackup = backups.value.find(r => r.restore_status === 'running')
  if (restoringBackup) {
    restoringId.value = restoringBackup.id
    startRestorePolling(restoringBackup.id)
  }
})

onBeforeUnmount(() => {
  disposed = true
  storageController?.abort()
  stopPolling()
  stopRestorePolling()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})
</script>

<style scoped>
.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.2s ease;
}
.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}
</style>
