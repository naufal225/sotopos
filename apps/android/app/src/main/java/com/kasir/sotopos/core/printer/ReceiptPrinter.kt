package com.kasir.sotopos.core.printer

import android.util.Log
import com.kasir.sotopos.core.util.MoneyFormatter
import javax.inject.Inject
import javax.inject.Singleton

data class ReceiptData(
    val receiptNumber: String,
    val orderType: String,
    val items: List<ReceiptLine>,
    val netAmount: Long,
    val receivedAmount: Long,
    val changeAmount: Long,
    val createdAtUtc: String,
)

data class ReceiptLine(
    val name: String,
    val quantity: Int,
    val lineTotal: Long,
)

interface ReceiptPrinter {
    suspend fun connect(): Result<Unit>
    suspend fun printReceipt(data: ReceiptData): Result<Unit>
    suspend fun testPrint(): Result<Unit>
}

@Singleton
class MockReceiptPrinter @Inject constructor() : ReceiptPrinter {
    override suspend fun connect(): Result<Unit> = Result.success(Unit)

    override suspend fun printReceipt(data: ReceiptData): Result<Unit> {
        Log.d("MockReceiptPrinter", buildString {
            appendLine("=== STRUK ${data.receiptNumber} (${data.orderType}) ===")
            data.items.forEach { appendLine("${it.quantity}x ${it.name} = ${MoneyFormatter.formatRupiah(it.lineTotal)}") }
            appendLine("Total   : ${MoneyFormatter.formatRupiah(data.netAmount)}")
            appendLine("Bayar   : ${MoneyFormatter.formatRupiah(data.receivedAmount)}")
            appendLine("Kembali : ${MoneyFormatter.formatRupiah(data.changeAmount)}")
        })
        return Result.success(Unit)
    }

    override suspend fun testPrint(): Result<Unit> {
        Log.d("MockReceiptPrinter", "Test print OK")
        return Result.success(Unit)
    }
}