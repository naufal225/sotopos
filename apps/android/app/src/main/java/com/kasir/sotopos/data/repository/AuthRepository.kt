package com.kasir.sotopos.data.repository

import android.os.Build
import com.kasir.sotopos.core.auth.SessionInfo
import com.kasir.sotopos.core.auth.TokenStore
import com.kasir.sotopos.data.local.dao.CatalogDao
import com.kasir.sotopos.data.local.dao.SyncDao
import com.kasir.sotopos.data.local.entity.CategoryEntity
import com.kasir.sotopos.data.local.entity.DiscountPresetEntity
import com.kasir.sotopos.data.local.entity.ProductEntity
import com.kasir.sotopos.data.local.entity.SyncStateEntity
import com.kasir.sotopos.data.remote.SotoPosApi
import com.kasir.sotopos.data.remote.dto.PairRequestDto
import com.kasir.sotopos.data.remote.dto.SyncPullRequestDto
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class AuthRepository @Inject constructor(
    private val api: SotoPosApi,
    private val tokenStore: TokenStore,
    private val catalogDao: CatalogDao,
    private val syncDao: SyncDao,
) {
    fun isPaired(): Boolean = tokenStore.isPaired()

    suspend fun pairAndInitialSync(rawCode: String, deviceName: String): Result<Unit> = runCatching {
        val response = api.pair(
            PairRequestDto(
                code = rawCode.trim(),
                deviceName = deviceName.trim().ifBlank { Build.MODEL },
                deviceModel = Build.MODEL,
                androidVersion = Build.VERSION.RELEASE ?: "unknown",
            ),
        )

        tokenStore.saveSession(
            SessionInfo(
                accessToken = response.accessToken,
                refreshToken = response.refreshToken,
                deviceToken = response.device.deviceToken,
                deviceId = response.device.id,
                deviceName = response.device.deviceName,
                tenantId = response.user.tenantId.orEmpty(),
                outletId = response.user.outletId.orEmpty(),
                cashierId = response.user.id,
            ),
        )

        // Tarik katalog awal & simpan ke Room agar kasir langsung siap offline.
        val pull = api.pull(SyncPullRequestDto(lastSyncedAt = null))
        catalogDao.upsertCategories(
            pull.categories.map {
                CategoryEntity(
                    id = it.id,
                    name = it.name,
                    sortOrder = it.sortOrder,
                    isActive = it.isActive,
                    updatedAt = it.updatedAt,
                )
            },
        )
        catalogDao.upsertProducts(
            pull.products.map {
                ProductEntity(
                    id = it.id,
                    categoryId = it.categoryId,
                    sku = it.sku,
                    name = it.name,
                    price = it.price,
                    imageUrl = it.imageUrl,
                    isActive = it.isActive,
                    version = it.version,
                    updatedAt = it.updatedAt,
                )
            },
        )
        catalogDao.upsertDiscounts(
            pull.discountPresets.map {
                DiscountPresetEntity(
                    id = it.id,
                    name = it.name,
                    discountType = it.discountType,
                    value = it.value,
                    isActive = it.isActive,
                    updatedAt = it.updatedAt,
                )
            },
        )
        syncDao.upsertSyncState(
            SyncStateEntity(
                id = 1,
                lastSyncedAt = pull.serverTime,
                sessionRevoked = pull.sessionRevoked,
            ),
        )
    }
}