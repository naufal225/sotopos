package com.kasir.sotopos.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey

@Entity(tableName = "void_requests")
data class VoidRequestEntity(
    @PrimaryKey val id: String,
    @ColumnInfo(name = "transaction_id") val transactionId: String,
    val reason: String,
    val status: String, // PENDING | APPROVED | REJECTED
    @ColumnInfo(name = "review_note") val reviewNote: String? = null,
    @ColumnInfo(name = "requested_at") val requestedAt: String,
    @ColumnInfo(name = "reviewed_at") val reviewedAt: String? = null,
    @ColumnInfo(name = "sync_status") val syncStatus: String, // PENDING | SYNCED | ALREADY_SYNCED | FAILED
)

@Entity(tableName = "audit_logs")
data class AuditLogEntity(
    @PrimaryKey val id: String,
    val action: String,
    @ColumnInfo(name = "entity_type") val entityType: String,
    @ColumnInfo(name = "entity_id") val entityId: String?,
    @ColumnInfo(name = "before_data") val beforeData: String? = null,
    @ColumnInfo(name = "after_data") val afterData: String? = null,
    val reason: String? = null,
    @ColumnInfo(name = "device_name") val deviceName: String?,
    @ColumnInfo(name = "device_ip") val deviceIp: String?,
    @ColumnInfo(name = "wifi_ssid") val wifiSsid: String?,
    val latitude: Double?,
    val longitude: Double?,
    @ColumnInfo(name = "location_status") val locationStatus: String,
    @ColumnInfo(name = "correlation_id") val correlationId: String? = null,
    @ColumnInfo(name = "created_at_device") val createdAtDevice: String,
    @ColumnInfo(name = "sync_status") val syncStatus: String,
)

@Entity(tableName = "sync_state")
data class SyncStateEntity(
    @PrimaryKey val id: Int = 1,
    @ColumnInfo(name = "last_synced_at") val lastSyncedAt: String? = null,
    @ColumnInfo(name = "session_revoked") val sessionRevoked: Boolean = false,
)