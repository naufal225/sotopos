package com.kasir.sotopos.feature.cashier

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kasir.sotopos.data.local.dao.CatalogDao
import com.kasir.sotopos.data.local.dao.TransactionDao
import com.kasir.sotopos.data.sync.SyncScheduler
import com.kasir.sotopos.domain.usecase.CartLineInput
import com.kasir.sotopos.domain.usecase.SubmitCheckoutUseCase
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltViewModel
class CashierViewModel @Inject constructor(
    catalogDao: CatalogDao,
    transactionDao: TransactionDao,
    private val submitCheckout: SubmitCheckoutUseCase,
    private val syncScheduler: SyncScheduler
) : ViewModel() {

    private val _uiState = MutableStateFlow(CashierUiState())
    val uiState: StateFlow<CashierUiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            catalogDao.observeActiveCategories().collect { cats ->
                _uiState.update { it.copy(categories = cats) }
            }
        }
        viewModelScope.launch {
            catalogDao.observeActiveProducts().collect { prods ->
                _uiState.update { it.copy(products = prods) }
            }
        }
        viewModelScope.launch {
            transactionDao.observePendingCount().collect { count ->
                _uiState.update { it.copy(pendingSyncCount = count) }
            }
        }
        syncScheduler.enqueueImmediateSync()
        syncScheduler.schedulePeriodicSync()
    }

    fun onSelectCategory(categoryId: String?) {
        _uiState.update { it.copy(selectedCategoryId = categoryId) }
    }

    fun onSearchChange(query: String) {
        _uiState.update { it.copy(searchQuery = query) }
    }

    fun onOrderTypeChange(orderType: String) {
        _uiState.update { it.copy(orderType = orderType) }
    }

    fun onAddItem(productId: String) {
        _uiState.update { state ->
            val next = ((state.cart[productId] ?: 0) + 1).coerceAtMost(999)
            state.copy(cart = state.cart + (productId to next), errorMessage = null)
        }
    }

    fun onDecrementItem(productId: String) {
        _uiState.update { state ->
            val current = state.cart[productId] ?: 0
            val updated = if (current <= 1) state.cart - productId else state.cart + (productId to current - 1)
            state.copy(cart = updated, errorMessage = null)
        }
    }

    fun onReceivedAmountChange(value: String) {
        _uiState.update { it.copy(receivedAmountText = value.filter { ch -> ch.isDigit() }, errorMessage = null) }
    }

    fun onExactAmount() {
        _uiState.update { it.copy(receivedAmountText = it.totalAmount.toString(), errorMessage = null) }
    }

    fun onDismissSuccess() {
        _uiState.update { it.copy(lastSuccess = null) }
    }

    fun onCheckout() {
        val state = _uiState.value
        if (state.isSubmitting) return
        if (state.cart.isEmpty()) {
            _uiState.update { it.copy(errorMessage = "Keranjang masih kosong.") }
            return
        }
        if (state.receivedAmount < state.totalAmount) {
            _uiState.update { it.copy(errorMessage = "Uang diterima kurang dari total.") }
            return
        }

        val catNames = state.categories.associate { it.id to it.name }
        val prodsById = state.products.associateBy { it.id }
        val lines = state.cart.mapNotNull { (id, qty) ->
            val product = prodsById[id] ?: return@mapNotNull null
            CartLineInput(
                product = product,
                categoryName = catNames[product.categoryId] ?: "Umum",
                quantity = qty,
            )
        }

        viewModelScope.launch {
            _uiState.update { it.copy(isSubmitting = true, errorMessage = null) }
            submitCheckout(
                orderType = state.orderType,
                items = lines,
                receivedAmount = state.receivedAmount,
            ).onSuccess { result ->
                _uiState.update {
                    it.copy(
                        isSubmitting = false,
                        cart = emptyMap(),
                        receivedAmountText = "",
                        lastSuccess = result,
                    )
                }
                syncScheduler.enqueueImmediateSync()
            }.onFailure { err ->
                _uiState.update {
                    it.copy(isSubmitting = false, errorMessage = err.message ?: "Gagal menyimpan transaksi.")
                }
            }
        }
    }
}