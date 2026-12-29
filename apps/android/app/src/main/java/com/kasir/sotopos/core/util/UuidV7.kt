package com.kasir.sotopos.core.util

import java.security.SecureRandom
import java.util.UUID

object UuidV7 {
    private val random = SecureRandom()

    fun generate(): UUID {
        val timestamp = System.currentTimeMillis()
        val value = ByteArray(16)
        random.nextBytes(value)

        // 48-bit Unix epoch milliseconds (big-endian)
        value[0] = ((timestamp ushr 40) and 0xFF).toByte()
        value[1] = ((timestamp ushr 32) and 0xFF).toByte()
        value[2] = ((timestamp ushr 24) and 0xFF).toByte()
        value[3] = ((timestamp ushr 16) and 0xFF).toByte()
        value[4] = ((timestamp ushr 8) and 0xFF).toByte()
        value[5] = (timestamp and 0xFF).toByte()

        // Version 7 (0111xxxx) & RFC 4122 variant (10xxxxxx)
        value[6] = ((value[6].toInt() and 0x0F) or 0x70).toByte()
        value[8] = ((value[8].toInt() and 0x3F) or 0x80).toByte()

        var msb = 0L
        var lsb = 0L
        for (i in 0..7) msb = (msb shl 8) or (value[i].toLong() and 0xFF)
        for (i in 8..15) lsb = (lsb shl 8) or (value[i].toLong() and 0xFF)
        return UUID(msb, lsb)
    }
}