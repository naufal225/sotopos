package com.kasir.sotopos.data.remote.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class PairRequestDto(
    val code: String,
    @SerialName("device_name") val deviceName: String,
    @SerialName("device_model") val deviceModel: String,
    @SerialName("android_version") val androidVersion: String,
)

@Serializable
data class UserProfileDto(
    val id: String,
    val role: String,
    @SerialName("full_name") val fullName: String,
    val email: String = "",
    @SerialName("tenant_id") val tenantId: String? = null,
    @SerialName("outlet_id") val outletId: String? = null,
    @SerialName("device_id") val deviceId: String? = null,
)

@Serializable
data class PairedDeviceDto(
    val id: String,
    @SerialName("device_code") val deviceCode: String,
    @SerialName("device_name") val deviceName: String,
    @SerialName("device_model") val deviceModel: String? = null,
    @SerialName("android_version") val androidVersion: String? = null,
    @SerialName("device_token") val deviceToken: String,
)

@Serializable
data class PairResponseDto(
    @SerialName("access_token") val accessToken: String,
    @SerialName("refresh_token") val refreshToken: String,
    @SerialName("token_type") val tokenType: String,
    @SerialName("expires_in") val expiresIn: Long,
    @SerialName("refresh_expires_in") val refreshExpiresIn: Long,
    val user: UserProfileDto,
    val device: PairedDeviceDto,
)

@Serializable
data class ApiErrorDto(
    val error: String,
)