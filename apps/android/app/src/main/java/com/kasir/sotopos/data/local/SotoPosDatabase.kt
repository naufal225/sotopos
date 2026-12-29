package com.kasir.sotopos.data.local

import androidx.room.Database
import androidx.room.RoomDatabase
import com.kasir.sotopos.data.local.dao.CatalogDao
import com.kasir.sotopos.data.local.dao.SyncDao
import com.kasir.sotopos.data.local.dao.TransactionDao
import com.kasir.sotopos.data.local.entity.AuditLogEntity
import com.kasir.sotopos.data.local.entity.CategoryEntity
import com.kasir.sotopos.data.local.entity.DiscountPresetEntity
import com.kasir.sotopos.data.local.entity.PaymentEntity
import com.kasir.sotopos.data.local.entity.ProductEntity
import com.kasir.sotopos.data.local.entity.SyncStateEntity
import com.kasir.sotopos.data.local.entity.TransactionEntity
import com.kasir.sotopos.data.local.entity.TransactionItemEntity
import com.kasir.sotopos.data.local.entity.VoidRequestEntity

@Database(
    entities = [
        CategoryEntity::class,
        ProductEntity::class,
        DiscountPresetEntity::class,
        TransactionEntity::class,
        TransactionItemEntity::class,
        PaymentEntity::class,
        VoidRequestEntity::class,
        AuditLogEntity::class,
        SyncStateEntity::class,
    ],
    version = 1,
    exportSchema = true,
)
abstract class SotoPosDatabase : RoomDatabase() {
    abstract fun catalogDao(): CatalogDao
    abstract fun transactionDao(): TransactionDao
    abstract fun syncDao(): SyncDao
}