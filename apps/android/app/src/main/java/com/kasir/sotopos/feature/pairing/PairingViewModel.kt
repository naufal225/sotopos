package com.kasir.sotopos.feature.pairing

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.kasir.sotopos.data.repository.AuthRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import retrofit2.HttpException
import java.io.IOException
import javax.inject.Inject

@HiltViewModel
class PairingViewModel @Inject constructor(
    private val authRepository: AuthRepository,
) : ViewModel() {

    private val _uiState = MutableStateFlow(PairingUiState())
    val uiState: StateFlow<PairingUiState> = _uiState.asStateFlow()

    val isAlreadyPaired: Boolean
        get() = authRepository.isPaired()

    fun onCodeChange(value: String) {
        _uiState.update { it.copy(code = value.uppercase(), errorMessage = null) }
    }

    fun onDeviceNameChange(value: String) {
        _uiState.update { it.copy(deviceName = value, errorMessage = null) }
    }

    fun onSubmit() {
        val current = _uiState.value
        val cleanedCode = current.code.replace("-", "").replace(" ", "").trim()
        if (cleanedCode.length != 12) {
            _uiState.update { it.copy(errorMessage = "Kode pairing harus 12 karakter.") }
            return
        }
        if (current.isLoading) return

        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, errorMessage = null) }
            authRepository.pairAndInitialSync(
                rawCode = current.code,
                deviceName = current.deviceName,
            ).onSuccess {
                _uiState.update { it.copy(isLoading = false, isSuccess = true) }
            }.onFailure { err ->
                val message = when (err) {
                    is HttpException -> when (err.code()) {
                        400 -> "Format kode pairing tidak valid."
                        404, 409, 410 -> "Kode pairing tidak ditemukan, sudah dipakai, atau kedaluwarsa."
                        429 -> "Terlalu banyak percobaan. Tunggu sebentar."
                        else -> "Server mengembalikan error (${err.code()})."
                    }
                    is IOException -> "Tidak bisa terhubung ke server. Pastikan backend Go menyala."
                    else -> "Gagal mengaktifkan perangkat."
                }
                _uiState.update { it.copy(isLoading = false, errorMessage = message) }
            }
        }
    }
}