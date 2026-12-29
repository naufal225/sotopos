package com.kasir.sotopos.feature.cashier

import com.kasir.sotopos.data.local.entity.CategoryEntity
import com.kasir.sotopos.data.local.entity.ProductEntity
import com.kasir.sotopos.domain.usecase.CheckoutResult

data class CashierUiState(
    val categories: List<CategoryEntity> = emptyList(),
    val products: List<ProductEntity> = emptyList(),
    val selectedCategoryId: String? = null,
    val searchQuery: String = "",
    val orderType: String = "DINE_IN",
    val cart: Map<String, Int> = emptyMap(),
    val receivedAmountText: String = "",
    val pendingSyncCount: Int = 0,
    val isSubmitting: Boolean = false,
    val errorMessage: String? = null,
    val lastSuccess: CheckoutResult? = null,
) {
    val filteredProducts: List<ProductEntity>
        get() = products.filter { p ->
            val matchCategory = selectedCategoryId == null || p.categoryId == selectedCategoryId
            val matchSearch = searchQuery.isBlank() || p.name.contains(searchQuery.trim(), ignoreCase = true)
            matchCategory && matchSearch
        }

    val totalItems: Int get() = cart.values.sum()

    val totalAmount: Long
        get() {
            val byId = products.associateBy { it.id }
            return cart.entries.sumOf { (id, qty) -> (byId[id]?.price ?: 0L) * qty.toLong() }
        }

    val receivedAmount: Long
        get() = receivedAmountText.filter { it.isDigit() }.toLongOrNull() ?: 0L

    val changeAmount: Long
        get() = (receivedAmount - totalAmount).coerceAtLeast(0L)
}