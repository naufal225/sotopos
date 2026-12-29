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