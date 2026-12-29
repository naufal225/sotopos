package com.kasir.sotopos.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey

@Entity(tableName = "transactions")
data class TransactionEntity(
    @PrimaryKey val id: String, // UUIDv7 client
    @ColumnInfo(name = "receipt_number") val receiptNumber: String,
    @ColumnInfo(name = "order_type") val orderType: String, // DINE_IN | TAKEAWAY
    val status: String, // COMPLETED | VOID_PENDING | VOID
    @ColumnInfo(name = "gross_amount") val grossAmount: Long,
    @ColumnInfo(name = "discount_preset_id") val discountPresetId: String?,
    @ColumnInfo(name = "discount_name") val discountName: String?,
    @ColumnInfo(name = "discount_amount") val discountAmount: Long,
    @ColumnInfo(name = "net_amount") val netAmount: Long,
    @ColumnInfo(name = "created_at_device") val createdAtDevice: String,
    @ColumnInfo(name = "device_name") val deviceName: String?,
    @ColumnInfo(name = "created_ip_device") val createdIpDevice: String?,
    @ColumnInfo(name = "wifi_ssid") val wifiSsid: String?,
    val latitude: Double?,
    val longitude: Double?,
    @ColumnInfo(name = "location_status") val locationStatus: String, // AVAILABLE | DENIED | UNAVAILABLE
    @ColumnInfo(name = "sync_status") val syncStatus: String, // PENDING | SYNCED | ALREADY_SYNCED | FLAGGED | FAILED
    @ColumnInfo(name = "offline_flag") val offlineFlag: String = "NONE",
    @ColumnInfo(name = "sync_error") val syncError: String? = null,
)

@Entity(tableName = "transaction_items")
data class TransactionItemEntity(
    @PrimaryKey val id: String, // UUIDv7 client
    @ColumnInfo(name = "transaction_id") val transactionId: String,
    @ColumnInfo(name = "product_id") val productId: String?,
    @ColumnInfo(name = "product_name") val productName: String,
    @ColumnInfo(name = "category_name") val categoryName: String,
    @ColumnInfo(name = "unit_price") val unitPrice: Long,
    val quantity: Int,
    @ColumnInfo(name = "line_total") val lineTotal: Long,
)

@Entity(tableName = "payments")
data class PaymentEntity(
    @PrimaryKey val id: String, // UUIDv7 client
    @ColumnInfo(name = "transaction_id") val transactionId: String,
    val method: String, // CASH
    val amount: Long,
    @ColumnInfo(name = "received_amount") val receivedAmount: Long,
    @ColumnInfo(name = "change_amount") val changeAmount: Long,
    val status: String, // PAID
    @ColumnInfo(name = "paid_at") val paidAt: String,
)