package com.kasir.sotopos.core.util

import java.text.NumberFormat
import java.util.Locale

object MoneyFormatter {
    private val indonesia = Locale.Builder().setLanguage("id").setRegion("ID").build()

    fun formatRupiah(amount: Long): String {
        val nf = NumberFormat.getIntegerInstance(indonesia)
        val prefix = if (amount < 0) "-Rp " else "Rp "
        return prefix + nf.format(kotlin.math.abs(amount))
    }
}