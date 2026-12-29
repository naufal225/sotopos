package com.kasir.sotopos.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey

@Entity(tableName = "categories")
data class CategoryEntity(
    @PrimaryKey val id: String,
    val name: String,
    @ColumnInfo(name = "sort_order") val sortOrder: Int,
    @ColumnInfo(name = "is_active") val isActive: Boolean,
    @ColumnInfo(name = "updated_at") val updatedAt: String,
)

@Entity(tableName = "products")
data class ProductEntity(
    @PrimaryKey val id: String,
    @ColumnInfo(name = "category_id") val categoryId: String,
    val sku: String?,
    val name: String,
    val price: Long,
    @ColumnInfo(name = "image_url") val imageUrl: String?,
    @ColumnInfo(name = "is_active") val isActive: Boolean,
    val version: Int,
    @ColumnInfo(name = "updated_at") val updatedAt: String,
)

@Entity(tableName = "discount_presets")
data class DiscountPresetEntity(
    @PrimaryKey val id: String,
    val name: String,
    @ColumnInfo(name = "discount_type") val discountType: String, // PERCENT | FIXED
    val value: Long,
    @ColumnInfo(name = "is_active") val isActive: Boolean,
    @ColumnInfo(name = "updated_at") val updatedAt: String,
)