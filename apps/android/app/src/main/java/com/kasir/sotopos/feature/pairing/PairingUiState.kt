package com.kasir.sotopos.feature.pairing

data class PairingUiState(
    val code: String = "",
    val deviceName: String = "",
    val isLoading: Boolean = false,
    val errorMessage: String? = null,
    val isSuccess: Boolean = false,
)