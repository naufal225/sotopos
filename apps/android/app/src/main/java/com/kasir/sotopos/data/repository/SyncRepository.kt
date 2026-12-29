package com.kasir.sotopos.data.repository

import android.os.Build
import com.kasir.sotopos.core.auth.TokenStore
import com.kasir.sotopos.core.util.UuidV7
import com.kasir.sotopos.data.local.dao.CatalogDao
import com.kasir.sotopos.data.local.dao.SyncDao
import com.kasir.sotopos.data.local.dao.TransactionDao
import com.kasir.sotopos.data.local.entity.CategoryEntity
import com.kasir.sotopos.data.local.entity.DiscountPresetEntity
import com.kasir.sotopos.data.local.entity.ProductEntity
import com.kasir.sotopos.data.local.entity.SyncStateEntity
import com.kasir.sotopos.data.remote.SotoPosApi
import com.kasir.sotopos.data.remote.dto.SyncAuditLogInputDto
import com.kasir.sotopos.data.remote.dto.SyncPaymentInputDto
import com.kasir.sotopos.data.remote.dto.SyncPullRequestDto
import com.kasir.sotopos.data.remote.dto.SyncPushRequestDto
import com.kasir.sotopos.data.remote.dto.SyncTransactionInputDto
import com.kasir.sotopos.data.remote.dto.SyncTransactionItemDto
import com.kasir.sotopos.data.remote.dto.SyncVoidRequestInputDto
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class SyncRepository @Inject constructor(
    private val api: SotoPosApi,
    private val tokenStore: TokenStore,
    private val catalogDao: CatalogDao,
    private val transactionDao: TransactionDao,
    private val syncDao: SyncDao,
) {
    suspend fun pushAndPull(): Result<Unit> = runCatching {
        if (!tokenStore.isPaired()) return@runCatching

        val pendingTxs = transactionDao.getPendingTransactions(limit = 100)
        val pendingVoids = syncDao.getPendingVoidRequests(limit = 100)
        val pendingAudits = syncDao.getPendingAuditLogs(limit = 200)

        var sessionRevoked = syncDao.getSyncState()?.sessionRevoked ?: false

        // 1. Push hanya jika ada antrean PENDING
        if (pendingTxs.isNotEmpty() || pendingVoids.isNotEmpty() || pendingAudits.isNotEmpty()) {
            val txInputs = pendingTxs.map { tx ->
                val items = transactionDao.getItemsForTransaction(tx.id)
                val payments = transactionDao.getPaymentsForTransaction(tx.id)
                SyncTransactionInputDto(
                    id = tx.id,
                    receiptNumber = tx.receiptNumber,
                    orderType = tx.orderType,
                    status = tx.status,
                    grossAmount = tx.grossAmount,
                    discountPresetId = tx.discountPresetId,
                    discountName = tx.discountName,
                    discountAmount = tx.discountAmount,
                    netAmount = tx.netAmount,
                    createdAtDevice = tx.createdAtDevice,
                    deviceName = tx.deviceName,
                    createdIpDevice = tx.createdIpDevice,
                    wifiSsid = tx.wifiSsid,
                    latitude = tx.latitude,
                    longitude = tx.longitude,
                    locationStatus = tx.locationStatus,
                    items = items.map {
                        SyncTransactionItemDto(
                            id = it.id,
                            productId = it.productId,
                            productName = it.productName,
                            categoryName = it.categoryName,
                            unitPrice = it.unitPrice,
                            quantity = it.quantity,
                            lineTotal = it.lineTotal,
                        )
                    },
                    payments = payments.map {
                        SyncPaymentInputDto(
                            id = it.id,
                            method = it.method,
                            amount = it.amount,
                            receivedAmount = it.receivedAmount,
                            changeAmount = it.changeAmount,
                            status = it.status,
                            paidAt = it.paidAt,
                        )
                    },
                )
            }

            val pushResp = api.push(
                SyncPushRequestDto(
                    batchId = UuidV7.generate().toString(),
                    deviceName = tokenStore.getDeviceName()?.takeIf { it.isNotBlank() } ?: Build.MODEL,
                    transactions = txInputs,
                    voidRequests = pendingVoids.map {
                        SyncVoidRequestInputDto(it.id, it.transactionId, it.reason, it.requestedAt)
                    },
                    auditLogs = pendingAudits.map {
                        SyncAuditLogInputDto(
                            id = it.id,
                            action = it.action,
                            entityType = it.entityType,
                            entityId = it.entityId,
                            reason = it.reason,
                            deviceName = it.deviceName,
                            deviceIp = it.deviceIp,
                            wifiSsid = it.wifiSsid,
                            latitude = it.latitude,
                            longitude = it.longitude,
                            locationStatus = it.locationStatus,
                            correlationId = it.correlationId,
                            createdAtDevice = it.createdAtDevice,
                        )
                    },
                ),
            )

            pushResp.transactions.forEach { ack ->
                transactionDao.updateSyncStatus(
                    id = ack.id,
                    status = ack.status,
                    flag = ack.flag ?: "NONE",
                    error = ack.error,
                )
            }
            pushResp.voidRequests.forEach { ack ->
                syncDao.updateVoidSyncStatus(ack.id, ack.status)
            }
            pushResp.auditLogs.forEach { ack ->
                syncDao.updateAuditSyncStatus(ack.id, ack.status)
            }
            sessionRevoked = sessionRevoked || pushResp.sessionRevoked
        }

        // 2. Pull delta katalog & update status void
        val cursor = syncDao.getSyncState()?.lastSyncedAt
        val pullResp = api.pull(SyncPullRequestDto(lastSyncedAt = cursor))
        if (pullResp.categories.isNotEmpty()) {
            catalogDao.upsertCategories(
                pullResp.categories.map {
                    CategoryEntity(it.id, it.name, it.sortOrder, it.isActive, it.updatedAt)
                },
            )
        }
        if (pullResp.products.isNotEmpty()) {
            catalogDao.upsertProducts(
                pullResp.products.map {
                    ProductEntity(it.id, it.categoryId, it.sku, it.name, it.price, it.imageUrl, it.isActive, it.version, it.updatedAt)
                },
            )
        }
        if (pullResp.discountPresets.isNotEmpty()) {
            catalogDao.upsertDiscounts(
                pullResp.discountPresets.map {
                    DiscountPresetEntity(it.id, it.name, it.discountType, it.value, it.isActive, it.updatedAt)
                },
            )
        }
        pullResp.voidUpdates.forEach { upd ->
            syncDao.applyVoidUpdate(upd.id, upd.status, upd.reviewNote, upd.reviewedAt)
        }

        syncDao.upsertSyncState(
            SyncStateEntity(
                id = 1,
                lastSyncedAt = pullResp.serverTime,
                sessionRevoked = sessionRevoked || pullResp.sessionRevoked,
            ),
        )
    }
}