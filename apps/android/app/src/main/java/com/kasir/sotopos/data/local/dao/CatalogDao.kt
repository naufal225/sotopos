package com.kasir.sotopos.data.local.dao

import androidx.room.Dao
import androidx.room.Query
import androidx.room.Upsert
import com.kasir.sotopos.data.local.entity.CategoryEntity
import com.kasir.sotopos.data.local.entity.DiscountPresetEntity
import com.kasir.sotopos.data.local.entity.ProductEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface CatalogDao {
    @Query("SELECT * FROM categories WHERE is_active = 1 ORDER BY sort_order ASC, name ASC")
    fun observeActiveCategories(): Flow<List<CategoryEntity>>

    @Query("SELECT * FROM products WHERE is_active = 1 ORDER BY name ASC")
    fun observeActiveProducts(): Flow<List<ProductEntity>>

    @Query("SELECT * FROM discount_presets WHERE is_active = 1 ORDER BY name ASC")
    fun observeActiveDiscounts(): Flow<List<DiscountPresetEntity>>

    @Upsert
    suspend fun upsertCategories(items: List<CategoryEntity>)

    @Upsert
    suspend fun upsertProducts(items: List<ProductEntity>)

    @Upsert
    suspend fun upsertDiscounts(items: List<DiscountPresetEntity>)
}