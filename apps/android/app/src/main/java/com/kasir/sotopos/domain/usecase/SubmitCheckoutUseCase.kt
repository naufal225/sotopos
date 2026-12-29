package com.kasir.sotopos.domain.usecase

import android.os.Build
import com.kasir.sotopos.core.auth.TokenStore
import com.kasir.sotopos.core.printer.ReceiptData
import com.kasir.sotopos.core.printer.ReceiptLine
import com.kasir.sotopos.core.printer.ReceiptPrinter
import com.kasir.sotopos.core.util.UuidV7
import com.kasir.sotopos.data.local.dao.TransactionDao
import com.kasir.sotopos.data.local.entity.AuditLogEntity
import com.kasir.sotopos.data.local.entity.PaymentEntity
import com.kasir.sotopos.data.local.entity.ProductEntity
import com.kasir.sotopos.data.local.entity.TransactionEntity
import com.kasir.sotopos.data.local.entity.TransactionItemEntity
import java.time.Instant
import java.util.Locale
import javax.inject.Inject

data class CartLineInput(
    val product: ProductEntity,
    val categoryName: String,
    val quantity: Int,
)

data class CheckoutResult(
    val transactionId: String,
    val receiptNumber: String,
    val netAmount: Long,
    val changeAmount: Long,
)

class SubmitCheckoutUseCase @Inject constructor(
    private val transactionDao: TransactionDao,
    private val tokenStore: TokenStore,
    private val receiptPrinter: ReceiptPrinter,
) {
    suspend operator fun invoke(
        orderType: String,
        items: List<CartLineInput>,
        receivedAmount: Long,
    ): Result<CheckoutResult> = runCatching {
        require(items.isNotEmpty()) { "Keranjang masih kosong." }
        require(orderType == "DINE_IN" || orderType == "TAKEAWAY") { "Tipe pesanan tidak valid." }

        val txId = UuidV7.generate().toString()
        val nowIso = Instant.now().toString()
        val receiptNumber = "TRX-OFF-" + txId.replace("-", "").takeLast(10).uppercase(Locale.ROOT)
        val deviceName = tokenStore.getDeviceName()?.takeIf { it.isNotBlank() } ?: Build.MODEL

        var grossAmount = 0L
        val itemEntities = items.map { line ->
            require(line.quantity in 1..999) { "Jumlah item harus antara 1 dan 999." }
            val lineTotal = Math.multiplyExact(line.product.price, line.quantity.toLong())
            grossAmount = Math.addExact(grossAmount, lineTotal)
            TransactionItemEntity(
                id = UuidV7.generate().toString(),
                transactionId = txId,
                productId = line.product.id,
                productName = line.product.name,
                categoryName = line.categoryName,
                unitPrice = line.product.price,
                quantity = line.quantity,
                lineTotal = lineTotal,
            )
        }

        val discountAmount = 0L // Diskon UI disembunyikan dulu di MVP
        val netAmount = grossAmount - discountAmount
        require(receivedAmount >= netAmount) { "Uang diterima kurang dari total tagihan." }
        val changeAmount = receivedAmount - netAmount

        val txEntity = TransactionEntity(
            id = txId,
            receiptNumber = receiptNumber,
            orderType = orderType,
            status = "COMPLETED",
            grossAmount = grossAmount,
            discountPresetId = null,
            discountName = null,
            discountAmount = discountAmount,
            netAmount = netAmount,
            createdAtDevice = nowIso,
            deviceName = deviceName,
            createdIpDevice = null,
            wifiSsid = null,
            latitude = null,
            longitude = null,
            locationStatus = "UNAVAILABLE",
            syncStatus = "PENDING",
        )

        val paymentEntity = PaymentEntity(
            id = UuidV7.generate().toString(),
            transactionId = txId,
            method = "CASH",
            amount = netAmount,
            receivedAmount = receivedAmount,
            changeAmount = changeAmount,
            status = "PAID",
            paidAt = nowIso,
        )

        val auditEntity = AuditLogEntity(
            id = UuidV7.generate().toString(),
            action = "TRANSACTION_CREATED_LOCAL",
            entityType = "transaction",
            entityId = txId,
            deviceName = deviceName,
            deviceIp = null,
            wifiSsid = null,
            latitude = null,
            longitude = null,
            locationStatus = "UNAVAILABLE",
            createdAtDevice = nowIso,
            syncStatus = "PENDING",
        )

        transactionDao.insertCheckoutAtomic(
            tx = txEntity,
            items = itemEntities,
            payments = listOf(paymentEntity),
            auditLog = auditEntity,
        )

        receiptPrinter.printReceipt(
            ReceiptData(
                receiptNumber = receiptNumber,
                orderType = orderType,
                items = itemEntities.map { ReceiptLine(it.productName, it.quantity, it.lineTotal) },
                netAmount = netAmount,
                receivedAmount = receivedAmount,
                changeAmount = changeAmount,
                createdAtUtc = nowIso,
            ),
        )

        CheckoutResult(
            transactionId = txId,
            receiptNumber = receiptNumber,
            netAmount = netAmount,
            changeAmount = changeAmount,
        )
    }
}