package com.kasir.sotopos.data.remote.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class SyncPullRequestDto(
    @SerialName("last_synced_at") val lastSyncedAt: String? = null,
)

@Serializable
data class SyncPullResponseDto(
    @SerialName("server_time") val serverTime: String,
    @SerialName("session_revoked") val sessionRevoked: Boolean,
    @SerialName("offline_limit_days") val offlineLimitDays: Int,
    val categories: List<PullCategoryDto> = emptyList(),
    val products: List<PullProductDto> = emptyList(),
    @SerialName("discount_presets") val discountPresets: List<PullDiscountDto> = emptyList(),
    @SerialName("void_updates") val voidUpdates: List<PullVoidUpdateDto> = emptyList(),
)

@Serializable
data class PullCategoryDto(
    val id: String,
    val name: String,
    @SerialName("sort_order") val sortOrder: Int,
    @SerialName("is_active") val isActive: Boolean,
    @SerialName("updated_at") val updatedAt: String,
)

@Serializable
data class PullProductDto(
    val id: String,
    @SerialName("category_id") val categoryId: String,
    val sku: String? = null,
    val name: String,
    val price: Long,
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("is_active") val isActive: Boolean,
    val version: Int,
    @SerialName("updated_at") val updatedAt: String,
)

@Serializable
data class PullDiscountDto(
    val id: String,
    val name: String,
    @SerialName("discount_type") val discountType: String,
    val value: Long,
    @SerialName("is_active") val isActive: Boolean,
    @SerialName("updated_at") val updatedAt: String,
)

@Serializable
data class PullVoidUpdateDto(
    val id: String,
    @SerialName("transaction_id") val transactionId: String,
    val status: String,
    @SerialName("review_note") val reviewNote: String? = null,
    @SerialName("reviewed_at") val reviewedAt: String? = null,
)

@Serializable
data class SyncPushRequestDto(
    @SerialName("batch_id") val batchId: String,
    @SerialName("device_name") val deviceName: String,
    @SerialName("wifi_ssid") val wifiSsid: String? = null,
    val transactions: List<SyncTransactionInputDto> = emptyList(),
    @SerialName("void_requests") val voidRequests: List<SyncVoidRequestInputDto> = emptyList(),
    @SerialName("audit_logs") val auditLogs: List<SyncAuditLogInputDto> = emptyList(),
)

@Serializable
data class SyncTransactionInputDto(
    val id: String,
    @SerialName("receipt_number") val receiptNumber: String,
    @SerialName("order_type") val orderType: String,
    val status: String,
    @SerialName("gross_amount") val grossAmount: Long,
    @SerialName("discount_preset_id") val discountPresetId: String? = null,
    @SerialName("discount_name") val discountName: String? = null,
    @SerialName("discount_amount") val discountAmount: Long,
    @SerialName("net_amount") val netAmount: Long,
    @SerialName("created_at_device") val createdAtDevice: String,
    @SerialName("device_name") val deviceName: String? = null,
    @SerialName("created_ip_device") val createdIpDevice: String? = null,
    @SerialName("wifi_ssid") val wifiSsid: String? = null,
    val latitude: Double? = null,
    val longitude: Double? = null,
    @SerialName("location_status") val locationStatus: String,
    val items: List<SyncTransactionItemDto>,
    val payments: List<SyncPaymentInputDto>,
)

@Serializable
data class SyncTransactionItemDto(
    val id: String,
    @SerialName("product_id") val productId: String? = null,
    @SerialName("product_name") val productName: String,
    @SerialName("category_name") val categoryName: String,
    @SerialName("unit_price") val unitPrice: Long,
    val quantity: Int,
    @SerialName("line_total") val lineTotal: Long,
)

@Serializable
data class SyncPaymentInputDto(
    val id: String,
    val method: String,
    val amount: Long,
    @SerialName("received_amount") val receivedAmount: Long,
    @SerialName("change_amount") val changeAmount: Long,
    val status: String,
    @SerialName("paid_at") val paidAt: String? = null,
)

@Serializable
data class SyncVoidRequestInputDto(
    val id: String,
    @SerialName("transaction_id") val transactionId: String,
    val reason: String,
    @SerialName("requested_at") val requestedAt: String,
)

@Serializable
data class SyncAuditLogInputDto(
    val id: String,
    val action: String,
    @SerialName("entity_type") val entityType: String,
    @SerialName("entity_id") val entityId: String? = null,
    val reason: String? = null,
    @SerialName("device_name") val deviceName: String? = null,
    @SerialName("device_ip") val deviceIp: String? = null,
    @SerialName("wifi_ssid") val wifiSsid: String? = null,
    val latitude: Double? = null,
    val longitude: Double? = null,
    @SerialName("location_status") val locationStatus: String,
    @SerialName("correlation_id") val correlationId: String? = null,
    @SerialName("created_at_device") val createdAtDevice: String,
)

@Serializable
data class SyncPushResponseDto(
    @SerialName("batch_id") val batchId: String,
    @SerialName("received_at_server") val receivedAtServer: String,
    @SerialName("session_revoked") val sessionRevoked: Boolean,
    val transactions: List<SyncItemAckDto> = emptyList(),
    @SerialName("void_requests") val voidRequests: List<SyncItemAckDto> = emptyList(),
    @SerialName("audit_logs") val auditLogs: List<SyncItemAckDto> = emptyList(),
)

@Serializable
data class SyncItemAckDto(
    val id: String,
    val status: String, // SYNCED | ALREADY_SYNCED | FLAGGED | FAILED
    val flag: String? = null,
    val error: String? = null,
)